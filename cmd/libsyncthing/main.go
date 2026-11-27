// Copyright (C) 2026 The CyLink Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

// Command libsyncthing is Syncthing as a shared library, for programs that embed it (CyLink).
//
// Build with cgo:
//
//	go build -buildmode=c-shared -o cysyncthing.dll ./cmd/libsyncthing
//
// The C interface is declared in cysyncthing.h. One Syncthing runs per process (Syncthing keeps
// process-wide state). The host reaches it through in-memory connections returned by cyst_dial:
// the REST API (HTTP/1.1, exactly as over TCP), the CyLink bridge (lib/cylinkbridge protocol) and
// the log stream (one formatted line per log record). No socket is opened for any of them.
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"github.com/gofrs/flock"
	"github.com/thejerf/suture/v4"

	"github.com/syncthing/syncthing/internal/slogutil"
	"github.com/syncthing/syncthing/lib/build"
	"github.com/syncthing/syncthing/lib/config"
	"github.com/syncthing/syncthing/lib/cylinkbridge"
	"github.com/syncthing/syncthing/lib/cylinkinproc"
	"github.com/syncthing/syncthing/lib/events"
	"github.com/syncthing/syncthing/lib/fs"
	"github.com/syncthing/syncthing/lib/locations"
	"github.com/syncthing/syncthing/lib/protocol"
	"github.com/syncthing/syncthing/lib/svcutil"
	"github.com/syncthing/syncthing/lib/syncthing"
	"github.com/syncthing/syncthing/lib/ur"
)

const (
	abiVersion = 1

	dialAPI    = 1
	dialBridge = 2
	dialLog    = 3

	stateStopped = 0
	stateRunning = 1
	stateExited  = 2

	resultTimeout = -1
	resultError   = -2

	deleteRetention     = 10920 * time.Hour // serve's default
	maintenanceInterval = 8 * time.Hour     // serve's default
)

func main() {}

// ---------------------------------------------------------------------------------------------
// Instance
// ---------------------------------------------------------------------------------------------

type startOptions struct {
	Home        string `json:"home"`
	APIKey      string `json:"apiKey"`
	BridgeToken string `json:"bridgeToken"`
	LogFile     string `json:"logFile"`
	LogLevel    string `json:"logLevel"`
}

type runner struct {
	opts   startOptions
	app    *syncthing.App
	bridge *cylinkbridge.Service
	done   chan struct{}
	exit   int
	err    string
}

var (
	mut      sync.Mutex
	current  *runner
	stopping bool
	lastExit = -1
	lastErr  string
	// everStarted is only used by startApp, which never runs concurrently with itself.
	everStarted bool
	logs        = &logHub{}
)

