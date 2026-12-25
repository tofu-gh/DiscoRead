//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func installService(exe string, args []string) error {
	if out, err := runCommand("reg", "add", runKey, "/v", "DiscoRead", "/t", "REG_SZ", "/d", windowsRunValue(exe, args), "/f"); err != nil {
		return fmt.Errorf("couldn't add DiscoRead to startup: %s", out)
	}
	// Start it now, detached and without a window.
	cmd := exec.Command(exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	return cmd.Start()
}

func uninstallService() error {
	_, _ = runCommand("reg", "delete", runKey, "/v", "DiscoRead", "/f")
	stopService()
	return nil
}

// stopService ends the background copy, never this process: the installed
// discoread.exe may be the one running -install or -uninstall.
func stopService() {
	_, _ = runCommand("taskkill", "/F", "/IM", "discoread.exe", "/FI", fmt.Sprintf("PID ne %d", os.Getpid()))
}
