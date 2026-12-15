//go:build windows

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

func dialDiscord() (io.ReadWriteCloser, error) {
	for i := 0; i < 10; i++ {
		pipe, err := os.OpenFile(fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i), os.O_RDWR, 0)
		if err == nil {
			return pipe, nil
		}
	}
	return nil, errors.New("Discord is not running on this computer")
}