func startApp(opts startOptions) (*runner, error) {
	for _, base := range []locations.BaseDirEnum{locations.ConfigBaseDir, locations.DataBaseDir} {
		if err := locations.SetBaseDir(base, opts.Home); err != nil {
			return nil, err
		}
		if err := syncthing.EnsureDir(locations.GetBaseDir(base), 0o700); err != nil {
			return nil, err
		}
	}
	lock := flock.New(locations.Get(locations.LockFile))
	locked, err := lock.TryLock()
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}
	if !locked {
		return nil, errors.New("another Syncthing instance uses this home directory")
	}
	release := func() {
		_ = lock.Unlock()
		_ = os.Remove(locations.Get(locations.LockFile))
	}

	// /rest/system/status reports ur.StartTime as startTime, which clients (CyLink's REST bridge)
	// compare to detect a restart: give every start in this process its own, increasing value.
	started := time.Now().Truncate(time.Second)
	if !started.After(ur.StartTime) && everStarted {
		started = ur.StartTime.Add(time.Second)
	}
	ur.StartTime = started
	everStarted = true

	slog.Info(build.LongVersion) //nolint:sloglint
	cert, err := syncthing.LoadOrGenerateCertificate(locations.Get(locations.CertFile), locations.Get(locations.KeyFile))
	if err != nil {
		release()
		return nil, fmt.Errorf("certificate: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	early := suture.New("early", svcutil.SpecWithDebugLogger())
	early.ServeBackground(ctx)
	evLogger := events.NewLogger()
	early.Add(evLogger)

	cfgWrapper, err := syncthing.LoadConfigAtStartup(locations.Get(locations.ConfigFile), cert, evLogger, false, true)
	if err != nil {
		cancel()
		release()
		return nil, fmt.Errorf("configuration: %w", err)
	}
	early.Add(cfgWrapper)

	if err := syncthing.TryMigrateDatabase(ctx, deleteRetention); err != nil {
		cancel()
		release()
		return nil, fmt.Errorf("database migration: %w", err)
	}
	sdb, err := syncthing.OpenDatabase(locations.Get(locations.Database), deleteRetention)
	if err != nil {
		cancel()
		release()
		return nil, fmt.Errorf("database: %w", err)
	}

	r := &runner{opts: opts, done: make(chan struct{})}
	if opts.BridgeToken != "" {
		r.bridge = cylinkbridge.NewEmbedded(opts.BridgeToken, protocol.NewDeviceID(cert.Certificate[0]))
	}
	app, err := syncthing.New(cfgWrapper, sdb, evLogger, cert, syncthing.Options{
		NoUpgrade:             true,
		DBMaintenanceInterval: maintenanceInterval,
		CylinkBridge:          r.bridge,
	})
	if err != nil {
		sdb.Close()
		cancel()
		release()
		return nil, err
	}
	r.app = app
	if err := app.Start(); err != nil {
		app.Wait() // closes the database
		cancel()
		release()
		return nil, err
	}

	go func() {
		status := app.Wait()
		cancel()
		release()
		r.exit = int(status)
		if appErr := app.Error(); appErr != nil {
			r.err = appErr.Error()
		}
		mut.Lock()
		restart := status == svcutil.ExitRestart && !stopping && current == r
		mut.Unlock()
		if restart {
			// Syncthing asked for a restart (API or configuration): do it in this process.
			next, err := startApp(r.opts)
			mut.Lock()
			if err == nil && !stopping {
				current = next
			} else {
				if err != nil {
					r.err = err.Error()
					r.exit = int(svcutil.ExitError)
				}
				if next != nil {
					go next.app.Stop(svcutil.ExitSuccess)
				}
			}
			mut.Unlock()
		}
		mut.Lock()
		if current == r {
			lastExit = r.exit
			lastErr = r.err
		}
		mut.Unlock()
		close(r.done)
	}()
	return r, nil
}

func init() {
	// Never write to the host's standard output.
	slogutil.SetOutput(logs)
}

func running() bool {
	mut.Lock()
	defer mut.Unlock()
	if current == nil {
		return false
	}
	select {
	case <-current.done:
		return false
	default:
		return true
	}
}

func setupLogging(opts startOptions) {
	logs.setFile(opts.LogFile)
	if opts.LogLevel != "" {
		var level slog.Level
		if err := level.UnmarshalText([]byte(opts.LogLevel)); err == nil {
			slogutil.SetDefaultLevel(level)
		}
	}
}

func setError(out **C.char, err error) {
	if out != nil && err != nil {
		*out = C.CString(err.Error())
	}
}

//export cyst_abi_version
func cyst_abi_version() C.int {
	return abiVersion
}

//export cyst_version
func cyst_version() *C.char {
	return C.CString(build.LongVersion)
}

//export cyst_free
func cyst_free(p unsafe.Pointer) {
	C.free(p)
}

// generateHome creates the identity and a default configuration, synchronously and completely
// before returning. (cmd/syncthing/generate runs the configuration service in a goroutine that
// saves config.xml once more when it stops, after Generate has returned: in a library that late
// save races with the host writing its own configuration into config.xml.)
func generateHome(dir string) error {
	if err := syncthing.EnsureDir(dir, 0o700); err != nil {
		return err
	}
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		if cert, err = syncthing.GenerateCertificate(certFile, keyFile); err != nil {
			return fmt.Errorf("create certificate: %w", err)
		}
	}
	myID := protocol.NewDeviceID(cert.Certificate[0])
	cfgFile := filepath.Join(dir, "config.xml")
	if _, _, err := config.Load(cfgFile, myID, events.NoopLogger); err == nil {
		return nil
	} else if !fs.IsNotExist(err) {
		return fmt.Errorf("load config: %w", err)
	}
	cfg, err := syncthing.DefaultConfig(cfgFile, myID, events.NoopLogger, true)
	if err != nil {
		return fmt.Errorf("create config: %w", err)
	}
	return cfg.Save()
}

