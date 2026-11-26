// Copyright (C) 2026 The CyLink Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package protocol

// The CyLink application channel.
//
// BEP connections carry one extra message type whose payload is an opaque byte string owned by
// CyLink. It travels inside the device's TLS connection exactly like index and block messages, so
// it inherits everything Syncthing does to reach a device: discovery, direct TCP and QUIC
// connections, NAT traversal, relays.
//
// Compatibility: an unmodified Syncthing skips unknown message types (readerLoop), so a peer
// without the channel simply never answers. Messages of this type are only ever sent after the
// ClusterConfig, because writerLoop holds every other message back until it has been written.

import (
	"context"
	"sync/atomic"

	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/syncthing/syncthing/internal/gen/bep"
)

// MessageTypeAppData is the BEP message type of the CyLink channel ("CY" = 0x4359), far from the
// range used by upstream message types.
const MessageTypeAppData = bep.MessageType(0x4359)

// AppConnection is what the CyLink channel sees of a BEP connection.
type AppConnection interface {
	ConnectionInfo
	DeviceID() DeviceID
	// SendAppData queues data for the peer. It blocks while the connection's writer is busy and
	// returns false when the connection is closed or ctx expires.
	SendAppData(ctx context.Context, data []byte) bool
	Closed() <-chan struct{}
}

// AppHooks receive the life cycle and the incoming data of every BEP connection. They are called
// from the connection's own goroutines: Up from Start, Down once from the close path, Data from
// the dispatcher loop, in order for one connection. They must return quickly.
type AppHooks struct {
	Up   func(AppConnection)
	Down func(AppConnection)
	Data func(AppConnection, []byte)
}

var appHooks atomic.Pointer[AppHooks]

// SetAppHooks installs (or with nil removes) the hooks. Connections that already exist are not
// replayed: install them before the connection service starts.
func SetAppHooks(hooks *AppHooks) {
	appHooks.Store(hooks)
}

func (c *rawConnection) SendAppData(ctx context.Context, data []byte) bool {
	select {
	case <-c.closed:
		return false
	default:
	}
	return c.send(ctx, &wrapperspb.BytesValue{Value: data}, nil)
}

func (c *rawConnection) appUp() {
	if hooks := appHooks.Load(); hooks != nil && hooks.Up != nil {
		hooks.Up(c)
	}
}

func (c *rawConnection) appDown() {
	if hooks := appHooks.Load(); hooks != nil && hooks.Down != nil {
		hooks.Down(c)
	}
}

func (c *rawConnection) handleAppData(data []byte) {
	if hooks := appHooks.Load(); hooks != nil && hooks.Data != nil {
		hooks.Data(c, data)
	}
}
