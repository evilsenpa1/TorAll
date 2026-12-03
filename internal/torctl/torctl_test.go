package torctl

import (
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProgress(t *testing.T) {
	cookie := bytes.Repeat([]byte{0xab}, 32)
	dir := t.TempDir()
	cookiePath := filepath.Join(dir, "control.authcookie")
	if err := os.WriteFile(cookiePath, cookie, 0o600); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	errCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)

		line, err := r.ReadString('\n')
		if err != nil {
			errCh <- err
			return
		}
		wantAuth := "AUTHENTICATE " + hex.EncodeToString(cookie)
		if strings.TrimSpace(line) != wantAuth {
			errCh <- fmt.Errorf("auth line = %q, want %q", strings.TrimSpace(line), wantAuth)
			return
		}
		if _, err := fmt.Fprint(conn, "250 OK\r\n"); err != nil {
			errCh <- err
			return
		}

		line, err = r.ReadString('\n')
		if err != nil {
			errCh <- err
			return
		}
		if strings.TrimSpace(line) != "GETINFO status/bootstrap-phase" {
			errCh <- fmt.Errorf("getinfo line = %q", strings.TrimSpace(line))
			return
		}
		_, err = fmt.Fprint(conn,
			"250-status/bootstrap-phase=NOTICE BOOTSTRAP PROGRESS=100 TAG=done SUMMARY=\"Done\"\r\n"+
				"250 OK\r\n")
		errCh <- err
	}()

	c := &Controller{ControlAddr: ln.Addr().String(), CookiePath: cookiePath}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	progress, summary, err := c.Progress(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if progress != 100 {
		t.Fatalf("progress = %d, want 100", progress)
	}
	if !strings.Contains(summary, "PROGRESS=100") {
		t.Fatalf("summary = %q", summary)
	}
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
}

func TestNewNym(t *testing.T) {
	cookie := bytes.Repeat([]byte{0xcd}, 32)
	dir := t.TempDir()
	cookiePath := filepath.Join(dir, "control.authcookie")
	if err := os.WriteFile(cookiePath, cookie, 0o600); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	errCh := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			errCh <- err
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)

		if _, err := r.ReadString('\n'); err != nil {
			errCh <- err
			return
		}
		if _, err := fmt.Fprint(conn, "250 OK\r\n"); err != nil {
			errCh <- err
			return
		}
		line, err := r.ReadString('\n')
		if err != nil {
			errCh <- err
			return
		}
		if strings.TrimSpace(line) != "SIGNAL NEWNYM" {
			errCh <- fmt.Errorf("command = %q", strings.TrimSpace(line))
			return
		}
		_, err = fmt.Fprint(conn, "250 OK\r\n")
		errCh <- err
	}()

	c := &Controller{ControlAddr: ln.Addr().String(), CookiePath: cookiePath}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := c.NewNym(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-errCh; err != nil {
		t.Fatal(err)
	}
}

func TestReadReply(t *testing.T) {
	lines, err := readReply(bufio.NewReader(strings.NewReader("250-foo=1\r\n250 OK\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != "foo=1" || lines[1] != "OK" {
		t.Fatalf("lines = %#v", lines)
	}
}

func TestReadReplyError(t *testing.T) {
	if _, err := readReply(bufio.NewReader(strings.NewReader("515 Authentication failed\r\n"))); err == nil {
		t.Fatal("readReply() = nil, want error")
	}
}
