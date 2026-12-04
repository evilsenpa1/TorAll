// Package ipc is the root-only Unix-socket control channel.
//
// It is the fallback for root and for environments without a usable D-Bus.
// The socket is 0600 and only uid 0 is accepted unless a test or dry-run
// explicitly allows other users.
package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"torall/internal/engine"
)

// Request is one client command.
type Request struct {
	Command     string `json:"command"`
	Remote      bool   `json:"remote,omitempty"`
	AllowRemote bool   `json:"allow_remote,omitempty"`
}

// Response is the daemon's reply.
type Response struct {
	OK     bool           `json:"ok"`
	Error  string         `json:"error,omitempty"`
	Status *engine.Status `json:"status,omitempty"`
}

// Handler processes a request. It must not block for minutes; TurnOn returns
// as soon as the operation starts.
type Handler func(context.Context, Request) Response

// Server listens on a Unix socket.
type Server struct {
	Path        string
	Handler     Handler
	AllowedUIDs []uint32
	Log         *slog.Logger
	// Ready is closed after the socket is listening and chmodded. The daemon
	// uses it to send sd_notify READY=1 only when clients can connect.
	Ready chan struct{}
}

// ListenAndServe accepts requests until ctx is canceled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	if s.Handler == nil {
		return errors.New("ipc: nil handler")
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return fmt.Errorf("ipc: create socket dir: %w", err)
	}

	if err := s.removeStaleSocket(); err != nil {
		return err
	}

	ln, err := net.Listen("unix", s.Path)
	if err != nil {
		return fmt.Errorf("ipc: listen %s: %w", s.Path, err)
	}
	defer func() {
		ln.Close()
		os.Remove(s.Path)
	}()
	if err := os.Chmod(s.Path, 0o600); err != nil {
		return fmt.Errorf("ipc: chmod socket: %w", err)
	}
	if s.Ready != nil {
		close(s.Ready)
	}

	go func() {
		<-ctx.Done()
		ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("ipc: accept: %w", err)
		}
		go s.handle(ctx, conn)
	}
}

func (s *Server) removeStaleSocket() error {
	conn, err := net.DialTimeout("unix", s.Path, 200*time.Millisecond)
	if err == nil {
		conn.Close()
		return fmt.Errorf("ipc: another daemon is already listening on %s", s.Path)
	}
	if err := os.Remove(s.Path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ipc: remove stale socket: %w", err)
	}
	return nil
}

func (s *Server) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(45 * time.Second))

	uid, err := peerUID(conn)
	if err != nil {
		s.reply(conn, Response{Error: "cannot verify peer: " + err.Error()})
		return
	}
	if !s.uidAllowed(uid) {
		s.reply(conn, Response{Error: fmt.Sprintf("permission denied for uid %d", uid)})
		return
	}

	var req Request
	if err := json.NewDecoder(conn).Decode(&req); err != nil {
		s.reply(conn, Response{Error: "decode request: " + err.Error()})
		return
	}

	reqCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	s.reply(conn, s.Handler(reqCtx, req))
}

func (s *Server) reply(conn net.Conn, resp Response) {
	if err := json.NewEncoder(conn).Encode(resp); err != nil {
		s.Log.Warn("ipc: write reply", "err", err)
	}
}

func (s *Server) uidAllowed(uid uint32) bool {
	if len(s.AllowedUIDs) == 0 {
		return true
	}
	for _, allowed := range s.AllowedUIDs {
		if uid == allowed {
			return true
		}
	}
	return false
}

func peerUID(conn net.Conn) (uint32, error) {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0, errors.New("not a unix connection")
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0, err
	}

	var cred *syscall.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	return cred.Uid, nil
}

// Call sends one request to the daemon.
func Call(ctx context.Context, path string, req Request) (Response, error) {
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "unix", path)
	if err != nil {
		return Response{}, err
	}
	defer conn.Close()

	deadline := time.Now().Add(45 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)

	// The server may reject an unauthorized peer without reading the request.
	// In that case writing can fail with EPIPE even though the rejection reply
	// was already sent, so still try to read it and report the real error.
	encErr := json.NewEncoder(conn).Encode(req)
	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		if encErr != nil {
			return Response{}, encErr
		}
		return Response{}, err
	}
	return resp, nil
}
