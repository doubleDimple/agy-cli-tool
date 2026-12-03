//go:build !windows
// +build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
)

const hudExecutableName = "agy-hud"

func installedCommand(bin, mode string) string { return shellPath(bin) + " " + mode }

func tryHUDDirectoryLock(dir string) (*os.File, error) {
	file, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func lockContended(err error) bool { return errors.Is(err, syscall.EWOULDBLOCK) }

func platformSessionID() string {
	// A POSIX session survives intermediate sh -c hook wrappers.
	sid, _, errno := syscall.Syscall(syscall.SYS_GETSID, 0, 0, 0)
	if errno == 0 {
		return fmt.Sprintf("sid:%d", sid)
	}
	return "pid:" + strconv.Itoa(os.Getppid())
}
