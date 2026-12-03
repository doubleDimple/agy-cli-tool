package main

import (
	"strings"
	"testing"
)

func TestPetRunsOnlyWhileTaskIsActive(t *testing.T) {
	for _, state := range []string{"working", "tool_use", "reviewing", "thinking", "confirm"} {
		for tick := int64(0); tick < 4; tick++ {
			a := petGlyph(state, true, false, false, tick)
			b := petGlyph(state, false, false, false, tick)
			if a != b || a != circlingGlyph[tick] || len(a) != len(circlingGlyph[0]) {
				t.Fatalf("%s: unexpected orbit frame %q / %q", state, a, b)
			}
			for _, r := range a {
				if r < 32 || r > 126 {
					t.Fatalf("non-ASCII orbit: %q", a)
				}
			}
			if a == petGlyph(state, false, false, false, tick+1) {
				t.Fatalf("static active orbit: %q", a)
			}
		}
	}
	for _, state := range []string{"idle", "error", "unknown", "initializing"} {
		if petGlyph(state, true, false, false, 0) != restingGlyph || petGlyph(state, true, false, true, 3) != restingGlyph {
			t.Fatalf("unexpected moving orbit for %q", state)
		}
	}
}

func TestPetSummaryHitAreaAndCompletion(t *testing.T) {
	in, out := int64(1200), int64(300)
	s := hudState{Project: "模型/api", State: "working", Planning: true, Width: 80,
		QuotaLabel: "5h", QuotaValue: "92% used", Input: &in, Output: &out}
	for _, lang := range []string{"en", "zh"} {
		s.Lang = lang
		line := renderPetSummary(s, false, nil, nil)
		if !strings.Contains(line, hudText(lang, "Planning", "规划中")) || strings.Contains(line, "92%") || strings.Contains(line, "tok") {
			t.Fatal(line)
		}
	}
	s.Confirm = true
	if got := renderPetSummary(s, true, nil, nil); !strings.Contains(got, "待确认") || strings.Contains(got, "完成") {
		t.Fatal(got)
	}
	s.Confirm, s.State, s.Lang = false, "idle", "en"
	if got := renderPetSummary(s, true, &in, &out); !strings.Contains(got, restingGlyph+" ✓ Done · +1.5k tok · 5h 92% used") {
		t.Fatal(got)
	}
	for s.Width = 1; s.Width <= 140; s.Width++ {
		line, start, end := petSummaryLayout(s, true, &in, &out)
		if columns(line) != hudContentWidth(s.Width) {
			t.Fatalf("width %d: %q", s.Width, line)
		}
		if i := strings.Index(line, restingGlyph); i < 0 {
			if start != 0 || end != 0 {
				t.Fatal("invisible orbit has a hit region")
			}
		} else if start != columns(line[:i])+1 || end != start+len(restingGlyph)-1 {
			t.Fatalf("incorrect bounds %d..%d: %q", start, end, line)
		}
		s.Color = true
		_, coloredStart, coloredEnd := petSummaryLayout(s, true, &in, &out)
		s.Color = false
		if start != coloredStart || end != coloredEnd {
			t.Fatal("SGR changed orbit position")
		}
	}
}
