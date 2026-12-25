//go:build linux

package main

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Running -install while an older copy runs in the background replaces it,
// with no -uninstall first.
func TestInstallReplacesRunningCopy(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir+"/config")

	// The "old copy": healthy on the port, bound on all addresses as the helper is.
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"app":"discoread"}`)) })
	ln, err := net.Listen("tcp4", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	old := &http.Server{Handler: handler}
	go old.Serve(ln)

	var mu sync.Mutex
	var calls []string
	var newCopy *http.Server
	runCommand = func(name string, args ...string) (string, error) {
		mu.Lock()
		defer mu.Unlock()
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		switch {
		case strings.HasSuffix(call, "stop discoread.service"):
			_ = old.Close()
		case strings.Contains(call, "enable --now") && newCopy == nil:
			l, err := net.Listen("tcp4", ":"+itoaPort(port))
			if err == nil {
				newCopy = &http.Server{Handler: handler}
				go newCopy.Serve(l)
			}
		}
		return "", nil
	}
	defer func() { runCommand = defaultRunCommand }()

	var out strings.Builder
	if err := Install(port, &out); err != nil {
		t.Fatalf("Install: %v\ncalls: %v", err, calls)
	}
	if newCopy == nil {
		t.Fatalf("the new copy never started; calls: %v", calls)
	}
	newCopy.Close()
	if !strings.Contains(out.String(), "runs in the background") {
		t.Fatalf("output: %s", out.String())
	}
}

func itoaPort(p int) string { return strconv.Itoa(p) }
