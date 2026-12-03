package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

//go:embed native/macos/Pet.m
var macPetSource []byte

type desktopSnapshot struct {
	Project        string   `json:"project"`
	Model          string   `json:"model"`
	Branch         string   `json:"branch"`
	State          string   `json:"state"`
	Lang           string   `json:"lang"`
	Planning       bool     `json:"planning"`
	Confirm        bool     `json:"confirm"`
	DoneUntil      int64    `json:"done_until"`
	TurnInput      *int64   `json:"turn_input"`
	TurnOutput     *int64   `json:"turn_output"`
	Input          *int64   `json:"input"`
	Output         *int64   `json:"output"`
	Quota          string   `json:"quota"`
	OtherQuota     string   `json:"other_quota"`
	ContextPercent *float64 `json:"context_percent"`
	Agents         int      `json:"agents"`
	Tasks          int      `json:"tasks"`
	TerminalWidth  int      `json:"terminal_width,omitempty"`
	TerminalRows   int      `json:"terminal_rows,omitempty"`
}

func desktopData(s hudState) desktopSnapshot {
	branch := cleanLabel(s.Branch)
	if s.Dirty && branch != "" {
		branch += "*"
	}
	quota := func(label, value, reset string) string {
		if value == "" {
			return ""
		}
		line := strings.TrimSpace(label + " " + value)
		if reset != "" {
			line += " · " + reset
		}
		return cleanLabel(line)
	}
	return desktopSnapshot{Project: cleanLabel(s.Project), Model: cleanLabel(s.Model), Branch: branch, State: s.State,
		Lang: s.Lang, Planning: s.Planning, Confirm: s.Confirm, DoneUntil: s.DoneUntil,
		TurnInput: s.TurnInput, TurnOutput: s.TurnOutput, Input: s.Input, Output: s.Output,
		Quota: quota(s.QuotaLabel, s.QuotaValue, s.QuotaReset), OtherQuota: quota(s.OtherQuotaLabel, s.OtherQuotaValue, s.OtherQuotaReset),
		ContextPercent: s.ContextPercent, Agents: s.RunningAgents, Tasks: s.BackgroundTasks, TerminalWidth: s.Width}
}

// The status hook's stdin is a JSON pipe. Query its controlling terminal for
// the number of rows so the native companion can leave agy's own footer clear.
func desktopTerminalRows() int {
	tty, err := os.OpenFile("/dev/tty", os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return 0
	}
	defer tty.Close()
	var size struct{ rows, columns, xPixels, yPixels uint16 }
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, tty.Fd(), syscall.TIOCGWINSZ, uintptr(unsafe.Pointer(&size)))
	if errno != 0 {
		return 0
	}
	return int(size.rows)
}

func desktopCache() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agy-orbit-hud"), nil
}

func nativePetPath(cache string) string {
	hash := sha256.Sum256(macPetSource)
	return filepath.Join(cache, "native", fmt.Sprintf("%s-%x", runtime.GOARCH, hash[:8]), "OrbitPet")
}

// Compile once at setup, never inside a status callback. The core renderer
// remains usable on Macs without the optional Xcode command line tools.
func prepareDesktopPet() error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	cache, err := desktopCache()
	if err != nil {
		return err
	}
	dest := nativePetPath(cache)
	if st, err := os.Stat(dest); err == nil && st.Mode().IsRegular() && st.Mode()&0111 != 0 {
		return nil
	}
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(dir, ".build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	out := filepath.Join(staging, "OrbitPet")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/xcrun", "clang", "-O2", "-fobjc-arc", "-framework", "Cocoa", "-framework", "CoreGraphics", "-x", "objective-c", "-", "-o", out)
	cmd.Stdin = bytes.NewReader(macPetSource)
	if message, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("building OrbitPet: %w: %s", err, strings.TrimSpace(string(message)))
	}
	return os.Rename(out, dest)
}

