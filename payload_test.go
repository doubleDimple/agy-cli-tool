package main

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

var snapshotTime = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

func TestReadState(t *testing.T) {
	s, err := readState(strings.NewReader(`{
		"workspace":{"project_dir":"/srv/app/","current_dir":"/srv/app/sub"},
		"cwd":"/home/user","vcs":{"type":"Git","branch":"fix","dirty":false},
		"agent_state":"tool_use","tool_confirmation_pending":true,"terminal_width":78,
		"context_window":{"total_input_tokens":0,"total_output_tokens":2048,"used_percentage":92},
		"subagents":[{"status":"running"},{"status":"completed"},{"status":"running"}]
	}`), snapshotTime)
	if err != nil {
		t.Fatal(err)
	}
	if s.Project != "app" || s.Workspace != "/srv/app/sub" ||
		s.VCSType != "git" || s.Branch != "fix" || s.Dirty || !s.GitDirtyKnown ||
		!s.Confirm || s.Width != 78 || s.State != "tool_use" || s.RunningAgents != 2 ||
		s.Input == nil || *s.Input != 0 || s.Output == nil || *s.Output != 2048 ||
		s.ContextPercent == nil || *s.ContextPercent != 92 {
		t.Errorf("incorrect snapshot: %+v", s)
	}

	s, err = readState(strings.NewReader(`{"cwd":"/home/user","vcs":{"type":"jj","branch":"main","dirty":true},
		"context_window":{"total_output_tokens":-1,"current_usage":{"input_tokens":400}}}`), snapshotTime)
	if err != nil || s.Project != "user" || s.Input != nil || s.Output != nil || s.Branch != "" || s.Dirty {
		t.Errorf("incomplete data: %+v, %v", s, err)
	}
}

func TestReadStateBoundedSingleObject(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	result := make(chan error, 1)
	go func() {
		_, err := readState(r, snapshotTime)
		result <- err
	}()
	if _, err := io.WriteString(w, "{}"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("waited for EOF after complete status object")
	}
	for _, input := range []string{"null", "[]", "{", `{"unknown":"` + strings.Repeat("x", maxPayloadBytes) + `"}`} {
		if _, err := readState(strings.NewReader(input), snapshotTime); err == nil {
			t.Errorf("invalid payload (%d bytes) was accepted", len(input))
		}
	}
}

func TestCurrentModelQuota(t *testing.T) {
	const groups = `"gemini-5h":{"remaining_fraction":0.68,"reset_time":"2026-12-03T10:03:00Z","reset_in_seconds":7},
		"gemini-weekly":{"remaining_fraction":0.9},"3p-weekly":{"remaining_fraction":0.1}`
	const special = groups + `,"gemini-argon-wtu-weekly":{"remaining_fraction":0.8}`
	for _, test := range []struct {
		name, model, buckets, label, value, reset string
	}{
		{"gemini", "Gemini 4 Neon", groups, "5h", "已用 32%", "1h03m 后重置"},
		{"shared Claude GPT", "gpt-oss-120b", groups, "7天", "已用 90%", ""},
		{"Claude display name", "Claude Sonnet 4.6", groups, "7天", "已用 90%", ""},
		{"Anthropic provider", "Anthropic", groups, "7天", "已用 90%", ""},
		{"orchestrator", "Orchestrator", special, "5h", "已用 32%", "1h03m 后重置"},
		{"orchestrator with Argon planner", "Gemini Pro Orchestrator Argon", special, "5h", "已用 32%", "1h03m 后重置"},
		{"unknown model", "custom", groups, "", "", ""},
		{"unknown model alias", "custom-argon", groups, "", "", ""},
		{"unknown bucket", "Gemini 4 Neon", `"unknown-weekly":{"remaining_fraction":0}`, "", "", ""},
		{"dedicated", "Gemini 4 Argon", special, "7天", "已用 20%", ""},
		{"shared Argon", "Gemini 4 Argon", groups, "Gemini 共享 5h", "已用 32%", "1h03m 后重置"},
		{"disabled dedicated", "Gemini 4 Argon", groups + `,"gemini-argon-wtu-weekly":{"disabled":true,"remaining_fraction":0.1}`, "Gemini 共享 5h", "已用 32%", "1h03m 后重置"},
		{"Carbon specific windows", "Gemini 4 Carbon", groups + `,"gemini-carbon-5h":{"remaining_fraction":0.84},"gemini-carbon-wtu-weekly":{"remaining_fraction":0.96}`, "5h", "已用 16%", ""},
		{"unrelated dedicated", "Gemini 4 Neon", special, "5h", "已用 32%", "1h03m 后重置"},
		{"malformed bucket ignored", "Claude", `"3p-5h":{"remaining_fraction":"bad"},"3p-weekly":{"remaining_fraction":1}`, "7天", "已用 0%", ""},
		{"global amount", "", `"5h":{"remaining_amount":12,"reset_in_seconds":1431}`, "5h", "剩 12", "24m 后重置"},
		{"no balance", "", `"weekly":{"remaining_amount":0}`, "7天", "剩 0", ""},
		{"no fraction", "", `"5h":{"remaining_fraction":0}`, "5h", "已用 100%", ""},
		{"unused epoch", "", `"5h":{"remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z","reset_in_seconds":0}`, "5h", "已用 0%", ""},
		{"unused zero seconds", "", `"weekly":{"remaining_fraction":1,"reset_in_seconds":0}`, "7天", "已用 0%", ""},
		{"null missing disabled", "", `"5h":{"remaining_fraction":null},"weekly":{"disabled":true,"remaining_amount":10}`, "", "", ""},
		{"stale absolute", "", `"5h":{"remaining_amount":0,"reset_time":"2026-12-03T08:59:00Z","reset_in_seconds":3600}`, "", "", ""},
		{"stale relative", "", `"5h":{"remaining_amount":0,"reset_in_seconds":0}`, "", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			in := fmt.Sprintf(`{"model":{"display_name":%q},"quota":{%s}}`, test.model, test.buckets)
			s, err := readStateLanguage(strings.NewReader(in), snapshotTime, "zh")
			if err != nil || s.QuotaLabel != test.label || s.QuotaValue != test.value || s.QuotaReset != test.reset {
				t.Errorf("got (%q,%q,%q,%v), want (%q,%q,%q)", s.QuotaLabel, s.QuotaValue, s.QuotaReset, err, test.label, test.value, test.reset)
			}
		})
	}
}

