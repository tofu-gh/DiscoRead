package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Background running: -install copies the helper to a stable place and asks
// the system to start it at login, hidden, with -background.

const serviceLabel = "io.github.tofu-gh.discoread"

// runCommand runs a system tool. Swappable in tests.
var runCommand = defaultRunCommand

func defaultRunCommand(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	return string(out), err
}

func dataDir() string {
	return filepath.Dir(configPath())
}

// codePath holds the current pairing code, so -code can show it while the
// helper runs in the background.
func codePath() string {
	return filepath.Join(dataDir(), "pairing-code.txt")
}

func saveCode(code string) {
	_ = os.MkdirAll(dataDir(), 0o700)
	_ = os.WriteFile(codePath(), []byte(code+"\n"), 0o600)
}

// pairingRequestPath holds a time until which pairing is open. -code and
// -install write it; the running helper reads it. Only this user can.
func pairingRequestPath() string {
	return filepath.Join(dataDir(), "pairing-open-until")
}

func requestPairing(d time.Duration) {
	_ = os.MkdirAll(dataDir(), 0o700)
	_ = os.WriteFile(pairingRequestPath(), []byte(fmt.Sprint(time.Now().Add(d).Unix())), 0o600)
}

func readPairingRequest() time.Time {
	data, err := os.ReadFile(pairingRequestPath())
	if err != nil {
		return time.Time{}
	}
	var unix int64
	if _, err := fmt.Sscan(string(data), &unix); err != nil {
		return time.Time{}
	}
	return time.Unix(unix, 0)
}

func clearPairingRequest() {
	_ = os.Remove(pairingRequestPath())
}

func readCode() string {
	data, err := os.ReadFile(codePath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// installedPath is where -install keeps its copy of the helper.
func installedPath(goos string) string {
	home, _ := os.UserHomeDir()
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "DiscoRead", "discoread")
	case "windows":
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(home, "AppData", "Local")
		}
		return filepath.Join(base, "DiscoRead", "discoread.exe")
	default:
		return filepath.Join(home, ".local", "bin", "discoread")
	}
}

func logPath(goos string) string {
	home, _ := os.UserHomeDir()
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Logs", "DiscoRead.log")
	default:
		return filepath.Join(dataDir(), "discoread.log")
	}
}

// copyExecutable copies the running helper to dst, unless it already is dst.
func copyExecutable(src, dst string) error {
	if same, _ := sameFile(src, dst); same {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		return replaceExecutable(dst, data)
	}
	return os.WriteFile(dst, data, 0o755)
}

func sameFile(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	return os.SameFile(ia, ib), nil
}

// serviceArgs are the arguments the background helper starts with.
func serviceArgs(port int) []string {
	args := []string{"-background"}
	if port != 7732 {
		args = append(args, "-port", fmt.Sprint(port))
	}
	return args
}

