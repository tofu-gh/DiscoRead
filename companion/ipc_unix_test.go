//go:build !windows

package main

import (
	"net"
	"path/filepath"
	"testing"
)

func TestFindsDiscordSocketInTempDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("TMPDIR", dir)
	ln, err := net.Listen("unix", filepath.Join(dir, "discord-ipc-1"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, _ := ln.Accept()
		if c != nil {
			c.Close()
		}
	}()
	conn, err := dialDiscord()
	if err != nil {
		t.Fatalf("socket not found: %v", err)
	}
	conn.Close()
}
