package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func petAccessPreference() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agy-orbit-hud", "window-marker"), nil
}

func petWindowAccessEnabled() bool {
	path, err := petAccessPreference()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && string(data) == "on\n"
}

func requestPetAccess(args []string) error {
	lang := effectiveLanguage()
	if runtime.GOOS != "darwin" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return fmt.Errorf("%s", hudText(lang, "Run pet-access in the local Mac terminal where you use agy.", "请在运行 agy 的 Mac 本地终端里执行 pet-access。"))
	}
	path, err := petAccessPreference()
	if err != nil {
		return err
	}
	if len(args) == 1 && args[0] == "off" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		stopDesktopPets()
		fmt.Println(hudText(lang, "The HUD will use the in-terminal cat.", "已切换为 agy 内的字符猫。"))
		return nil
	}
	if len(args) != 0 {
		return fmt.Errorf("usage: agy-hud pet-access [off]")
	}
	if err := prepareDesktopPet(); err != nil {
		return err
	}
	cache, err := desktopCache()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if err := writeAtomic(path, []byte("on\n"), 0600); err != nil {
		return err
	}
	fmt.Println(hudText(lang, "The pixel cat locates this session's four colored cells inside its terminal window. Frames are processed locally in memory.", "像素猫通过当前终端窗口里的四个色块定位 agy 会话，画面仅在本机内存中处理。"))
	if err := exec.Command(nativePetPath(cache), "--request-window-access").Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return fmt.Errorf("%s", hudText(lang, "Allow Screen Recording for the requesting app in System Settings, then reopen that terminal and start agy.", "请在系统设置的「屏幕录制」中允许系统提示的程序，再重新打开该终端并启动 agy。"))
		}
		return err
	}
	fmt.Println(hudText(lang, "Window access is ready. Start agy in this terminal.", "已获窗口权限。在这个终端启动 agy 即可。"))
	return nil
}
