// Copyright (C) 2026 The CyLink Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

// Package cylinkbridge exposes the CyLink channel of BEP connections (see
// lib/protocol/cylink_app.go) to the local CyLink engine.
//
// It is enabled by the environment variables CYLINK_BRIDGE_ADDRESS (a loopback "host:port") and
// CYLINK_BRIDGE_TOKEN (a shared secret). One client at a time connects over TCP, authenticates
// with the token, then receives the connection events and the data of every device and sends
// data to devices. Wire format, big-endian, both directions:
//
//	type (1) | length (4) | body
//
//	client -> bridge   0x01 AUTH     token
//	                   0x02 SEND     device id (32) | payload
//	bridge -> client   0x81 AUTH_OK  version (1) | local device id (32)
//	                   0x82 UP       device id (32) | connection info (JSON)
//	                   0x83 DOWN     device id (32)
//	                   0x84 DATA     device id (32) | payload
//
// A device is UP while it has at least one BEP connection. Data is sent on its primary connection
// (the oldest one); when the primary closes, DOWN is reported and, if another connection remains,
// UP follows for it. Data received on any connection of a device is delivered.
//
// Embedded in a program (cmd/libsyncthing), the bridge does not listen: NewEmbedded creates it and
// Attach hands it an in-memory connection that speaks the same protocol.
package cylinkbridge

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/syncthing/syncthing/lib/protocol"
)

const (
	frameAuth   = 0x01
	frameSend   = 0x02
	frameAuthOK = 0x81
	frameUp     = 0x82
	frameDown   = 0x83
	frameData   = 0x84

	// Version of the bridge protocol, reported in AUTH_OK.
	Version = 1

	maxFrame        = 16 << 20
	clientQueue     = 1024
	deviceQueue     = 256
	writeTimeout    = 30 * time.Second
	authTimeout     = 5 * time.Second
	sendTimeout     = time.Minute
	enqueueDeadline = 30 * time.Second
)

// Service is a suture service. Create it before the connection service starts, so that no BEP
// connection escapes the hooks.
type Service struct {
	addr  string
	token []byte
	myID  protocol.DeviceID

	mut     sync.Mutex
	devices map[protocol.DeviceID]*deviceState
	client  *client
}

type deviceState struct {
	conns  []protocol.AppConnection // conns[0] is the primary
	queue  chan []byte              // payloads for the primary
	stopCh chan struct{}
}

type client struct {
	conn   net.Conn
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

func (c *client) close() {
	c.once.Do(func() {
		close(c.closed)
		_ = c.conn.Close()
	})
}

// New creates the bridge and installs the protocol hooks.
func New(addr, token string, myID protocol.DeviceID) *Service {
	s := &Service{
		addr:    addr,
		token:   []byte(token),
		myID:    myID,
		devices: make(map[protocol.DeviceID]*deviceState),
	}
	protocol.SetAppHooks(&protocol.AppHooks{Up: s.up, Down: s.down, Data: s.data})
	return s
}

// NewEmbedded creates a bridge without a listener; clients arrive through Attach.
func NewEmbedded(token string, myID protocol.DeviceID) *Service {
	return New("", token, myID)
}

// Attach serves one client connection (an in-memory pipe for an embedded bridge). The client
// authenticates with the token exactly as over TCP.
func (s *Service) Attach(conn net.Conn) {
	go s.handle(conn)
}

func (s *Service) String() string {
	return fmt.Sprintf("cylinkbridge@%s", s.addr)
}

// Serve listens on the loopback address until ctx is done.
func (s *Service) Serve(ctx context.Context) error {
	if s.addr == "" {
		// Embedded: clients come through Attach. Drop the client when the service stops, so it
		// reconnects to the next instance.
		<-ctx.Done()
		s.mut.Lock()
		if s.client != nil {
			s.client.close()
			s.client = nil
		}
		s.mut.Unlock()
		return nil
	}
	host, _, err := net.SplitHostPort(s.addr)
	if err != nil {
		return fmt.Errorf("cylink bridge address: %w", err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("cylink bridge must listen on a loopback address, not %q", s.addr)
	}
	if len(s.token) < 16 {
		return errors.New("cylink bridge token too short")
	}
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("cylink bridge: %w", err)
	}
	slog.Info("CyLink bridge listening", "address", listener.Addr().String())
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			s.mut.Lock()
			if s.client != nil {
				s.client.close()
				s.client = nil
			}
			s.mut.Unlock()
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("cylink bridge: %w", err)
		}
		go s.handle(conn)
	}
}

// --- Client ------------------------------------------------------------------------------------

func writeFrame(w io.Writer, kind byte, parts ...[]byte) error {
	size := 0
	for _, part := range parts {
		size += len(part)
	}
	header := [5]byte{kind}
	binary.BigEndian.PutUint32(header[1:], uint32(size))
	if _, err := w.Write(header[:]); err != nil {
		return err
	}
	for _, part := range parts {
		if _, err := w.Write(part); err != nil {
			return err
		}
	}
	return nil
}

