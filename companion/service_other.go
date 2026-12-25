//go:build !darwin && !linux && !windows

package main

import "errors"

func installService(exe string, args []string) error {
	return errors.New("-install isn't available on this system. Start DiscoRead with -background from your startup settings instead")
}

func uninstallService() error { return nil }

func stopService() {}
