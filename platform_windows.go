package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const hudExecutableName = "agy-hud.exe"

func installedCommand(_ string, mode string) string {
	// agy executes hooks with cmd /c. Group the command so cmd preserves the
	// executable's quotes, including for profiles containing spaces or "&".
	return `("%USERPROFILE%\.local\bin\agy-hud.exe" ` + mode + ")"
}

func tryHUDDirectoryLock(dir string) (*os.File, error) {
	path := filepath.Join(dir, ".agy-hud.lock")
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// An exclusive, delete-on-close file serializes independent processes.
	// Windows closes the handle and removes the file even if a writer crashes.
	const deleteOnClose = 0x04000000
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|deleteOnClose, 0)
	if err != nil {
		return nil, &os.PathError{Op: "lock", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

func lockContended(err error) bool {
	const sharingViolation = syscall.Errno(32)
	return errors.Is(err, sharingViolation)
}

func platformSessionID() string {
	parent := os.Getppid()
	// The hook's cmd.exe process is new for every invocation. Use its parent
	// to correlate the initial, conversation-less sample on a legacy console.
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err == nil {
		defer syscall.CloseHandle(snapshot)
		var entry syscall.ProcessEntry32
		entry.Size = uint32(unsafe.Sizeof(entry))
		for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
			if int(entry.ProcessID) == parent {
				if strings.EqualFold(syscall.UTF16ToString(entry.ExeFile[:]), "cmd.exe") && entry.ParentProcessID != 0 {
					parent = int(entry.ParentProcessID)
				}
				break
			}
		}
	}
	return "pid:" + strconv.Itoa(parent)
}
