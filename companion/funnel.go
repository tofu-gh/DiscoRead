package main

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// tailscaleCLI finds the tailscale command: on PATH, or where the Mac and
// Windows apps keep it.
func tailscaleCLI() string {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{"/opt/homebrew/bin/tailscale", "/usr/local/bin/tailscale",
			"/Applications/Tailscale.app/Contents/MacOS/Tailscale"}
	case "windows":
		candidates = []string{os.Getenv("ProgramFiles") + `\Tailscale\tailscale.exe`}
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

// readServeStatus runs "tailscale serve status --json". Replaced in tests.
var readServeStatus = func() []byte {
	cli := tailscaleCLI()
	if cli == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, cli, "serve", "status", "--json").Output()
	if err != nil {
		return nil
	}
	return out
}

// FunnelAddress returns this computer's public Funnel address when Funnel is
// on and passes to the helper's port, or "".
func FunnelAddress(port int) string {
	return parseFunnel(readServeStatus(), port)
}

func parseFunnel(data []byte, port int) string {
	if len(data) == 0 {
		return ""
	}
	var cfg struct {
		Web map[string]struct {
			Handlers map[string]struct {
				Proxy string
			}
		}
		AllowFunnel map[string]bool
	}
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	for hostPort, allowed := range cfg.AllowFunnel {
		if !allowed {
			continue
		}
		h := cfg.Web[hostPort].Handlers["/"]
		if !proxiesTo(h.Proxy, port) {
			continue
		}
		host, p, err := net.SplitHostPort(hostPort)
		if err != nil || !strings.HasSuffix(host, ".ts.net") {
			continue
		}
		if p == "443" {
			return "https://" + host
		}
		return "https://" + host + ":" + p
	}
	return ""
}

// proxiesTo reports whether a serve target points at this computer's port.
func proxiesTo(target string, port int) bool {
	if target == "" {
		return false
	}
	if !strings.Contains(target, "://") {
		target = "http://" + target
	}
	u, err := url.Parse(target)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return false
	}
	return u.Port() == strconv.Itoa(port)
}
