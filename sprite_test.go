package main

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCatPixelMaps(t *testing.T) {
	for _, pose := range append([]catPixels{sleepingTabby}, gallopingTabby[:]...) {
		for _, row := range pose {
			if len(row) != terminalCatWidth {
				t.Fatalf("pixel row %q has %d columns", row, len(row))
			}
			for x := range row {
				if _, exists := tabbyColors[row[x]]; !exists && row[x] != '.' {
					t.Errorf("unmapped pixel %q in %q", row[x], row)
				}
			}
		}
	}
}

func TestTerminalCatPoses(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("COLORTERM", "truecolor")
	sgr := regexp.MustCompile("\x1b\\[[0-9;]+m")
	tmuxStyle := regexp.MustCompile(`#\[[^\]]+\]`)
	for _, tc := range []struct {
		label string
		draw  func(hudState) []string
		style *regexp.Regexp
		reset string
		ascii bool
	}{
		{"terminal", terminalCat, sgr, "\x1b[0m", false},
		{"tmux", tmuxCat, tmuxStyle, "#[fg=default,bg=default]", false},
		{"ascii", terminalCat, nil, "", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			s := hudState{State: "idle", Color: true, ASCII: tc.ascii}
			sleeping := strings.Join(tc.draw(s), "\n")
			seen := make(map[string]bool)
			for frame := int64(0); frame < int64(len(gallopingTabby)); frame++ {
				s.Frame = frame
				s.State = "thinking"
				rows := tc.draw(s)
				if len(rows) != 4 {
					t.Fatalf("got %d rows", len(rows))
				}
				stride := strings.Join(rows, "\n")
				if stride == sleeping || seen[stride] {
					t.Fatalf("unexpected repeated pose in frame %d", frame)
				}
				seen[stride] = true
				for _, row := range rows {
					if tc.style != nil {
						if !strings.HasSuffix(row, tc.reset) {
							t.Errorf("unclosed style in %q", row)
						}
						row = tc.style.ReplaceAllString(row, "")
					} else if strings.ContainsAny(row, "\x1b\n") || len(row) != utf8.RuneCountInString(row) {
						t.Errorf("expected plain ASCII, got %q", row)
					}
					if utf8.RuneCountInString(row) != terminalCatWidth {
						t.Errorf("unexpected width of %q", row)
					}
				}
				s.State = "idle"
				if got := strings.Join(tc.draw(s), "\n"); got != sleeping {
					t.Errorf("idle cat changed at frame %d", frame)
				}
			}
		})
	}
}

func TestTerminalCatColorSupport(t *testing.T) {
	t.Setenv("WT_SESSION", "")
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM", "xterm-256color")
	s := hudState{State: "idle", Color: true}
	indexed := strings.Join(terminalCat(s), "\n")
	if !strings.Contains(indexed, "38;5;215") || !strings.Contains(indexed, ";49m") {
		t.Fatal("missing 256-color fur or transparent background")
	}
	t.Setenv("COLORTERM", "truecolor")
	rgb := strings.Join(terminalCat(s), "\n")
	if !strings.Contains(rgb, "38;2;232;160;94") || !strings.Contains(rgb, ";49m") {
		t.Fatal("missing truecolor fur or transparent background")
	}
	t.Setenv("NO_COLOR", "1")
	s.Color = useColor()
	plain := strings.Join(terminalCat(s), "\n")
	if plain == rgb || strings.Contains(plain, "\x1b") || !strings.Contains(plain, "/\\_/\\") {
		t.Fatalf("expected the colorless cat, got %q", plain)
	}
}

func TestLimitedTerminalCat(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("WT_SESSION", "")
	t.Setenv("COLORTERM", "")
	for _, term := range []string{"linux", "vt100", "xterm-color", "ansi", "xterm-16color", "dumb", "unidentified-terminal"} {
		t.Run(term, func(t *testing.T) {
			t.Setenv("TERM", term)
			if term == "linux" || term == "vt100" {
				// Inherited hints from an outer terminal cannot expand a VT's palette.
				t.Setenv("COLORTERM", "truecolor")
				t.Setenv("WT_SESSION", "outer-session")
			}
			for _, draw := range []func(hudState) []string{terminalCat, tmuxCat} {
				var previous string
				for _, state := range []string{"idle", "working"} {
					cat := strings.Join(draw(hudState{State: state, Color: true}), "\n")
					if cat == previous || strings.Contains(cat, "#[") || strings.Contains(cat, "\x1b") ||
						len(cat) != utf8.RuneCountInString(cat) || !strings.Contains(cat, "/\\_/\\") {
						t.Fatalf("expected a distinct ASCII %s cat, got %q", state, cat)
					}
					previous = cat
				}
			}
		})
	}
}

func TestTerminalCatHostCapabilities(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("COLORTERM", "")
	t.Setenv("WT_SESSION", "")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	if got := terminalCatMode(); got != catANSI256 {
		t.Fatalf("expected Apple's indexed palette, got %d", got)
	}
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "")
	t.Setenv("WT_SESSION", "terminal-session")
	if got := terminalCatMode(); got != catTrueColor {
		t.Fatalf("expected Windows Terminal truecolor, got %d", got)
	}
}
