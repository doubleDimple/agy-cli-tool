package main

import (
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
)

//go:embed native/macos/Pet.m
var macPetMain []byte

//go:embed native/macos/PetAnchor.h
var macPetAnchor []byte

//go:embed native/macos/PetWindowImage.h
var macPetImages []byte

// An installed HUD can compile the same Mac sources as the repository build.
var petSources = [...]struct {
	name string
	data []byte
}{{"Pet.m", macPetMain}, {"PetAnchor.h", macPetAnchor}, {"PetWindowImage.h", macPetImages}}

type desktopSnapshot struct {
	Project        string     `json:"project"`
	Model          string     `json:"model"`
	Branch         string     `json:"branch"`
	State          string     `json:"state"`
	Lang           string     `json:"lang"`
	Planning       bool       `json:"planning"`
	Confirm        bool       `json:"confirm"`
	DoneUntil      int64      `json:"done_until"`
	TurnInput      *int64     `json:"turn_input"`
	TurnOutput     *int64     `json:"turn_output"`
	Input          *int64     `json:"input"`
	Output         *int64     `json:"output"`
	Quota          string     `json:"quota"`
	OtherQuota     string     `json:"other_quota"`
	ContextPercent *float64   `json:"context_percent"`
	Agents         int        `json:"agents"`
	Tasks          int        `json:"tasks"`
	TerminalWidth  int        `json:"terminal_width,omitempty"`
	Marker         *petMarker `json:"marker,omitempty"`
}

// Four adjacent foreground blocks identify the current agy session on screen.
type petMarker [4]uint32

const petMarkerColumns = len(petMarker{}) + 1 // the blocks and a space

func sessionPetMarker(pid int) petMarker {
	// agy converts truecolor to xterm's palette if COLORTERM is unset.
	// Use the closest 24 non-gray cube colors per hue, assigning each
	// palette entry to just one hue (teal, ochre, blue, and orchid).
	palettes := [...][24]uint8{
		{72, 71, 66, 65, 78, 77, 73, 36, 35, 30, 108, 29, 79, 42, 41, 37, 114, 109, 84, 83, 43, 23, 74, 115},
		{137, 143, 173, 101, 179, 131, 107, 136, 167, 142, 95, 172, 144, 149, 100, 178, 209, 130, 180, 185, 106, 215, 113, 166},
		{62, 61, 68, 63, 67, 26, 25, 60, 69, 32, 56, 27, 31, 55, 104, 99, 24, 33, 57, 20, 19, 105, 54, 75},
		{133, 132, 169, 168, 97, 96, 134, 139, 138, 170, 175, 174, 98, 103, 205, 127, 140, 204, 126, 163, 176, 162, 91, 90},
	}
	levels := [...]uint32{0, 95, 135, 175, 215, 255}
	var marker petMarker
	for i, palette := range palettes {
		// Rotate each base-24 digit using only its higher digits. The
		// signature stays unique across the macOS PID range (24^4 slots).
		digit := pid % len(palette)
		pid /= len(palette)
		hash := sha256.Sum256([]byte(fmt.Sprintf("agy-orbit/%d/%d", i, pid)))
		cell := palette[(digit+int(hash[0]))%len(palette)] - 16
		marker[i] = levels[cell/36]<<16 | levels[cell/6%6]<<8 | levels[cell%6]
	}
	return marker
}

func (m petMarker) prefix() string {
	var b strings.Builder
	for _, rgb := range m {
		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm█", rgb>>16, rgb>>8&255, rgb&255)
	}
	b.WriteString("\x1b[0m ")
	return b.String()
}

func canRenderPetMarker(s hudState) bool {
	// Keep the text-only view in tiny panes so the project still fits.
	return s.Color && !s.ASCII && s.Width > 0 && hudContentWidth(s.Width) >= petMarkerColumns+len(restingCat)+5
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

func desktopCache() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agy-orbit-hud"), nil
}

func nativePetPath(cache string) string {
	hash := sha256.New()
	for _, src := range petSources {
		hash.Write(src.data)
	}
	return filepath.Join(cache, "native", fmt.Sprintf("%s-%x", runtime.GOARCH, hash.Sum(nil)[:8]), "OrbitPet")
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
	for _, src := range petSources {
		if err := os.WriteFile(filepath.Join(staging, src.name), src.data, 0600); err != nil {
			return err
		}
	}
	out := filepath.Join(staging, "OrbitPet")
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/xcrun", "clang", "-O2", "-fobjc-arc", "-framework", "Cocoa", "-framework", "CoreGraphics", filepath.Join(staging, "Pet.m"), "-o", out)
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

func updateDesktopPet(s hudState) (bool, *petMarker) {
	if runtime.GOOS != "darwin" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" ||
		os.Getenv(liveDirEnv) != "" {
		return false, nil
	}
	cache, err := desktopCache()
	if err != nil {
		return false, nil
	}
	enabled := os.Getenv("AGY_HUD_PET") != "off" && petWindowAccessEnabled()
	term, color := strings.ToLower(os.Getenv("TERM")), strings.ToLower(os.Getenv("COLORTERM"))
	palette := strings.Contains(term, "256color") || strings.Contains(term, "direct") || color == "truecolor" || color == "24bit"
	canShow := enabled && palette && canRenderPetMarker(s)
	if !canShow {
		if _, err := os.Stat(filepath.Join(cache, "pets")); err != nil {
			return false, nil
		}
	}
	exe := nativePetPath(cache)
	if _, err := os.Stat(exe); err != nil {
		return false, nil
	}
	pid := desktopAgentPID()
	if pid < 2 {
		return false, nil
	}
	dir := filepath.Join(cache, "pets", strconv.Itoa(pid))
	if !canShow {
		if _, err := os.Stat(dir); err == nil {
			// Remove the current anchor before another terminal can be
			// matched. Only this session's existing companion is affected.
			if enabled {
				data, err := json.Marshal(desktopData(s))
				if err == nil {
					_ = writeAtomic(filepath.Join(dir, "status.json"), data, 0600)
				}
			} else {
				_ = os.WriteFile(filepath.Join(dir, "quit"), nil, 0600)
			}
		}
		return false, nil
	}
	if os.MkdirAll(dir, 0700) != nil {
		return false, nil
	}
	view := desktopData(s)
	marker := sessionPetMarker(pid)
	view.Marker = &marker
	data, err := json.Marshal(view)
	if err != nil {
		return false, nil
	}
	path := filepath.Join(dir, "status.json")
	if writeAtomic(path, data, 0600) != nil {
		return false, nil
	}

	// OrbitPet owns pet.lock while alive. A separate launch lock serializes
	// startup without racing the child's attempt to acquire its lifetime lock.
	start, err := os.OpenFile(filepath.Join(dir, "launch.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false, &marker
	}
	defer start.Close()
	if syscall.Flock(int(start.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return false, &marker
	}
	defer syscall.Flock(int(start.Fd()), syscall.LOCK_UN)
	guard, err := os.OpenFile(filepath.Join(dir, "pet.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false, &marker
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
				return false, &marker
			}
			cmd := exec.Command(exe, "--state", path, "--pid", strconv.Itoa(pid), "--terminal", strconv.Itoa(terminalAncestor(pid)))
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
			if cmd.Start() == nil {
				_ = cmd.Process.Release()
			}
		}
		return false, &marker
	}
	if err != syscall.EWOULDBLOCK {
		return false, &marker
	}
	_, err = os.Stat(filepath.Join(dir, "visible"))
	return err == nil, &marker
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
	cmd.Env = append(os.Environ(), "AGY_HUD_OWNER_PID="+strconv.Itoa(os.Getpid()))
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
