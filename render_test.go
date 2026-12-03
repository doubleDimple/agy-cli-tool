package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStatusAtDifferentWidths(t *testing.T) {
	in, out, ctx := int64(12000), int64(1500), 84.0
	s := hudState{
		Lang: "zh", Project: "服务/api", Branch: "main", Host: "devbox", State: "working",
		Dirty: true, QuotaLabel: "5h", QuotaValue: "已用 92%", QuotaReset: "24m 后重置",
		Input: &in, Output: &out, ContextPercent: &ctx, RunningAgents: 2, Width: 140,
	}
	line := renderStatus(s)
	for _, want := range []string{"服务/api", "main*", "[◐] 处理中", "5h 已用 92%", "24m 后重置", "↑12k ↓1.5k", "上下文 84%", "子代理 2"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in %q", want, line)
		}
	}
	if strings.Contains(line, "devbox") {
		t.Fatalf("SSH host should only appear in the title: %q", line)
	}
	if !strings.HasPrefix(line, " ") {
		t.Errorf("wide line should have leading alignment space: %q", line)
	}
	for s.Width = 1; s.Width <= 140; s.Width++ {
		got := renderStatus(s)
		if !utf8.ValidString(got) || columns(got) > s.Width || strings.ContainsAny(got, "\n\r") {
			t.Fatalf("invalid %d-column line %q", s.Width, got)
		}
		if s.Width > panelMargin && columns(got) != s.Width-panelMargin {
			t.Fatalf("width %d: rendered %d columns, %q", s.Width, columns(got), got)
		}
		if s.Width >= 10 && !strings.Contains(got, s.Project) {
			t.Fatalf("project missing at %d: %q", s.Width, got)
		}
	}
}

func TestFortyColumnsShowEssentials(t *testing.T) {
	in, out := int64(12400), int64(2100)
	s := hudState{
		Lang: "zh", Width: 40, State: "thinking", Project: "agy-cli-tool", Branch: "feat/hud",
		QuotaLabel: "5h", QuotaValue: "已用 92%", Input: &in, Output: &out,
	}
	line := renderStatus(s)
	for _, want := range []string{"agy-cli-tool", "[◐]思考", "5h用92%", "14.5ktok"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q at 40 columns: %q", want, line)
		}
	}
	s.Lang, s.QuotaValue = "en", "92% used"
	line = renderStatus(s)
	for _, want := range []string{"cli-tool", "[◐]Think", "5h:92%used", "14.5ktok"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in English narrow layout: %q", want, line)
		}
	}
	if columns(line) != 38 {
		t.Fatalf("unexpected width of %q", line)
	}
}

func TestSecondQuotaWindowWhenItFits(t *testing.T) {
	in, out := int64(12400), int64(2100)
	s := hudState{
		Lang: "zh", Width: 120, Project: "agy-cli-tool", Branch: "feature/quota", State: "working",
		QuotaLabel: "5h", QuotaValue: "已用 92%", QuotaReset: "24m 后重置",
		OtherQuotaLabel: "7天", OtherQuotaValue: "已用 36%", OtherQuotaReset: "3d 后重置",
		Input: &in, Output: &out,
	}
	line := renderStatus(s)
	for _, want := range []string{"agy-cli-tool", "feature/quota", "5h 已用 92%", "24m 后重置", "7天 已用 36%", "3d 后重置", "↑12.4k ↓2.1k"} {
		if !strings.Contains(line, want) {
			t.Errorf("missing %q in 120-column layout: %q", want, line)
		}
	}
	s.Width = 40
	line = renderStatus(s)
	if !strings.Contains(line, "5h用92%") || strings.Contains(line, "7天") || strings.Contains(line, "3d") {
		t.Fatalf("unexpected narrow-screen quota: %q", line)
	}
	s.Width, s.OtherQuotaValue = 140, ""
	line = renderStatus(s)
	if strings.Contains(line, "7天") || strings.Contains(line, "3d") {
		t.Fatalf("second window needs a value: %q", line)
	}
}

func TestOnlyStatusIsColored(t *testing.T) {
	for _, tc := range []struct {
		state     string
		confirm   bool
		sgr, text string
	}{
		{"working", false, "\x1b[36m", "[◐] Working"},
		{"thinking", false, "\x1b[36m", "[◐] Thinking"},
		{"working", true, "\x1b[33m", "[!] Needs approval"},
		{"error", false, "\x1b[31m", "[!] Error"},
	} {
		s := hudState{Width: 100, State: tc.state, Confirm: tc.confirm, Project: "服务/api"}
		plain := renderStatus(s)
		s.Color = true
		want := strings.Replace(plain, tc.text, tc.sgr+tc.text+"\x1b[0m", 1)
		if want == plain || renderStatus(s) != want {
			t.Fatalf("color changed layout or other segments: %q / %q", renderStatus(s), want)
		}
		if strings.Contains(renderTitle(s), "\x1b") {
			t.Fatal("terminal title must remain plain text")
		}
	}
}

