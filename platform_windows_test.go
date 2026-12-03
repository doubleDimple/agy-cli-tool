package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestWindowsInstalledHook(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "Test & (Profile) %example%")
	t.Setenv("USERPROFILE", profile)
	bin := filepath.Join(profile, ".local", "bin", hudExecutableName)
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	// findstr.exe exercises the hook's executable path, verb and stdin using
	// a real Windows console program. The fixture never launches agy.
	image, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "findstr.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, image, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "cmd.exe /d /s /c " + installedCommand(bin, "status")}
	cmd.Stdin = strings.NewReader("status reached\r\n")
	output, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "status reached" {
		t.Fatalf("hook output %q, error %v", output, err)
	}
}
