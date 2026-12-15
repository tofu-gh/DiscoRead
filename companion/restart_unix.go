//go:build !windows

package main

import (
	"os"
	"syscall"
)

// restart replaces this process with the updated helper, keeping its window.
func restart(exe string) error {
	return syscall.Exec(exe, os.Args, os.Environ())
}