// ── Service definitions ────────────────────────────────────────────────────

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func launchdPlist(exe string, args []string, log string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>` + serviceLabel + `</string>
	<key>ProgramArguments</key>
	<array>
`)
	for _, a := range append([]string{exe}, args...) {
		b.WriteString("\t\t<string>" + xmlEscape(a) + "</string>\n")
	}
	b.WriteString(`	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>ThrottleInterval</key>
	<integer>10</integer>
	<key>ProcessType</key>
	<string>Interactive</string>
	<key>StandardOutPath</key>
	<string>` + xmlEscape(log) + `</string>
	<key>StandardErrorPath</key>
	<string>` + xmlEscape(log) + `</string>
</dict>
</plist>
`)
	return b.String()
}

func systemdQuote(s string) string {
	if strings.ContainsAny(s, " \t\"\\") {
		return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
	}
	return s
}

func systemdUnit(exe string, args []string) string {
	parts := []string{systemdQuote(exe)}
	for _, a := range args {
		parts = append(parts, systemdQuote(a))
	}
	return `[Unit]
Description=DiscoRead: KOReader reading status for Discord
After=network-online.target

[Service]
ExecStart=` + strings.Join(parts, " ") + `
Restart=always
RestartSec=10

[Install]
WantedBy=default.target
`
}

func windowsRunValue(exe string, args []string) string {
	parts := []string{`"` + exe + `"`}
	parts = append(parts, args...)
	return strings.Join(parts, " ")
}

// ── Install and uninstall ──────────────────────────────────────────────────

func portFree(port int) bool {
	ln, err := net.Listen("tcp4", fmt.Sprintf(":%d", port))
	if err != nil {
		return false
	}
	ln.Close()
	return true
}

func waitHealthy(port int, timeout time.Duration) bool {
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/healthcheck", port))
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				return true
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return false
}

// Install sets up background running and starts it.
func Install(port int, out io.Writer) error {
	if !portFree(port) && waitHealthy(port, time.Second) {
		// Usually an older background copy: stop it so this one replaces it.
		stopService()
		for i := 0; i < 50 && !portFree(port); i++ {
			time.Sleep(200 * time.Millisecond)
		}
		if !portFree(port) {
			return fmt.Errorf("DiscoRead is already open in another window. Close that window, then run -install again")
		}
	} else if !portFree(port) {
		return fmt.Errorf("port %d is in use by another program", port)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	dst := installedPath(runtime.GOOS)
	if err := copyExecutable(self, dst); err != nil {
		return fmt.Errorf("couldn't copy DiscoRead to %s: %w", dst, err)
	}
	_ = os.Remove(codePath()) // so a fresh code is read below
	requestPairing(PairingWindow)
	if err := installService(dst, serviceArgs(port)); err != nil {
		return err
	}
	if !waitHealthy(port, 15*time.Second) {
		return fmt.Errorf("DiscoRead was set up but didn't start. Its log is at %s", logPath(runtime.GOOS))
	}
	for i := 0; i < 20 && readCode() == ""; i++ {
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Fprintln(out, "DiscoRead now runs in the background, and starts by itself when you log in.")
	fmt.Fprintln(out, "You can close this window.")
	if code := readCode(); code != "" {
		fmt.Fprintf(out, "\n  Pairing code: %s (open for 10 minutes)\n", code)
	}
	if addrs := LANAddresses(); len(addrs) > 0 {
		fmt.Fprintf(out, "  Address, if your e-reader asks: %s\n", addrs[0])
	}
	cmd := shellQuote(dst)
	fmt.Fprintf(out, "\n  To see the pairing code again:\n    %s -code\n", cmd)
	fmt.Fprintf(out, "  To stop running in the background:\n    %s -uninstall\n", cmd)
	fmt.Fprintf(out, "  Log: %s\n", logPath(runtime.GOOS))
	return nil
}

// Uninstall stops background running and removes the installed copy.
// Pairings and settings are kept.
func Uninstall(out io.Writer) error {
	if err := uninstallService(); err != nil {
		return err
	}
	dst := installedPath(runtime.GOOS)
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(out, "Couldn't remove %s (%v). You can delete it yourself.\n", dst, err)
	}
	_ = os.Remove(dst + ".old")
	_ = os.Remove(codePath())
	clearPairingRequest()
	fmt.Fprintln(out, "DiscoRead no longer runs in the background. Your pairings are kept.")
	return nil
}

// ShowCode prints the pairing code of the running helper.
func ShowCode(port int, out io.Writer) error {
	if !waitHealthy(port, 2*time.Second) {
		return errors.New("DiscoRead isn't running. Open it, or run discoread -install")
	}
	code := readCode()
	if code == "" {
		return errors.New("DiscoRead is running, but its pairing code wasn't found. Restart it and try again")
	}
	requestPairing(PairingWindow)
	fmt.Fprintf(out, "Pairing code: %s\n", code)
	fmt.Fprintln(out, "Pairing is open for the next 10 minutes.")
	if addrs := LANAddresses(); len(addrs) > 0 {
		fmt.Fprintf(out, "Address, if your e-reader asks: %s\n", addrs[0])
	}
	return nil
}

// shellQuote quotes a path for pasting into Terminal or Command Prompt.
func shellQuote(path string) string {
	if !strings.ContainsAny(path, " '\"()&") {
		return path
	}
	if runtime.GOOS == "windows" {
		return `"` + path + `"`
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}
