package main

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOrbitPixelMaps(t *testing.T) {
	for _, pose := range append([]orbitPixels{restingOrbit}, circlingOrbit[:]...) {
		for _, row := range pose {
			if len(row) != orbitSpriteWidth {
				t.Fatalf("pixel row %q has %d columns", row, len(row))
			}
			for x := range row {
				if _, exists := orbitColors[row[x]]; !exists && row[x] != '.' {
					t.Errorf("unmapped pixel %q in %q", row[x], row)
				}
			}
		}
	}
}

func TestTerminalOrbitFrames(t *testing.T) {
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
		{"terminal", terminalOrbit, sgr, "\x1b[0m", false},
		{"tmux", tmuxOrbit, tmuxStyle, "#[fg=default,bg=default]", false},
		{"ascii", terminalOrbit, nil, "", true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			s := hudState{State: "idle", Color: true, ASCII: tc.ascii}
			resting := strings.Join(tc.draw(s), "\n")
			seen := make(map[string]bool)
			for frame := int64(0); frame < int64(len(circlingOrbit)); frame++ {
				s.Frame = frame
				s.State = "thinking"
				rows := tc.draw(s)
				if len(rows) != 4 {
					t.Fatalf("got %d rows", len(rows))
				}
				drawn := strings.Join(rows, "\n")
				if drawn == resting || seen[drawn] {
					t.Fatalf("unexpected repeated frame %d", frame)
				}
				seen[drawn] = true
				for _, row := range rows {
					if tc.style != nil {
						if !strings.HasSuffix(row, tc.reset) {
							t.Errorf("unclosed style in %q", row)
						}
						row = tc.style.ReplaceAllString(row, "")
					} else if strings.ContainsAny(row, "\x1b\n") || len(row) != utf8.RuneCountInString(row) {
						t.Errorf("expected plain ASCII, got %q", row)
					}
					if utf8.RuneCountInString(row) != orbitSpriteWidth {
						t.Errorf("unexpected width of %q", row)
					}
				}
				s.State = "idle"
				if got := strings.Join(tc.draw(s), "\n"); got != resting {
					t.Errorf("idle orbit changed at frame %d", frame)
				}
			}
		})
	}
}

func TestTerminalOrbitColorSupport(t *testing.T) {
	t.Setenv("WT_SESSION", "")
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM", "xterm-256color")
	s := hudState{State: "idle", Color: true}
	indexed := strings.Join(terminalOrbit(s), "\n")
	if !strings.Contains(indexed, "38;5;215") || !strings.Contains(indexed, ";49m") {
		t.Fatal("missing 256-color planet or transparent background")
	}
	t.Setenv("COLORTERM", "truecolor")
	rgb := strings.Join(terminalOrbit(s), "\n")
	if !strings.Contains(rgb, "38;2;232;160;94") || !strings.Contains(rgb, ";49m") {
		t.Fatal("missing truecolor planet or transparent background")
	}
	t.Setenv("NO_COLOR", "1")
	s.Color = useColor()
	plain := strings.Join(terminalOrbit(s), "\n")
	if plain == rgb || strings.Contains(plain, "\x1b") || !strings.Contains(plain, "( >_ )") {
		t.Fatalf("expected the colorless orbit, got %q", plain)
	}
}

func TestLimitedTerminalOrbit(t *testing.T) {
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
			for _, draw := range []func(hudState) []string{terminalOrbit, tmuxOrbit} {
				var previous string
				for _, state := range []string{"idle", "working"} {
					sprite := strings.Join(draw(hudState{State: state, Color: true}), "\n")
					if sprite == previous || strings.Contains(sprite, "#[") || strings.Contains(sprite, "\x1b") ||
						len(sprite) != utf8.RuneCountInString(sprite) || !strings.Contains(sprite, "( >_ )") {
						t.Fatalf("expected a distinct ASCII %s orbit, got %q", state, sprite)
					}
					previous = sprite
				}
			}
		})
	}
}

func TestTerminalOrbitHostCapabilities(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("COLORTERM", "")
	t.Setenv("WT_SESSION", "")
	t.Setenv("TERM_PROGRAM", "Apple_Terminal")
	if got := terminalSpriteMode(); got != spriteANSI256 {
		t.Fatalf("expected Apple's indexed palette, got %d", got)
	}
	t.Setenv("TERM_PROGRAM", "")
	t.Setenv("TERM", "")
	t.Setenv("WT_SESSION", "terminal-session")
	if got := terminalSpriteMode(); got != spriteTrueColor {
		t.Fatalf("expected Windows Terminal truecolor, got %d", got)
	}
}
