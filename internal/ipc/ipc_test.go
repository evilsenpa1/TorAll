package ipc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"torall/internal/engine"
	"torall/internal/state"
)

func startServer(t *testing.T, handler Handler, allowed []uint32) (string, context.CancelFunc) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "control.sock")

	ctx, cancel := context.WithCancel(context.Background())
	srv := &Server{Path: path, Handler: handler, AllowedUIDs: allowed}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe(ctx) }()

	deadline := time.Now().Add(time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("socket did not appear")
		}
		time.Sleep(5 * time.Millisecond)
	}

	cleanup := func() {
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("server did not stop")
		}
	}
	return path, cleanup
}

func TestServerRoundTrip(t *testing.T) {
	handler := func(_ context.Context, req Request) Response {
		if req.Command != "status" {
			return Response{Error: "unexpected command"}
		}
		return Response{OK: true, Status: &engine.Status{
			Phase:    state.PhaseOff,
			Instance: "test",
		}}
	}
	path, stop := startServer(t, handler, nil)
	defer stop()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	resp, err := Call(ctx, path, Request{Command: "status"})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.Status == nil || resp.Status.Instance != "test" {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestServerRejectsOtherUID(t *testing.T) {
	handler := func(context.Context, Request) Response {
		return Response{OK: true}
	}
	// We run as an unprivileged user, so uid 0 is not us.
	path, stop := startServer(t, handler, []uint32{0})
	defer stop()

	// Repeat: the server may close the connection before the client finishes
	// writing. That race used to surface as a broken pipe instead of the
	// server's permission error.
	for i := 0; i < 25; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		resp, err := Call(ctx, path, Request{Command: "status"})
		cancel()
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if resp.OK {
			t.Fatalf("call %d: server accepted a disallowed uid", i)
		}
		if !strings.Contains(resp.Error, "permission denied") {
			t.Fatalf("call %d: error = %q, want permission denied", i, resp.Error)
		}
	}
}

func TestPeerUID(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "peer.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	accepted := make(chan uint32, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		uid, err := peerUID(conn)
		if err != nil {
			accepted <- 0
			return
		}
		accepted <- uid
	}()

	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	select {
	case uid := <-accepted:
		if uid != uint32(os.Geteuid()) {
			t.Fatalf("peer uid = %d, want %d", uid, os.Geteuid())
		}
	case <-time.After(time.Second):
		t.Fatal("peerUID timed out")
	}
}
