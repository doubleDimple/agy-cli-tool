package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLanguagePreference(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hud", "language")
	if got := readLanguage(path, ""); got != "en" {
		t.Fatal("fresh install language", got)
	}
	if _, err := saveLanguage(path, "zh-CN"); err != nil {
		t.Fatal(err)
	}
	if got := readLanguage(path, ""); got != "zh" {
		t.Fatal("saved language", got)
	}
	if got := readLanguage(path, "en_US"); got != "en" {
		t.Fatal("environment override", got)
	}
	if _, err := saveLanguage(path, "xxx"); err == nil || readLanguage(path, "") != "zh" {
		t.Fatal("invalid language changed the preference")
	}
	if err := os.WriteFile(path, []byte("?"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readLanguage(path, ""); got != "en" {
		t.Fatal("invalid preference fallback", got)
	}
}

func TestStatusLanguageOverride(t *testing.T) {
	t.Setenv("AGY_HUD_LANG", "zh")
	const data = `{"cwd":"/srv/app","vcs":{"type":"git","branch":"main","dirty":false},"model":{"display_name":"Gemini"},"agent_state":"idle","quota":{"gemini-weekly":{"remaining_fraction":0.89,"reset_in_seconds":3600}},"terminal_width":115}`
	for _, test := range []struct {
		args  []string
		wants []string
	}{
		{[]string{"status", "--full"}, []string{"就绪", "7天", "已用 11%", "后重置"}},
		{[]string{"status", "--full", "--lang", "en"}, []string{"Ready", "7d", "11% used", "resets in"}},
		{[]string{"title", "--lang", "en"}, []string{"Ready", "app"}},
		{[]string{"title"}, []string{"就绪", "app"}},
	} {
		var out bytes.Buffer
		if err := run(test.args, strings.NewReader(data), &out); err != nil {
			t.Fatal(err)
		}
		for _, want := range test.wants {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("%v: missing %q in %q", test.args, want, out.String())
			}
		}
	}
}
