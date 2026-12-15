//go:build windows

package main

import (
	"fmt"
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
	_, _ = runCommand("taskkill", "/IM", "discoread.exe", "/F")
	return nil
}
