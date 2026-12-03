package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func setTestHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

func TestLiveSettingsArePrivateAndSessionScoped(t *testing.T) {
	dir := t.TempDir()
	setTestHome(t, dir)
	base := filepath.Join(dir, "original settings.json")
	original := `{"model":"preferred","statusLine":{"command":"existing"},"title":false}`
	if err := os.WriteFile(base, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	exe := "/home/a user's home/bin/agy-hud"
	args, err := liveArgs([]string{"--settings", base, "--continue"}, exe, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 3 || args[0] != "--settings" || args[2] != "--continue" {
		t.Fatalf("unexpected command arguments: %q", args)
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		t.Fatal(err)
	}
	var applied struct {
		Model             string
		StatusLine, Title struct {
			Command string
			Enabled bool
		}
	}
	if err := json.Unmarshal(data, &applied); err != nil {
		t.Fatal(err)
	}
	if applied.Model != "preferred" || !applied.StatusLine.Enabled || !applied.Title.Enabled ||
		applied.StatusLine.Command != shellPath(exe)+" live-capture" || applied.Title.Command != shellPath(exe)+" title" {
		t.Fatalf("incorrect temporary overlay: %s", data)
	}
	info, err := os.Stat(args[1])
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0600) {
		t.Fatalf("private config permissions: %v %v", info, err)
	}
	unchanged, err := os.ReadFile(base)
	if err != nil || string(unchanged) != original {
		t.Fatal("modified the caller's existing settings")
	}
}

func TestHUDArgsRespectEndOfFlags(t *testing.T) {
	setTestHome(t, t.TempDir())
	tail := []string{"--continue", "--", "--settings", "/nonexistent/private/file", "--settings=literal", "", "a b"}
	input := append([]string{"--settings={\"model\":\"local\"}"}, tail...)
	for _, mode := range []string{"live-capture", "status"} {
		options, err := hudArgs(input, "/opt/agy-hud", mode)
		if err != nil {
			t.Fatal(err)
		}
		if len(options) < 2 || options[0] != "--settings" || !reflect.DeepEqual(options[2:], tail) {
			t.Fatalf("altered flags or positional arguments: %q", options)
		}
		var settings struct {
			Model             string
			StatusLine, Title struct{ Command string }
		}
		if err := json.Unmarshal([]byte(options[1]), &settings); err != nil {
			t.Fatal(err)
		}
		if settings.Model != "local" || settings.StatusLine.Command != "'/opt/agy-hud' "+mode || settings.Title.Command != "'/opt/agy-hud' title" {
			t.Fatalf("incorrect %s overrides: %s", mode, options[1])
		}
	}
}

func TestHUDArgsStackWithNativeStatusAndPreserveLayout(t *testing.T) {
	home := t.TempDir()
	setTestHome(t, home)
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	base := `{"statusLine":{"padding":2,"stack_with_default":false},"title":{"enabled":false,"custom":"keep"},"private_setting":"private value"}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(base), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode    string
		args    []string
		padding string
	}{
		{"status", nil, "2"},
		{"live-capture", []string{"--settings", `{"statusLine":{"padding":0,"stack_with_default":false}}`}, "0"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			opts, err := hudArgs(tc.args, "/bin/hud", tc.mode)
			if err != nil {
				t.Fatal(err)
			}
			var overrides settingsObject
			if err := json.Unmarshal([]byte(opts[1]), &overrides); err != nil {
				t.Fatal(err)
			}
			status, title := hudFields(overrides["statusLine"]), hudFields(overrides["title"])
			if string(status["stack_with_default"]) != "true" || string(status["padding"]) != tc.padding ||
				string(title["custom"]) != `"keep"` || title["stack_with_default"] != nil || overrides["private_setting"] != nil {
				t.Fatalf("incorrect settings overlay %s", opts[1])
			}
		})
	}
}

func TestLiveCaptureDiscardsUnrelatedPayload(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(liveDirEnv, dir)
	setTestHome(t, dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	sample := `{"agent_state":"working","terminal_width":80,"tool_confirmation_pending":true,"workspace":{"project_dir":"demo"},"transcript_path":"SECRET-PATH","email":"private@example.test"}`
	var output strings.Builder
	if err := captureLive(strings.NewReader(sample), &output, "en"); err != nil {
		t.Fatal(err)
	}
	path, _ := liveStateFile()
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), "SECRET") || strings.Contains(string(data), "@") {
		t.Fatalf("unexpected stored activity: %q (%v)", data, err)
	}
	if !strings.Contains(output.String(), "demo") {
		t.Fatalf("missing native HUD: %q", output.String())
	}
}

func TestLiveFooterAdvancesWithoutNewHostSnapshots(t *testing.T) {
	start := time.Unix(20, 0)
	activity := liveActivity{State: "working"}
	first := activity.footer(start)
	next := activity.footer(start.Add(250 * time.Millisecond))
	if first == next {
		t.Fatal("working pet did not move")
	}
	activity.Confirm = true
	if !strings.Contains(activity.footer(start), "[!]") {
		t.Fatal("missing approval indicator")
	}
	activity = liveActivity{State: "idle", DoneUntil: 26, Summary: "1.2k tok Q 82%"}
	if !strings.Contains(activity.footer(start), activity.Summary) {
		t.Fatal("missing completion summary")
	}
	if got := activity.footer(time.Unix(26, 0)); got != restingGlyph {
		t.Errorf("summary persisted after timeout: %q", got)
	}
}

func TestLiveBackendChoice(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for _, fallback := range []string{"", "auto", "screen"} {
		if got, err := selectedLiveTmux(fallback); got != "" || err != nil {
			t.Fatalf("backend %q resolved to %q, %v", fallback, got, err)
		}
	}
	if _, err := selectedLiveTmux("tmux"); err == nil {
		t.Fatal("explicitly requested unavailable tmux was accepted")
	}
	if _, err := selectedLiveTmux("invalid"); err == nil {
		t.Fatal("invalid backend accepted")
	}
	if runtime.GOOS == "windows" {
		return // The installed tmux fixture below runs a POSIX shell script.
	}
	exe := filepath.Join(bin, "tmux")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf 'tmux 3.4\\n'\n"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, preferred := range []string{"", "auto", "tmux"} {
		if got, err := selectedLiveTmux(preferred); got != exe || err != nil {
			t.Fatalf("backend %q resolved to %q, %v", preferred, got, err)
		}
	}
	if got, err := selectedLiveTmux("screen"); got != "" || err != nil {
		t.Fatal("explicit Screen must take precedence over installed tmux")
	}
}

func TestTerminalSessionWithoutMultiplexer(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, platform := range []string{"darwin", "linux", "windows"} {
		tmux, screen, err := terminalBackends(platform, "pet", "auto")
		if err != nil || tmux != "" || screen != "" {
			t.Fatalf("%s native pet: %q %q %v", platform, tmux, screen, err)
		}
		if _, _, err := terminalBackends(platform, "live", "auto"); err == nil {
			t.Fatalf("%s live accepted an unavailable backend", platform)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	// A direct launch must preserve positional arguments, including a
	// literal settings flag after "--", without creating a live session.
	t.Setenv("AGY_HUD_LIVE_BACKEND", "auto")
	t.Setenv("AGY_HUD_ARGS_FILE", filepath.Join(dir, "args"))
	t.Setenv(liveDirEnv, "")
	fake := "#!/bin/sh\n[ -z \"$AGY_HUD_LIVE_DIR\" ] || exit 2\nprintf '<%s>\\n' \"$@\" > \"$AGY_HUD_ARGS_FILE\"\n"
	if err := os.WriteFile(filepath.Join(dir, "agy"), []byte(fake), 0700); err != nil {
		t.Fatal(err)
	}
	if err := runTerminalSession("pet", []string{"--resume", "", "--", "--settings", "two words"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil || string(data) != "<--resume>\n<>\n<-->\n<--settings>\n<two words>\n" {
		t.Fatalf("incorrect agy arguments: %q, %v", data, err)
	}
}
