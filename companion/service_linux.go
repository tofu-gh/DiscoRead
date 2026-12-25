//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func unitPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "systemd", "user", "discoread.service")
}

func installService(exe string, args []string) error {
	if _, err := runCommand("systemctl", "--user", "--version"); err != nil {
		return fmt.Errorf("this Linux has no systemd user services. Start DiscoRead from your desktop's autostart settings instead, with: %s -background", exe)
	}
	path := unitPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(systemdUnit(exe, args)), 0o644); err != nil {
		return err
	}
	if out, err := runCommand("systemctl", "--user", "daemon-reload"); err != nil {
		return fmt.Errorf("systemctl daemon-reload failed: %s", out)
	}
	if out, err := runCommand("systemctl", "--user", "enable", "--now", "discoread.service"); err != nil {
		return fmt.Errorf("systemctl couldn't start DiscoRead: %s", out)
	}
	// Restart, in case an older copy was already running.
	_, _ = runCommand("systemctl", "--user", "restart", "discoread.service")
	return nil
}

// stopService stops the background copy and leaves it set up.
func stopService() {
	_, _ = runCommand("systemctl", "--user", "stop", "discoread.service")
}

func uninstallService() error {
	_, _ = runCommand("systemctl", "--user", "disable", "--now", "discoread.service")
	if err := os.Remove(unitPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	_, _ = runCommand("systemctl", "--user", "daemon-reload")
	return nil
}