// Only inspect ancestors of this invocation; never read their arguments.
func desktopAgentPID() int {
	if forced, err := strconv.Atoi(os.Getenv("AGY_HUD_OWNER_PID")); err == nil && forced > 1 {
		return forced
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	for pid, depth := os.Getppid(), 0; pid > 1 && depth < 6; depth++ {
		data, err := exec.CommandContext(ctx, "/bin/ps", "-p", strconv.Itoa(pid), "-o", "ppid=,comm=").Output()
		if err != nil {
			break
		}
		record := strings.TrimSpace(string(data))
		i := strings.IndexAny(record, " \t")
		if i < 0 {
			break
		}
		name := filepath.Base(strings.TrimSpace(record[i:]))
		if name == "agy" || name == "agy.real" || name == "antigravity-cli" {
			return pid
		}
		pid, err = strconv.Atoi(record[:i])
		if err != nil {
			break
		}
	}
	return 0
}

func terminalAncestor(pid int) int {
	ctx, cancel := context.WithTimeout(context.Background(), 220*time.Millisecond)
	defer cancel()
	for i := 0; pid > 1 && i < 12; i++ {
		data, err := exec.CommandContext(ctx, "/bin/ps", "-ww", "-p", strconv.Itoa(pid), "-o", "ppid=,comm=").Output()
		if err != nil {
			break
		}
		record := strings.TrimSpace(string(data))
		at := strings.IndexAny(record, " \t")
		if at < 0 {
			break
		}
		command := strings.TrimSpace(record[at:])
		// An ordinary shell inside a GUI app is descended from its main
		// process (possibly via login or a terminal server).
		if strings.Contains(command, ".app/Contents/MacOS/") && !strings.Contains(command, "/Frameworks/") {
			return pid
		}
		pid, err = strconv.Atoi(record[:at])
		if err != nil {
			break
		}
	}
	return 0
}

func updateDesktopPet(s hudState) bool {
	if runtime.GOOS != "darwin" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" ||
		os.Getenv(liveDirEnv) != "" || os.Getenv("AGY_HUD_PET") == "off" {
		return false
	}
	cache, err := desktopCache()
	if err != nil {
		return false
	}
	exe := nativePetPath(cache)
	if _, err := os.Stat(exe); err != nil {
		return false
	}
	pid := desktopAgentPID()
	if pid < 2 {
		return false
	}
	dir := filepath.Join(cache, "pets", strconv.Itoa(pid))
	if os.MkdirAll(dir, 0700) != nil {
		return false
	}
	view := desktopData(s)
	view.TerminalRows = desktopTerminalRows()
	data, err := json.Marshal(view)
	if err != nil {
		return false
	}
	path := filepath.Join(dir, "status.json")
	if writeAtomic(path, data, 0600) != nil {
		return false
	}

	// OrbitPet owns pet.lock while alive. A separate launch lock serializes
	// startup without racing the child's attempt to acquire its lifetime lock.
	start, err := os.OpenFile(filepath.Join(dir, "launch.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false
	}
	defer start.Close()
	if syscall.Flock(int(start.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return false
	}
	defer syscall.Flock(int(start.Fd()), syscall.LOCK_UN)
	guard, err := os.OpenFile(filepath.Join(dir, "pet.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false
	}
	defer guard.Close()
	if err = syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		_ = syscall.Flock(int(guard.Fd()), syscall.LOCK_UN)
		stamp := filepath.Join(dir, "launch")
		st, err := os.Stat(stamp)
		if err != nil || time.Since(st.ModTime()) > 4*time.Second {
			pruneDesktopPets(filepath.Dir(dir))
			_ = os.Remove(filepath.Join(dir, "visible"))
			_ = os.Remove(filepath.Join(dir, "quit"))
			if os.WriteFile(stamp, nil, 0600) != nil {
				return false
			}
			window := "0"
			if os.Getenv("AGY_HUD_PET_FRONT") == "1" {
				window = "-1"
			}
			cmd := exec.Command(exe, "--state", path, "--pid", strconv.Itoa(pid), "--terminal", strconv.Itoa(terminalAncestor(pid)), "--window", window)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			if cmd.Start() == nil {
				_ = cmd.Process.Release()
			}
		}
		return false
	}
	if err != syscall.EWOULDBLOCK {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "visible"))
	return err == nil
}

// A terminated terminal can leave a last snapshot behind. On later launches
// remove only our own files in directories whose owner no longer exists.
func pruneDesktopPets(root string) {
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 || !entry.IsDir() || syscall.Kill(pid, 0) != syscall.ESRCH {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		for _, name := range []string{"status.json", "launch", "visible", "quit", "launch.lock", "pet.lock"} {
			_ = os.Remove(filepath.Join(dir, name))
		}
		_ = os.Remove(dir)
	}
}

// Ask existing companions to exit when uninstalling while agy is still open.
func stopDesktopPets() {
	if runtime.GOOS != "darwin" {
		return
	}
	cache, err := desktopCache()
	if err != nil {
		return
	}
	root := filepath.Join(cache, "pets")
	pruneDesktopPets(root)
	dirs, _ := os.ReadDir(root)
	for _, entry := range dirs {
		if !entry.IsDir() {
			continue
		}
		if pid, err := strconv.Atoi(entry.Name()); err == nil && pid > 1 {
			_ = os.WriteFile(filepath.Join(root, entry.Name(), "quit"), nil, 0600)
		}
	}
}

// Keep the user's terminal as agy's controlling terminal. Its settings may
// contain credentials, so pass a private file rather than an inline JSON arg.
func runPet(args []string) error {
	if runtime.GOOS != "darwin" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return runLive(args)
	}
	if err := prepareDesktopPet(); err != nil {
		return err
	}
	agy, err := exec.LookPath("agy")
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	options, err := hudArgs(args, self, "status")
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "agy-orbit-pet-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "settings.json")
	if err = os.WriteFile(path, []byte(options[1]), 0600); err != nil {
		return err
	}
	options[1] = path
	cmd := exec.Command(agy, options...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "AGY_HUD_OWNER_PID="+strconv.Itoa(os.Getpid()), "AGY_HUD_PET_FRONT=1")
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err = cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case err := <-done:
			return err
		case sig := <-signals:
			if sig != os.Interrupt {
				_ = cmd.Process.Signal(sig)
			}
		}
	}
}