func TestSelectTwoDistinctQuotaWindows(t *testing.T) {
	const groups = `"gemini-5h":{"remaining_fraction":0.68,"reset_in_seconds":1500},
		"gemini-weekly":{"remaining_fraction":0.14},"shared-7d":{"remaining_fraction":0.25}`
	for _, test := range []struct{ model, buckets, first, second, secondValue, secondReset string }{
		{"Gemini 4 Neon", groups, "7天", "5h", "已用 32%", "25m 后重置"},
		{"Gemini 4 Argon", groups + `,"gemini-argon-wtu-weekly":{"remaining_fraction":0.05}`, "7天", "", "", ""},
	} {
		s, err := readStateLanguage(strings.NewReader(fmt.Sprintf(`{"model":{"id":%q},"quota":{%s}}`, test.model, test.buckets)), snapshotTime, "zh")
		if err != nil || s.QuotaLabel != test.first || s.OtherQuotaLabel != test.second ||
			s.OtherQuotaValue != test.secondValue || s.OtherQuotaReset != test.secondReset {
			t.Errorf("incorrect %s windows: %+v, %v", test.model, s, err)
		}
	}
}

func TestQuotaLanguageDefault(t *testing.T) {
	const input = `{
		"model":{"id":"gemini-4-argon"},
		"quota":{
			"gemini-weekly":{"remaining_fraction":0.89,"reset_in_seconds":86400},
			"gemini-5h":{"remaining_amount":12,"reset_in_seconds":1440}
		}
	}`
	s, err := readState(strings.NewReader(input), snapshotTime)
	if err != nil || s.QuotaLabel != "Gemini shared 7d" || s.QuotaValue != "11% used" || s.QuotaReset != "resets in 1d0h" ||
		s.OtherQuotaLabel != "Gemini shared 5h" || s.OtherQuotaValue != "12 left" || s.OtherQuotaReset != "resets in 24m" {
		t.Fatalf("unexpected English quotas: %+v, %v", s, err)
	}
	s, err = readStateLanguage(strings.NewReader(input), snapshotTime, "zh")
	if err != nil || s.QuotaLabel != "Gemini 共享 7天" || s.QuotaValue != "已用 11%" || s.QuotaReset != "1d0h 后重置" ||
		s.OtherQuotaLabel != "Gemini 共享 5h" || s.OtherQuotaValue != "剩 12" || s.OtherQuotaReset != "24m 后重置" {
		t.Fatalf("unexpected Chinese quotas: %+v, %v", s, err)
	}
}
