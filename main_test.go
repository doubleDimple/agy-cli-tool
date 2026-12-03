package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStatusCommandKeepsRightAlignment(t *testing.T) {
	var out bytes.Buffer
	in := strings.NewReader(`{"workspace":{"project_dir":"/demo/project"},"vcs":{"type":"git","branch":"main","dirty":false},"agent_state":"idle","terminal_width":100}`)
	if err := run([]string{"status", "--full"}, in, &out); err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSuffix(out.String(), "\n")
	if !strings.HasPrefix(line, "  ") || columns(line) != 100-panelMargin {
		t.Fatalf("alignment lost in host: %q", line)
	}
}
