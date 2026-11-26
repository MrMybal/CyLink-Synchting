// Copyright (C) 2026 The CyLink Authors.
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this file,
// You can obtain one at https://mozilla.org/MPL/2.0/.

package cylinkinproc

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestHTTPOverInMemoryListener(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Dialing before the listener exists waits for it (API service restarting).
	listenerReady := make(chan *Listener)
	go func() {
		time.Sleep(100 * time.Millisecond)
		listenerReady <- NewAPIListener()
	}()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return DialAPI(ctx) },
	}}
	results := make(chan string, 1)
	go func() {
		resp, err := client.Get("http://127.0.0.1/rest/x")
		if err != nil {
			results <- "error: " + err.Error()
			return
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		results <- string(body)
	}()

	l := <-listenerReady
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "hello "+r.URL.Path)
	})}
	go srv.Serve(l)
	defer srv.Close()

	select {
	case got := <-results:
		if got != "hello /rest/x" {
			t.Fatalf("unexpected response %q", got)
		}
	case <-ctx.Done():
		t.Fatal("timeout")
	}

	// A closed listener is replaced; dials reach the new one.
	_ = l.Close()
	next := NewAPIListener()
	defer next.Close()
	go func() {
		conn, err := next.Accept()
		if err == nil {
			_, _ = conn.Write([]byte("x"))
			_ = conn.Close()
		}
	}()
	conn, err := DialAPI(ctx)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1)
	if _, err := io.ReadFull(conn, buf); err != nil || buf[0] != 'x' {
		t.Fatalf("read %q %v", buf, err)
	}
}
