package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTmuxLocalizedDetailsAndIndependentFrames(t *testing.T) {
	now := time.Unix(600, 0)
	s := desktopSnapshot{
		Project: "app", Branch: "feature*", Model: "Gemini", Lang: "en",
		State: "working", Input: petCount(141), Output: petCount(22),
		TurnInput: petCount(32), TurnOutput: petCount(12),
		Quota: "5h 80% used · resets in 4m", OtherQuota: "7d 21% used · resets in 2d",
		Tasks: 1, Agents: 2, TerminalWidth: 120,
	}
	current := tmuxView(s, now)
	if next := tmuxView(s, now.Add(250*time.Millisecond)); current[5] == next[5] {
		t.Fatal("a working pet must animate without another agy callback")
	}
	for i, want := range []string{"Working  ·  app  ·  feature*  ·  Gemini", "Turn in/out 32/12", "5h 80% used · resets in 4m", "7d 21% used · resets in 2d"} {
		if !strings.Contains(current[i], want) {
			t.Fatalf("lost detail %q in %q", want, current[i])
		}
	}
	if !strings.Contains(current[1], "Session in/out 141/22") || !strings.Contains(current[3], "Agents 2") || current[4] != "" {
		t.Fatalf("unexpected active view: %q", current)
	}
	s.Lang, s.State, s.DoneUntil = "zh", "idle", now.Add(6*time.Second).Unix()
	done := tmuxView(s, now)
	if !strings.Contains(done[4], "完成 ↑32 ↓12") || !strings.Contains(done[1], "会话入/出 141/22") || done[5] != restingCat {
		t.Fatalf("unexpected Chinese completion: %q", done)
	}
	idle := tmuxView(s, now.Add(6*time.Second))
	if idle[4] != "" || idle[5] != restingCat || !strings.Contains(idle[1], "本轮入/出 32/12") {
		t.Fatalf("expiry must keep the previous turn available on click: %q", idle)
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
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("snapshot permissions: %v, %v", info, err)
	}
}