//export cyst_generate
func cyst_generate(home *C.char, deviceOut **C.char, errOut **C.char) C.int {
	dir := C.GoString(home)
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	_, certErr := os.Stat(certFile)
	_, cfgErr := os.Stat(filepath.Join(dir, "config.xml"))
	if certErr != nil || cfgErr != nil {
		if running() {
			setError(errOut, errors.New("cannot generate while Syncthing runs"))
			return resultError
		}
		if err := generateHome(dir); err != nil {
			setError(errOut, err)
			return resultError
		}
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		setError(errOut, err)
		return resultError
	}
	if deviceOut != nil {
		*deviceOut = C.CString(protocol.NewDeviceID(cert.Certificate[0]).String())
	}
	return 0
}

//export cyst_start
func cyst_start(optionsJSON *C.char, errOut **C.char) C.int {
	var opts startOptions
	if err := json.Unmarshal([]byte(C.GoString(optionsJSON)), &opts); err != nil {
		setError(errOut, fmt.Errorf("options: %w", err))
		return resultError
	}
	if opts.Home == "" {
		setError(errOut, errors.New("options: home is required"))
		return resultError
	}
	mut.Lock()
	if current != nil {
		select {
		case <-current.done:
		default:
			mut.Unlock()
			setError(errOut, errors.New("Syncthing already runs in this process"))
			return resultError
		}
	}
	stopping = false
	mut.Unlock()

	setupLogging(opts)
	cylinkinproc.Enable()
	if opts.APIKey != "" {
		// The configuration accepts this key in addition to its own (as for `serve --gui-apikey`).
		_ = os.Setenv("STGUIAPIKEY", opts.APIKey)
	}
	r, err := startApp(opts)
	if err != nil {
		setError(errOut, err)
		return resultError
	}
	mut.Lock()
	current = r
	lastExit = -1
	lastErr = ""
	mut.Unlock()
	return 0
}

// cyst_stop stops Syncthing and waits up to timeoutMs (negative: forever). 0 when stopped.
//
//export cyst_stop
func cyst_stop(timeoutMs C.int) C.int {
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	for {
		mut.Lock()
		stopping = true
		r := current
		mut.Unlock()
		if r == nil {
			return 0
		}
		go r.app.Stop(svcutil.ExitSuccess)
		var wait <-chan time.Time
		if timeoutMs >= 0 {
			wait = time.After(time.Until(deadline))
		}
		select {
		case <-r.done:
		case <-wait:
			return resultTimeout
		}
		mut.Lock()
		again := current != r // replaced by a restart in the meantime
		mut.Unlock()
		if !again {
			return 0
		}
	}
}

// cyst_state: 0 never started or stopped on request, 1 running, 2 exited by itself (exitCode set).
//
//export cyst_state
func cyst_state(exitCode *C.int, errOut **C.char) C.int {
	mut.Lock()
	defer mut.Unlock()
	if current == nil {
		return stateStopped
	}
	select {
	case <-current.done:
	default:
		return stateRunning
	}
	if exitCode != nil {
		*exitCode = C.int(lastExit)
	}
	if lastErr != "" {
		setError(errOut, errors.New(lastErr))
	}
	if stopping {
		return stateStopped
	}
	return stateExited
}

// ---------------------------------------------------------------------------------------------
// In-memory connections
// ---------------------------------------------------------------------------------------------

var (
	connMut    sync.Mutex
	conns      = map[int64]net.Conn{}
	nextHandle int64
)

func lookup(handle C.longlong) net.Conn {
	connMut.Lock()
	defer connMut.Unlock()
	return conns[int64(handle)]
}

func deadline(timeoutMs C.int) time.Time {
	if timeoutMs < 0 {
		return time.Time{}
	}
	return time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
}

