package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
)

// NormalizeRemote turns what a person types into a URL the plugin can use:
// "100.101.102.103" and "my-mac" get http:// and the helper's port, and a
// Funnel address keeps https:// on the standard port.
func NormalizeRemote(text string, port int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	scheme := "http"
	if i := strings.Index(text, "://"); i >= 0 {
		scheme, text = strings.ToLower(text[:i]), text[i+3:]
	}
	if i := strings.Index(text, "/"); i >= 0 {
		text = text[:i]
	}
	if text == "" {
		return ""
	}
	if scheme == "http" {
		if _, _, err := net.SplitHostPort(text); err != nil {
			text = fmt.Sprintf("%s:%d", text, port)
		}
	}
	return scheme + "://" + text
}

// TailscaleAddresses lists this computer's Tailscale IPv4 addresses.
func TailscaleAddresses() []string {
	_, tailnet, _ := net.ParseCIDR("100.64.0.0/10")
	var out []string
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			if ipnet, ok := a.(*net.IPNet); ok {
				if ip := ipnet.IP.To4(); ip != nil && tailnet.Contains(ip) {
					out = append(out, ip.String())
				}
			}
		}
	}
	return out
}

// isInteractive reports whether a person can answer questions: stdin is a
// terminal, not /dev/null (which is also a character device).
func isInteractive() bool {
	if runningInBackground {
		return false
	}
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	if null, err := os.Stat(os.DevNull); err == nil && os.SameFile(info, null) {
		return false
	}
	return true
}

// background is set by -background: no questions are asked.
var runningInBackground bool

// AskRemote asks once, on first run in a terminal, for the optional
// away-from-home address. When Funnel already passes to the helper, its
// address is the default, so Return accepts it.
func AskRemote(in io.Reader, out io.Writer, port int, tailscale []string, funnel string) string {
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Away from home (optional)")
	fmt.Fprintln(out, "  To update your status when you read away from home, enter this computer's")
	fmt.Fprintln(out, "  Tailscale address. Step 4 of the README explains the options.")
	switch {
	case funnel != "":
		fmt.Fprintf(out, "  Funnel is on for DiscoRead here: %s\n", funnel)
		fmt.Fprintln(out, "  It also lets your status show each book's own cover.")
		fmt.Fprint(out, "  Press Return to use it, type another address, or type none to skip: ")
	case len(tailscale) > 0:
		fmt.Fprintf(out, "  Tailscale is running here. This computer's Tailscale address: %s\n", tailscale[0])
		fmt.Fprintf(out, "  For Tailscale on the e-reader, enter %s.\n", tailscale[0])
		fmt.Fprintf(out, "  For Funnel (no Tailscale needed on the e-reader, and book covers), first run:\n")
		fmt.Fprintf(out, "    tailscale funnel --bg %d\n", port)
		fmt.Fprintln(out, "  then run DiscoRead with -setup, and it finds the address by itself.")
		fmt.Fprint(out, "  Address, or press Return to skip: ")
	default:
		fmt.Fprintln(out, "  Examples: 100.101.102.103, my-mac, https://my-mac.tail1234.ts.net")
		fmt.Fprint(out, "  Address, or press Return to skip: ")
	}
	line, _ := bufio.NewReader(in).ReadString('\n')
	line = strings.TrimSpace(line)
	if funnel != "" && line == "" {
		line = funnel
	}
	if strings.EqualFold(line, "none") {
		line = ""
	}
	remote := NormalizeRemote(line, port)
	if remote == "" {
		fmt.Fprintln(out, "  Skipped. Run DiscoRead with -setup to add it later.")
	} else {
		fmt.Fprintf(out, "  Saved: %s\n", remote)
	}
	return remote
}
