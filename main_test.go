package main

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

func TestStatusCommandKeepsRightAlignment(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	var out bytes.Buffer
	in := strings.NewReader(`{"workspace":{"project_dir":"/demo/project"},"vcs":{"type":"git","branch":"main","dirty":false},"agent_state":"idle","terminal_width":100}`)
	if err := run([]string{"status", "--full"}, in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 5 || !strings.Contains(lines[4], "main") {
		t.Fatalf("expected the orbit and the full status row: %q", lines)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "  ") || columns(line) != 100-panelMargin {
			t.Fatalf("alignment lost in host: %q", line)
		}
	}
}

func TestDirectTerminalPetLayout(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	styles := regexp.MustCompile(`\x1b\[[0-9;]+m`)
	delta := int64(840)
	s := hudState{Color: true, State: "idle", Lang: "en", Project: "中文-project", QuotaLabel: "5h", QuotaValue: "32% used", TurnInput: &delta}
	for width := 1; width <= 120; width++ {
		s.Width = width
		line := renderTerminalPet(s, true, false)
		plain := styles.ReplaceAllString(line, "")
		if strings.Contains(plain, "\x1b") {
			t.Fatal("status used a terminal control other than a color")
		}
		for _, row := range strings.Split(plain, "\n") {
			if columns(row) != hudContentWidth(width) {
				t.Fatalf("width %d: %q", width, row)
			}
		}
		if width >= 65 && (!strings.Contains(plain, "中文-project") || !strings.Contains(plain, "▀") ||
			!strings.Contains(plain, "Turn in/out 840 / —") || !strings.Contains(plain, "5h 32% used")) {
			t.Fatal(plain)
		}
	}
}
