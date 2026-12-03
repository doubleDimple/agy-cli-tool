package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestSessionMarkerMatchesSnapshotAndTerminalCells(t *testing.T) {
	marker := sessionPetMarker(12345)
	if marker != sessionPetMarker(12345) || marker == sessionPetMarker(12346) {
		t.Fatal("a session must retain its own marker")
	}
	var expected strings.Builder
	for _, rgb := range marker {
		fmt.Fprintf(&expected, "\x1b[38;2;%d;%d;%dm█", rgb>>16, rgb>>8&255, rgb&255)
	}
	expected.WriteString("\x1b[0m ")
	if marker.prefix() != expected.String() {
		t.Fatalf("incorrect marker cell sequence %q", marker.prefix())
	}
	snapshot, err := json.Marshal(desktopSnapshot{Marker: &marker})
	if err != nil {
		t.Fatal(err)
	}
	var fields struct{ Marker []uint32 }
	if err := json.Unmarshal(snapshot, &fields); err != nil || len(fields.Marker) != len(marker) {
		t.Fatalf("native helper cannot read the four swatches: %s", snapshot)
	}
	for i, rgb := range marker {
		if fields.Marker[i] != rgb {
			t.Fatal("the snapshot and terminal colors differ")
		}
	}
	snapshot, _ = json.Marshal(desktopSnapshot{})
	if strings.Contains(string(snapshot), `"marker"`) {
		t.Fatal("a disabled native companion must receive no marker")
	}
}

func TestSessionMarkerSurvives256ColorTerminals(t *testing.T) {
	cube := map[uint32]bool{0: true, 95: true, 135: true, 175: true, 215: true, 255: true}
	used := map[petMarker]bool{}
	for pid := 100; pid < 100000; pid += 79 {
		marker := sessionPetMarker(pid)
		if used[marker] {
			t.Fatalf("duplicate marker for PID %d", pid)
		}
		used[marker] = true
		for _, color := range marker {
			if !cube[color>>16] || !cube[color>>8&255] || !cube[color&255] {
				t.Fatalf("RGB %06x will be changed by a 256-color agy renderer", color)
			}
		}
	}
}

func TestMarkerFitsEveryHUDView(t *testing.T) {
	marker := sessionPetMarker(42)
	styles := regexp.MustCompile(`\x1b\[[0-9;]*m`)
	for width := 1; width <= 100; width++ {
		s := hudState{Width: width, Lang: "en", Color: true, State: "idle", Project: "测试-project-name"}
		for _, full := range []bool{false, true} {
			for _, visible := range []bool{false, true} {
				line := renderDesktopStatus(s, time.Now(), full, visible, &marker)
				if strings.HasPrefix(line, marker.prefix()) != canRenderPetMarker(s) {
					t.Fatalf("marker visibility at width %d (full=%v visible=%v): %q", width, full, visible, line)
				}
				if n := columns(styles.ReplaceAllString(line, "")); n > hudContentWidth(width) {
					t.Fatalf("width %d wraps %d cells (full=%v visible=%v): %q", width, n, full, visible, line)
				}
			}
		}
	}
	for _, s := range []hudState{{Width: 80, Color: false}, {Width: 80, Color: true, ASCII: true}, {Width: 0, Color: true}} {
		if canRenderPetMarker(s) {
			t.Fatalf("cannot draw a native marker for %+v", s)
		}
		line := renderDesktopStatus(s, time.Now(), false, true, &marker)
		if !strings.Contains(line, restingCat) || strings.Contains(line, "█") {
			t.Fatalf("missing text-only fallback: %q", line)
		}
	}
}
