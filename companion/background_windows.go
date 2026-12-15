//go:build windows

package main

import "syscall"

// detachConsole closes the console window a login-started helper would get.
func detachConsole() {
	_, _, _ = syscall.NewLazyDLL("kernel32.dll").NewProc("FreeConsole").Call()
}
