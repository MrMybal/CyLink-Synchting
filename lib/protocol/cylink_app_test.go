// Copyright (C) 2026 The CyLink Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package protocol

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/syncthing/syncthing/lib/testutil"
)

type appRecorder struct {
	mut  sync.Mutex
	up   []DeviceID
	down []DeviceID
	data map[DeviceID][][]byte
	got  chan struct{}
}

func newAppRecorder() *appRecorder {
	return &appRecorder{data: make(map[DeviceID][][]byte), got: make(chan struct{}, 64)}
}

func (r *appRecorder) hooks() *AppHooks {
	return &AppHooks{
		Up: func(c AppConnection) {
			r.mut.Lock()
			r.up = append(r.up, c.DeviceID())
			r.mut.Unlock()
		},
		Down: func(c AppConnection) {
			r.mut.Lock()
			r.down = append(r.down, c.DeviceID())
			r.mut.Unlock()
		},
		Data: func(c AppConnection, payload []byte) {
			r.mut.Lock()
			r.data[c.DeviceID()] = append(r.data[c.DeviceID()], append([]byte(nil), payload...))
			r.mut.Unlock()
			r.got <- struct{}{}
		},
	}
}

func TestAppDataRoundTrip(t *testing.T) {
	rec := newAppRecorder()
	SetAppHooks(rec.hooks())
	defer SetAppHooks(nil)

	ar, aw := io.Pipe()
	br, bw := io.Pipe()
	c0 := getRawConnection(NewConnection(c0ID, ar, bw, testutil.NoopCloser{}, newTestModel(), new(mockedConnectionInfo), CompressionAlways, testKeyGen))
	c0.Start()
	c1 := getRawConnection(NewConnection(c1ID, br, aw, testutil.NoopCloser{}, newTestModel(), new(mockedConnectionInfo), CompressionAlways, testKeyGen))
	c1.Start()
	c0.ClusterConfig(&ClusterConfig{}, nil)
	c1.ClusterConfig(&ClusterConfig{}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	payloads := [][]byte{[]byte("hello"), bytes.Repeat([]byte{0xAB}, 200<<10), {}}
	for _, p := range payloads {
		if !c0.SendAppData(ctx, p) {
			t.Fatal("SendAppData failed")
		}
	}
	for range payloads {
		select {
		case <-rec.got:
		case <-ctx.Done():
			t.Fatal("app data not delivered")
		}
	}
	rec.mut.Lock()
	// c1 reports the data under the device it is connected to: c0's id was given as c1's peer.
	got := rec.data[c1ID]
	rec.mut.Unlock()
	if len(got) != len(payloads) {
		t.Fatalf("got %d payloads, want %d", len(got), len(payloads))
	}
	for i := range payloads {
		if !bytes.Equal(got[i], payloads[i]) {
			t.Fatalf("payload %d differs (%d bytes, want %d)", i, len(got[i]), len(payloads[i]))
		}
	}

	// The connection keeps working for regular messages.
	if !c1.ping() {
		t.Error("ping after app data failed")
	}

	closeAndWait(c0, ar, bw)
	closeAndWait(c1, ar, bw)
	rec.mut.Lock()
	defer rec.mut.Unlock()
	if len(rec.up) != 2 || len(rec.down) != 2 {
		t.Errorf("up %d, down %d; want 2 and 2", len(rec.up), len(rec.down))
	}
}

// A peer without the channel skips the message type and the connection stays up.
func TestAppDataIgnoredWithoutHooks(t *testing.T) {
	SetAppHooks(nil)
	ar, aw := io.Pipe()
	br, bw := io.Pipe()
	c0 := getRawConnection(NewConnection(c0ID, ar, bw, testutil.NoopCloser{}, newTestModel(), new(mockedConnectionInfo), CompressionAlways, testKeyGen))
	c0.Start()
	defer closeAndWait(c0, ar, bw)
	c1 := getRawConnection(NewConnection(c1ID, br, aw, testutil.NoopCloser{}, newTestModel(), new(mockedConnectionInfo), CompressionAlways, testKeyGen))
	c1.Start()
	defer closeAndWait(c1, ar, bw)
	c0.ClusterConfig(&ClusterConfig{}, nil)
	c1.ClusterConfig(&ClusterConfig{}, nil)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !c0.SendAppData(ctx, []byte("nobody listens")) {
		t.Fatal("SendAppData failed")
	}
	if !c0.ping() || !c1.ping() {
		t.Fatal("connection broken by an app data message")
	}
	select {
	case <-c1.Closed():
		t.Fatal("receiver closed the connection")
	case <-time.After(200 * time.Millisecond):
	}
}
