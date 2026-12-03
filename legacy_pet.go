package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
)

// Version 0.2.x companions watched their session directory for a quit file.
// A marker retires the old overlay while leaving its agy process running.
func retireLegacyDesktopPets() error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	return retireLegacyPetsIn(filepath.Join(cache, "agy-orbit-hud", "pets"))
}

func retireLegacyPetsIn(root string) error {
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if !entry.IsDir() || err != nil || pid <= 1 || strconv.Itoa(pid) != entry.Name() {
			continue
		}
		quit := filepath.Join(root, entry.Name(), "quit")
		file, err := os.OpenFile(quit, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if os.IsExist(err) || os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := file.Close(); err != nil {
			return err
		}
	}
	return nil
}
