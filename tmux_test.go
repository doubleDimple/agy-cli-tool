package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTmuxLocalizedDetailsAndIndependentFrames(t *testing.T) {
	now := time.Unix(600, 0)
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_ASCII", "")
	s := petStats{
		Project: "app", Branch: "feature*", Model: "Gemini", Lang: "en",
		State: "working", Input: petCount(141), Output: petCount(22),
		TurnInput: petCount(32), TurnOutput: petCount(12),
		Quota: "5h 80% used · resets in 4m", OtherQuota: "7d 21% used · resets in 2d",
		Tasks: 1, Agents: 2, TerminalWidth: 120,
	}
	current := tmuxView(s, now)
	next := tmuxView(s, now.Add(250*time.Millisecond))
	if strings.Join(current[5:], "") == strings.Join(next[5:], "") {
		t.Fatal("a working pet must animate without another agy callback")
	}
	for i, want := range []string{"Working · app · feature* · Gemini", "Turn in/out 32/12", "5h 80% used · resets in 4m", "7d 21% used · resets in 2d"} {
		if !strings.Contains(current[i], want) {
			t.Fatalf("lost detail %q in %q", want, current[i])
		}
	}
	if !strings.Contains(current[1], "Session in/out 141/22") || !strings.Contains(current[3], "Agents 2") || current[4] != "" {
		t.Fatalf("unexpected active view: %q", current)
	}
	s.Lang, s.State, s.DoneUntil = "zh", "idle", now.Add(6*time.Second).Unix()
	done := tmuxView(s, now)
	if !strings.Contains(done[4], "完成 ↑32 ↓12") || !strings.Contains(done[1], "会话入/出 141/22") {
		t.Fatalf("unexpected Chinese completion: %q", done)
	}
	idle := tmuxView(s, now.Add(6*time.Second))
	if idle[4] != "" || strings.Join(done[5:], "") != strings.Join(idle[5:], "") || !strings.Contains(idle[1], "本轮入/出 32/12") {
		t.Fatalf("expiry must keep the previous turn available on click: %q", idle)
	}
}

func TestTmuxOnlySpriteCanSupplyStyles(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	t.Setenv("AGY_HUD_ASCII", "")
	view := tmuxView(petStats{Project: "app#[fg=red]\x1b[31m", State: "idle"}, time.Unix(600, 0))
	if !strings.Contains(view[0], "app##[fg=red]") || strings.ContainsRune(view[0], '\x1b') {
		t.Fatal("project name was not displayed literally")
	}
	pixels := strings.Join(view[5:], "")
	if !strings.Contains(pixels, "#[") || strings.ContainsRune(pixels, '\x1b') {
		t.Fatal("tmux needs its own style syntax for pixel cells")
	}
	t.Setenv("NO_COLOR", "1")
	view = tmuxView(petStats{State: "idle"}, time.Unix(600, 0))
	for _, line := range view[5:] {
		if len(line) != orbitSpriteWidth || strings.Contains(line, "#[") {
			t.Fatalf("monochrome orbit must retain all four rows: %q", line)
		}
	}
}

func TestTmuxSnapshotContainsOnlyDisplayFields(t *testing.T) {
	dir := t.TempDir()
	s := hudState{ConversationID: "private-id", Workspace: "/private/work/path",
		Project: "api", Model: "Gemini", TurnInput: petCount(40), Width: 92}
	if err := writeTmuxSnapshot(dir, s); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "tmux-view.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "private") || !strings.Contains(string(data), "api") || !strings.Contains(string(data), "40") {
		t.Fatalf("incorrect tmux snapshot: %s", data)
	}
	if info, err := os.Stat(path); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatalf("snapshot permissions: %v, %v", info, err)
	}
}
