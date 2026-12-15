//go:build !windows

package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Discord puts its socket in the first temp directory it finds. Flatpak and
// Snap builds nest it one level deeper.
func socketDirs() []string {
	var bases []string
	for _, name := range []string{"XDG_RUNTIME_DIR", "TMPDIR", "TMP", "TEMP"} {
		if dir := os.Getenv(name); dir != "" {
			bases = append(bases, dir)
		}
	}
	bases = append(bases, "/tmp", fmt.Sprintf("/run/user/%d", os.Getuid()))
	var dirs []string
	for _, base := range bases {
		dirs = append(dirs, base,
			filepath.Join(base, "app", "com.discordapp.Discord"),
			filepath.Join(base, "app", "com.discordapp.DiscordCanary"),
			filepath.Join(base, "snap.discord"),
			filepath.Join(base, ".flatpak", "dev.vencord.Vesktop", "xdg-run"),
		)
	}
	return dirs
}

func dialDiscord() (io.ReadWriteCloser, error) {
	for _, dir := range socketDirs() {
		for i := 0; i < 10; i++ {
			path := filepath.Join(dir, fmt.Sprintf("discord-ipc-%d", i))
			if _, err := os.Stat(path); err != nil {
				continue
			}
			if conn, err := net.DialTimeout("unix", path, 2*time.Second); err == nil {
				return conn, nil
			}
		}
	}
	return nil, errors.New("Discord is not running on this computer")
}