func TestStatusAnimationAndConfirmation(t *testing.T) {
	s := hudState{Width: 90, Project: "api", State: "thinking"}
	for _, ascii := range []bool{false, true} {
		s.ASCII = ascii
		var frames [4]string
		for i := range frames {
			s.Frame = int64(i)
			frames[i] = renderStatus(s)
			logos := [4]string{"[◐]", "[◓]", "[◑]", "[◒]"}
			if ascii {
				logos = [4]string{"[|]", "[/]", "[-]", "[\\]"}
			}
			if !strings.Contains(frames[i], logos[i]+" Thinking") || columns(logos[i]) != 3 {
				t.Fatal(frames[i])
			}
			for _, old := range frames[:i] {
				if old == frames[i] || columns(old) != columns(frames[i]) {
					t.Fatalf("frames must look different and have the same width: %q, %q", old, frames[i])
				}
			}
		}
		s.Frame = 4
		if got := renderStatus(s); got != frames[0] {
			t.Fatalf("frame cycle mismatch: %q != %q", got, frames[0])
		}
	}
	s.Confirm, s.Width, s.Lang = true, 20, "zh"
	s.Project = "some-team/api"
	s.Frame = 0
	waiting := renderStatus(s)
	s.Frame = 1
	if !strings.Contains(waiting, "[!] 待确认") || waiting != renderStatus(s) || !strings.Contains(waiting, "api") {
		t.Fatal(waiting)
	}
	s.Confirm, s.ASCII, s.State, s.Width = false, false, "idle", 80
	if !strings.Contains(renderStatus(s), "·○· 就绪") {
		t.Fatal(renderStatus(s))
	}
}

func TestLocalizedStatesAndMetrics(t *testing.T) {
	for _, tc := range []struct {
		state, en, zh string
	}{
		{"idle", "Ready", "就绪"}, {"working", "Working", "处理中"},
		{"thinking", "Thinking", "思考中"}, {"tool_use", "Running tool", "执行工具"},
		{"reviewing", "Reviewing", "审阅中"}, {"authenticating", "Signing in", "认证中"},
		{"initializing", "Starting", "启动中"}, {"error", "Error", "错误"},
		{"unrecognized", "Unknown", "状态未知"},
	} {
		s := hudState{State: tc.state, Project: "服务/api", Host: "build", Width: 120}
		for _, lang := range []string{"", "en", "zh"} {
			s.Lang = lang
			want := tc.en
			if lang == "zh" {
				want = tc.zh
			}
			status, title := renderStatus(s), renderTitle(s)
			if !strings.Contains(status, want) || !strings.Contains(title, want+" · 服务/api · build") {
				t.Fatalf("locale %q, state %q: %q / %q", lang, tc.state, status, title)
			}
			s.Frame++
			if tc.state != "working" && tc.state != "thinking" && renderStatus(s) != status {
				t.Fatalf("inactive state %q animated", tc.state)
			}
		}
	}
	ctx := 84.0
	s := hudState{Width: 120, State: "idle", Project: "服务/api", ContextPercent: &ctx, RunningAgents: 2}
	if line := renderStatus(s); !strings.Contains(line, "Context 84%") || !strings.Contains(line, "Agents 2") {
		t.Fatal(line)
	}
	s.Confirm = true
	if got := renderTitle(s); got != "[!] Needs approval · 服务/api" {
		t.Fatal(got)
	}
	s.Lang = "zh"
	if got := renderTitle(s); got != "[!] 待确认 · 服务/api" {
		t.Fatal(got)
	}
}

func TestRenderTitleAndCleanLabels(t *testing.T) {
	s := hudState{
		Project: "\x1b[31m项目\x1b[0m\napi\u202e", Host: "\x1b]0;fake title\a研发",
		State: "working", Width: 100,
	}
	title := renderTitle(s)
	if title != "● Working · 项目 api · 研发" {
		t.Fatalf("unexpected title %q", title)
	}
	s.Frame++
	if got := renderTitle(s); got != title {
		t.Fatalf("title changed between animation frames: %q", got)
	}
	if got := renderStatus(s); strings.ContainsAny(got, "\x1b\a\r\n\u202e") || strings.Contains(got, "fake title") {
		t.Fatalf("unsafe label %q", got)
	}
	if got := cleanLabel("\x1b]8;;https://invalid.test\x1b\\visible\x1b]8;;\x1b\\"); got != "visible" {
		t.Fatalf("OSC hyperlink left %q", got)
	}
}

func TestColumnCountingAndTruncation(t *testing.T) {
	for text, want := range map[string]int{"e\u0301": 1, "功能": 4, "👩🏽‍💻": 2, "🇨🇳": 2, "✈️": 2, "[◐]": 3} {
		if got := columns(text); got != want {
			t.Fatalf("%q: got %d columns, want %d", text, got, want)
		}
	}
	if got := shortenLabel("team-1/👩🏽‍💻", 3); got != "…👩🏽‍💻" {
		t.Fatal(got)
	}
}

func TestTokenDisplayAndOptionalSegments(t *testing.T) {
	zero, part, max := int64(0), int64(1234), int64(1<<63-1)
	if tokenDisplay("", nil, nil) != "tok —" || tokenDisplay("", &zero, &zero) != "0 tok" ||
		tokenDisplay("zh", &part, nil) != "入 1.2k tok" || tokenDisplay("", nil, &part) != "out 1.2k tok" ||
		tokenDisplay("", &max, &max) != "18.4E tok" {
		t.Fatal("incorrect handling of partial, zero or large token counts")
	}
	ctx := 79.9
	line := renderStatus(hudState{Width: 100, Project: "api", State: "idle", ContextPercent: &ctx})
	if !strings.Contains(line, "Quota —") || strings.Contains(line, "Context") || strings.Contains(line, "Agents") {
		t.Fatal(line)
	}
}
