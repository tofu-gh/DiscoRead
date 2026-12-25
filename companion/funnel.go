package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// tailscaleRunning reports whether Tailscale is installed here and signed in.
// Replaced in tests.
var tailscaleRunning = func() bool {
	cli := tailscaleCLI()
	if cli == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, cli, "status", "--json").Output()
	if err != nil {
		return false
	}
	var st struct{ BackendState string }
	return json.Unmarshal(out, &st) == nil && st.BackendState == "Running"
}

// turnOnFunnel runs "tailscale funnel --bg <port>" in the terminal, so the
// person sees Tailscale's own messages, such as the page that approves
// Funnel for their account. Replaced in tests.
var turnOnFunnel = func(port int, out io.Writer) error {
	cli := tailscaleCLI()
	if cli == "" {
		return errors.New("tailscale isn't installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, "funnel", "--bg", strconv.Itoa(port))
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, out, out
	return cmd.Run()
}

// OfferFunnel asks whether to turn on Funnel when Tailscale runs here but
// Funnel doesn't pass to the helper yet. No is the default: Funnel gives the
// helper a public address. It returns the Funnel address, or "".
func OfferFunnel(in *bufio.Reader, out io.Writer, port int) string {
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Tailscale Funnel (optional)")
	fmt.Fprintln(out, "  Tailscale is running here. Funnel gives DiscoRead a public https address, so")
	fmt.Fprintln(out, "  your status updates when you read away from home, with no Tailscale on the")
	fmt.Fprintln(out, "  e-reader, and shows each book's own cover. Only e-readers you've paired at")
	fmt.Fprintln(out, "  home can use it, and pairing never works through it.")
	fmt.Fprint(out, "  Turn on Funnel for DiscoRead? [y/N] ")
	line, _ := in.ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	if answer != "y" && answer != "yes" {
		fmt.Fprintln(out, "  Not turned on. Step 4 of the README explains how to add it later.")
		return ""
	}
	fmt.Fprintln(out, "  Turning on Funnel. If Tailscale shows a link, open it to approve Funnel")
	fmt.Fprintln(out, "  for your account, then come back here.")
	if err := turnOnFunnel(port, out); err != nil {
		fmt.Fprintf(out, "  Funnel couldn't be turned on (%v).\n", err)
		if runtime.GOOS == "darwin" {
			fmt.Fprintln(out, "  On a Mac, Funnel needs the open-source Tailscale: brew install tailscale.")
		}
		fmt.Fprintln(out, "  Step 4b of the README has the details.")
		return ""
	}
	addr := FunnelAddress(port)
	if addr == "" {
		fmt.Fprintln(out, "  Tailscale finished, but Funnel doesn't point at DiscoRead. Step 4b of the README has the details.")
	}
	return addr
}