func readFrame(r io.Reader) (byte, []byte, error) {
	var header [5]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(header[1:])
	if size > maxFrame {
		return 0, nil, fmt.Errorf("frame of %d bytes exceeds the limit", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return 0, nil, err
	}
	return header[0], body, nil
}

func encodeFrame(kind byte, parts ...[]byte) []byte {
	size := 0
	for _, part := range parts {
		size += len(part)
	}
	frame := make([]byte, 5, 5+size)
	frame[0] = kind
	binary.BigEndian.PutUint32(frame[1:], uint32(size))
	for _, part := range parts {
		frame = append(frame, part...)
	}
	return frame
}

func (s *Service) handle(conn net.Conn) {
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
	}
	reader := bufio.NewReaderSize(conn, 64<<10)
	_ = conn.SetReadDeadline(time.Now().Add(authTimeout))
	kind, body, err := readFrame(reader)
	if err != nil || kind != frameAuth || subtle.ConstantTimeCompare(body, s.token) != 1 {
		slog.Warn("CyLink bridge: rejected a client", "address", conn.RemoteAddr().String())
		_ = conn.Close()
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	c := &client{conn: conn, out: make(chan []byte, clientQueue), closed: make(chan struct{})}
	go s.writer(c)

	s.mut.Lock()
	if s.client != nil {
		s.client.close() // the newest client wins
	}
	s.client = c
	s.enqueueLocked(c, encodeFrame(frameAuthOK, []byte{Version}, s.myID[:]))
	for id, ds := range s.devices {
		if len(ds.conns) > 0 {
			s.enqueueLocked(c, upFrame(id, ds.conns[0]))
		}
	}
	s.mut.Unlock()
	slog.Info("CyLink bridge: client connected")

	defer func() {
		c.close()
		s.mut.Lock()
		if s.client == c {
			s.client = nil
		}
		s.mut.Unlock()
	}()
	for {
		kind, body, err := readFrame(reader)
		if err != nil {
			return
		}
		if kind != frameSend || len(body) < len(protocol.DeviceID{}) {
			slog.Warn("CyLink bridge: unexpected frame from client", "type", kind)
			return
		}
		var id protocol.DeviceID
		copy(id[:], body)
		payload := body[len(id):]
		s.mut.Lock()
		ds := s.devices[id]
		var queue chan []byte
		if ds != nil {
			queue = ds.queue
		}
		s.mut.Unlock()
		if queue == nil {
			continue // not connected: the client has been or will be told with DOWN
		}
		select {
		case queue <- payload:
		case <-time.After(enqueueDeadline):
			slog.Warn("CyLink bridge: device queue stuck, dropping data", "device", id.Short())
		case <-c.closed:
			return
		}
	}
}

func (s *Service) writer(c *client) {
	writer := bufio.NewWriterSize(c.conn, 64<<10)
	for {
		select {
		case frame := <-c.out:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeTimeout))
			if _, err := writer.Write(frame); err != nil {
				c.close()
				return
			}
			// Flush when nothing else is waiting.
			if len(c.out) == 0 {
				if err := writer.Flush(); err != nil {
					c.close()
					return
				}
			}
		case <-c.closed:
			return
		}
	}
}

// enqueueLocked queues a frame for the client. It blocks (applying backpressure to the BEP
// connection that produced the frame) while the client is slow, and gives up when it is gone.
func (s *Service) enqueueLocked(c *client, frame []byte) {
	select {
	case c.out <- frame:
	case <-c.closed:
	}
}

func upFrame(id protocol.DeviceID, conn protocol.AppConnection) []byte {
	info, _ := json.Marshal(map[string]any{
		"connectionID": conn.ConnectionID(),
		"type":         conn.Type(),
		"transport":    conn.Transport(),
		"address":      addressOf(conn),
		"isLocal":      conn.IsLocal(),
		"crypto":       conn.Crypto(),
		"priority":     conn.Priority(),
	})
	return encodeFrame(frameUp, id[:], info)
}

func addressOf(conn protocol.AppConnection) string {
	if addr := conn.RemoteAddr(); addr != nil {
		return addr.String()
	}
	return ""
}

// --- Hooks ---------------------------------------------------------------------------------------

func (s *Service) up(conn protocol.AppConnection) {
	id := conn.DeviceID()
	s.mut.Lock()
	defer s.mut.Unlock()
	ds := s.devices[id]
	if ds == nil {
		ds = &deviceState{}
		s.devices[id] = ds
	}
	ds.conns = append(ds.conns, conn)
	if len(ds.conns) == 1 {
		s.promoteLocked(id, ds)
	}
}

func (s *Service) down(conn protocol.AppConnection) {
	id := conn.DeviceID()
	s.mut.Lock()
	defer s.mut.Unlock()
	ds := s.devices[id]
	if ds == nil {
		return
	}
	index := -1
	for i, existing := range ds.conns {
		if existing == conn {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	ds.conns = append(ds.conns[:index], ds.conns[index+1:]...)
	if index != 0 {
		return // a secondary connection: nothing visible changes
	}
	close(ds.stopCh)
	ds.queue = nil
	if s.client != nil {
		s.enqueueLocked(s.client, encodeFrame(frameDown, id[:]))
	}
	if len(ds.conns) == 0 {
		delete(s.devices, id)
		return
	}
	s.promoteLocked(id, ds)
}

func (s *Service) promoteLocked(id protocol.DeviceID, ds *deviceState) {
	primary := ds.conns[0]
	ds.queue = make(chan []byte, deviceQueue)
	ds.stopCh = make(chan struct{})
	go sender(primary, ds.queue, ds.stopCh)
	if s.client != nil {
		s.enqueueLocked(s.client, upFrame(id, primary))
	}
}

func sender(conn protocol.AppConnection, queue <-chan []byte, stop <-chan struct{}) {
	for {
		select {
		case payload := <-queue:
			ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
			ok := conn.SendAppData(ctx, payload)
			cancel()
			if !ok {
				return
			}
		case <-stop:
			return
		case <-conn.Closed():
			return
		}
	}
}

func (s *Service) data(conn protocol.AppConnection, payload []byte) {
	id := conn.DeviceID()
	s.mut.Lock()
	c := s.client
	s.mut.Unlock()
	if c == nil {
		return
	}
	select {
	case c.out <- encodeFrame(frameData, id[:], payload):
	case <-c.closed:
	}
}
