package dbusapi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeScript(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pkcheck")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPolkitAllow(t *testing.T) {
	path := writeScript(t, "exit 0")
	p := &Polkit{Path: path, Action: ActionID, CacheTTL: time.Minute}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := p.Authorize(ctx, ":1.42", true); err != nil {
		t.Fatal(err)
	}
}

func TestPolkitDeny(t *testing.T) {
	path := writeScript(t, "echo denied >&2; exit 1")
	p := &Polkit{Path: path, Action: ActionID}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := p.Authorize(ctx, ":1.42", false); err == nil {
		t.Fatal("Authorize() = nil, want denial")
	}
}