// cyst_dial opens an in-memory connection: 1 REST API, 2 CyLink bridge, 3 log stream. Returns a
// handle (> 0) or -1 (timeout) / -2 (error).
//
//export cyst_dial
func cyst_dial(kind C.int, timeoutMs C.int, errOut **C.char) C.longlong {
	var conn net.Conn
	switch kind {
	case dialAPI:
		ctx := context.Background()
		if timeoutMs >= 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(ctx, deadline(timeoutMs))
			defer cancel()
		}
		c, err := cylinkinproc.DialAPI(ctx)
		if err != nil {
			setError(errOut, err)
			return resultTimeout
		}
		conn = c
	case dialBridge:
		end := deadline(timeoutMs)
		for {
			mut.Lock()
			r := current
			mut.Unlock()
			if r != nil && r.bridge != nil {
				select {
				case <-r.done:
				default:
					client, server := net.Pipe()
					r.bridge.Attach(server)
					conn = client
				}
			}
			if conn != nil {
				break
			}
			if r != nil && r.bridge == nil {
				setError(errOut, errors.New("started without a bridge token"))
				return resultError
			}
			if timeoutMs >= 0 && time.Now().After(end) {
				setError(errOut, errors.New("Syncthing is not running"))
				return resultTimeout
			}
			time.Sleep(20 * time.Millisecond)
		}
	case dialLog:
		client, server := net.Pipe()
		logs.attach(server)
		conn = client
	default:
		setError(errOut, fmt.Errorf("unknown connection kind %d", int(kind)))
		return resultError
	}
	connMut.Lock()
	nextHandle++
	handle := nextHandle
	conns[handle] = conn
	connMut.Unlock()
	return C.longlong(handle)
}

// cyst_read reads at most capacity bytes: > 0 bytes read, 0 end of stream, -1 timeout, -2 error.
//
//export cyst_read
func cyst_read(handle C.longlong, buffer unsafe.Pointer, capacity C.int, timeoutMs C.int) C.int {
	conn := lookup(handle)
	if conn == nil || buffer == nil || capacity <= 0 {
		return resultError
	}
	_ = conn.SetReadDeadline(deadline(timeoutMs))
	n, err := conn.Read(unsafe.Slice((*byte)(buffer), int(capacity)))
	switch {
	case n > 0:
		return C.int(n)
	case errors.Is(err, os.ErrDeadlineExceeded):
		return resultTimeout
	case err == nil || errors.Is(err, io.EOF):
		return 0
	default:
		return resultError
	}
}

// cyst_write writes all bytes: 0, or -1 timeout / -2 error (the stream is then unusable).
//
//export cyst_write
func cyst_write(handle C.longlong, data unsafe.Pointer, length C.int, timeoutMs C.int) C.int {
	conn := lookup(handle)
	if conn == nil || length < 0 || (data == nil && length > 0) {
		return resultError
	}
	if length == 0 {
		return 0
	}
	_ = conn.SetWriteDeadline(deadline(timeoutMs))
	_, err := conn.Write(unsafe.Slice((*byte)(data), int(length)))
	switch {
	case err == nil:
		return 0
	case errors.Is(err, os.ErrDeadlineExceeded):
		return resultTimeout
	default:
		return resultError
	}
}

// cyst_shutdown aborts the connection (pending and future reads and writes fail); the handle stays
// valid until cyst_close.
//
//export cyst_shutdown
func cyst_shutdown(handle C.longlong) {
	if conn := lookup(handle); conn != nil {
		_ = conn.Close()
	}
}

//export cyst_close
func cyst_close(handle C.longlong) {
	connMut.Lock()
	conn := conns[int64(handle)]
	delete(conns, int64(handle))
	connMut.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// ---------------------------------------------------------------------------------------------
// Log output
// ---------------------------------------------------------------------------------------------

// logHub receives Syncthing's formatted log lines: they go to the optional log file and to the
// current log-stream reader (lines are dropped while it lags, never blocking Syncthing).
type logHub struct {
	mut    sync.Mutex
	file   *os.File
	reader chan []byte
}

func (h *logHub) Write(p []byte) (int, error) {
	h.mut.Lock()
	defer h.mut.Unlock()
	if h.file != nil {
		_, _ = h.file.Write(p)
	}
	if h.reader != nil {
		select {
		case h.reader <- append([]byte(nil), p...):
		default:
		}
	}
	return len(p), nil
}

func (h *logHub) setFile(path string) {
	var fd *os.File
	if path != "" {
		fd, _ = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	}
	h.mut.Lock()
	previous := h.file
	h.file = fd
	h.mut.Unlock()
	if previous != nil {
		_ = previous.Close()
	}
}

func (h *logHub) attach(conn net.Conn) {
	lines := make(chan []byte, 512)
	h.mut.Lock()
	if h.reader != nil {
		close(h.reader) // the newest reader wins
	}
	h.reader = lines
	h.mut.Unlock()
	go func() {
		defer conn.Close()
		for line := range lines {
			if _, err := conn.Write(line); err != nil {
				h.mut.Lock()
				if h.reader == lines {
					h.reader = nil
					close(lines)
				}
				h.mut.Unlock()
				for range lines {
				}
				return
			}
		}
	}()
}
