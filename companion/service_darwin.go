//go:build darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func launchAgentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", serviceLabel+".plist")
}

func installService(exe string, args []string) error {
	path := launchAgentPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(launchdPlist(exe, args, logPath(runtime.GOOS))), 0o644); err != nil {
		return err
	}
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	_, _ = runCommand("launchctl", "bootout", domain+"/"+serviceLabel)
	_, _ = runCommand("launchctl", "enable", domain+"/"+serviceLabel)
	if out, err := runCommand("launchctl", "bootstrap", domain, path); err != nil {
		return fmt.Errorf("launchctl couldn't start DiscoRead: %s", out)
	}
	return nil
}

// stopService stops the background copy and leaves it set up.
func stopService() {
	_, _ = runCommand("launchctl", "bootout", fmt.Sprintf("gui/%d/%s", os.Getuid(), serviceLabel))
}

func uninstallService() error {
	domain := fmt.Sprintf("gui/%d", os.Getuid())
	_, _ = runCommand("launchctl", "bootout", domain+"/"+serviceLabel)
	if err := os.Remove(launchAgentPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
