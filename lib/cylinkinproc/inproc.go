// Copyright (C) 2026 The CyLink Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

// Package cylinkinproc lets a program that embeds Syncthing reach its REST API without a socket.
//
// When enabled, the API service listens on an in-memory listener instead of the configured GUI
// address: connections are net.Pipe pairs created by DialAPI. Everything else about the API is
// unchanged (API key, CSRF, headers, long polls, restarts on configuration changes).
package cylinkinproc

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

var (
	enabled atomic.Bool
	mut     sync.Mutex
	current *Listener
)

// Enable switches the API service of this process to the in-memory listener.
func Enable() { enabled.Store(true) }

// Enabled reports whether the in-memory listener is in use.
func Enabled() bool { return enabled.Load() }

// Listener is an in-memory net.Listener.
type Listener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

type pipeAddr struct{}

func (pipeAddr) Network() string { return "inproc" }
func (pipeAddr) String() string  { return "inproc:api" }

// NewAPIListener creates the listener that DialAPI connects to, replacing the previous one.
func NewAPIListener() *Listener {
	l := &Listener{conns: make(chan net.Conn), closed: make(chan struct{})}
	mut.Lock()
	current = l
	mut.Unlock()
	return l
}

func (l *Listener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *Listener) Close() error {
	l.once.Do(func() {
		close(l.closed)
		mut.Lock()
		if current == l {
			current = nil
		}
		mut.Unlock()
	})
	return nil
}

func (l *Listener) Addr() net.Addr { return pipeAddr{} }

// DialAPI connects to the API service, waiting until it listens or ctx expires.
func DialAPI(ctx context.Context) (net.Conn, error) {
	for {
		mut.Lock()
		l := current
		mut.Unlock()
		if l != nil {
			client, server := net.Pipe()
			select {
			case l.conns <- server:
				return client, nil
			case <-l.closed:
				// replaced (configuration change): try the next one
			case <-ctx.Done():
				_ = client.Close()
				_ = server.Close()
				return nil, ctx.Err()
			}
			_ = client.Close()
			_ = server.Close()
		}
		select {
		case <-ctx.Done():
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("API not available")
		case <-time.After(20 * time.Millisecond):
		}
	}
}
