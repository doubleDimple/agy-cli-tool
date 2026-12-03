package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxPayloadBytes = 1 << 20

type statusPayload struct {
	CWD       string `json:"cwd"`
	Workspace struct {
		Project string `json:"project_dir"`
		Current string `json:"current_dir"`
	} `json:"workspace"`
	Model struct {
		ID      string `json:"id"`
		Display string `json:"display_name"`
	} `json:"model"`
	VCS struct {
		Type   string `json:"type"`
		Branch string `json:"branch"`
		Dirty  *bool  `json:"dirty"`
	} `json:"vcs"`
	Window struct {
		Input   *int64   `json:"total_input_tokens"`
		Output  *int64   `json:"total_output_tokens"`
		Percent *float64 `json:"used_percentage"`
	} `json:"context_window"`
	State     string `json:"agent_state"`
	Confirm   bool   `json:"tool_confirmation_pending"`
	Width     int    `json:"terminal_width"`
	Subagents []struct {
		Status string `json:"status"`
	} `json:"subagents"`
	Quota map[string]json.RawMessage `json:"quota"`
}

func readState(r io.Reader, now time.Time) (hudState, error) {
	var p *statusPayload
	// The CLI can keep stdin open after the closing brace. Decode one value.
	if err := json.NewDecoder(io.LimitReader(r, maxPayloadBytes)).Decode(&p); err != nil {
		return hudState{}, err
	}
	if p == nil {
		return hudState{}, errors.New("expected status line object")
	}
	s := hudState{Width: p.Width, State: p.State, Confirm: p.Confirm,
		VCSType: strings.ToLower(strings.TrimSpace(p.VCS.Type)),
		Input:   p.Window.Input, Output: p.Window.Output, ContextPercent: p.Window.Percent}
	for _, dir := range []string{p.Workspace.Project, p.Workspace.Current, p.CWD} {
		if dir != "" {
			s.Project = path.Base(strings.ReplaceAll(dir, `\`, "/"))
			break
		}
	}
	for _, dir := range []string{p.Workspace.Current, p.CWD, p.Workspace.Project} {
		if dir != "" {
			s.Workspace = dir
			break
		}
	}
	if s.VCSType == "" || s.VCSType == "git" {
		s.Branch = p.VCS.Branch
		if p.VCS.Dirty != nil {
			s.GitDirtyKnown, s.Dirty = true, *p.VCS.Dirty
		}
	}
	if s.Input != nil && *s.Input < 0 {
		s.Input = nil
	}
	if s.Output != nil && *s.Output < 0 {
		s.Output = nil
	}
	if s.ContextPercent != nil && (*s.ContextPercent < 0 || *s.ContextPercent > 100) {
		s.ContextPercent = nil
	}
	for _, agent := range p.Subagents {
		if agent.Status == "running" {
			s.RunningAgents++
		}
	}
	family := modelQuotaFamily(p.Model.ID)
	if family == "" {
		family = modelQuotaFamily(p.Model.Display)
	}
	primary, other := selectQuota(p.Quota, family, now)
	s.QuotaLabel, s.QuotaValue, s.QuotaReset = primary.label, primary.value, primary.reset
	s.OtherQuotaLabel, s.OtherQuotaValue, s.OtherQuotaReset = other.label, other.value, other.reset
	return s, nil
}

type quotaBucket struct {
	Disabled  bool     `json:"disabled"`
	Fraction  *float64 `json:"remaining_fraction"`
	Amount    *float64 `json:"remaining_amount"`
	ResetTime string   `json:"reset_time"`
	Seconds   *int64   `json:"reset_in_seconds"`
}

// Split by the advertised window, never by the time left until reset.
func quotaWindow(id string) (family, label string) {
	id = strings.ToLower(strings.ReplaceAll(id, "_", "-"))
	for _, window := range []struct{ key, label string }{
		{"weekly", "7天"}, {"7d", "7天"}, {"5h", "5h"}, {"daily", "24h"}, {"monthly", "月"},
	} {
		if id == window.key {
			return "", window.label
		}
		if strings.HasSuffix(id, "-"+window.key) {
			return strings.TrimSuffix(id, "-"+window.key), window.label
		}
	}
	return id, ""
}

func modelQuotaFamily(model string) string {
	words := strings.FieldsFunc(strings.ToLower(model), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	if len(words) == 0 {
		return ""
	}
	switch words[0] {
	case "orchestrator":
		// The executor uses the shared Gemini pool, even with an Argon planner.
		return "gemini"
	case "claude", "anthropic", "sonnet", "opus", "gpt":
		return "3p"
	case "gemini":
		family := "gemini"
		for _, word := range words[1:] {
			switch word {
			case "orchestrator":
				return "gemini"
			case "argon", "carbon":
				family = word
			}
		}
		return family
	}
	return ""
}

func bucketFamily(id string) string {
	switch id {
	case "", "all", "global", "default", "shared":
		return "global"
	case "gemini":
		return "gemini"
	case "3p", "third-party", "claude-gpt":
		return "3p"
	case "gemini-argon", "gemini-argon-wtu":
		return "argon"
	case "gemini-carbon", "gemini-carbon-wtu":
		return "carbon"
	}
	return "unknown"
}

type quotaReading struct {
	id, window, label, value, reset string
	score                           float64
	sharedFallback                  bool
}

func selectQuota(buckets map[string]json.RawMessage, family string, now time.Time) (primary, other quotaReading) {
	canHaveOwnPool := family == "argon" || family == "carbon"
	hasOwnPool := false
	var readings []quotaReading
	for id, raw := range buckets {
		group, window := quotaWindow(id)
		target := bucketFamily(group)
		sharedFallback := canHaveOwnPool && target == "gemini"
		if target != "global" && target != family && !sharedFallback {
			continue
		}
		var q quotaBucket
		if err := json.Unmarshal(raw, &q); err != nil || q.Disabled {
			continue
		}
		countdown, valid := quotaCountdown(q, now)
		if !valid {
			continue
		}
		// A zero balance binds in either unit. Otherwise use a comparable
		// percentage when available and an absolute balance as a fallback.
		var score float64
		var display string
		switch {
		case q.Fraction != nil && *q.Fraction >= 0 && *q.Fraction <= 1:
			score = 2 - *q.Fraction
			display = fmt.Sprintf("已用 %.0f%%", math.Round((1-*q.Fraction)*100))
		case q.Amount != nil && *q.Amount >= 0:
			display = "剩 " + strconv.FormatFloat(*q.Amount, 'f', -1, 64)
			if *q.Amount == 0 {
				score = 2
			}
		default:
			continue
		}
		// Some plans report a dedicated model pool. A legacy Argon weekly
		// pool has no five-hour window of its own. Do not borrow one from
		// Gemini. Modern snapshots may instead expose only the shared pool.
		if canHaveOwnPool && target == family {
			hasOwnPool = true
		}
		label := window
		if sharedFallback {
			label = strings.TrimSpace("Gemini 共享 " + window)
		}
		readings = append(readings, quotaReading{
			id: id, window: window, label: label, value: display, reset: countdown,
			score: score, sharedFallback: sharedFallback,
		})
	}
	sort.Slice(readings, func(i, j int) bool {
		if readings[i].score == readings[j].score {
			return readings[i].id < readings[j].id
		}
		return readings[i].score > readings[j].score
	})
	for _, reading := range readings {
		if hasOwnPool && reading.sharedFallback {
			continue
		}
		if primary.value == "" {
			primary = reading
		} else if reading.window != primary.window {
			return primary, reading
		}
	}
	return primary, other
}

func quotaCountdown(q quotaBucket, now time.Time) (string, bool) {
	var minutes int64
	full := q.Fraction != nil && *q.Fraction == 1
	if at, err := time.Parse(time.RFC3339, q.ResetTime); err == nil {
		if full && at.Equal(time.Unix(0, 0)) {
			return "", true
		}
		d := at.Sub(now)
		if d <= 0 {
			return "", false
		}
		minutes = int64(math.Ceil(d.Minutes()))
	} else if q.Seconds != nil {
		if full && *q.Seconds == 0 {
			return "", true
		}
		if *q.Seconds <= 0 {
			return "", false
		}
		minutes = 1 + (*q.Seconds-1)/60
	} else {
		return "", true
	}
	if minutes < 60 {
		return fmt.Sprintf("%dm 后重置", minutes), true
	}
	if minutes < 24*60 {
		return fmt.Sprintf("%dh%02dm 后重置", minutes/60, minutes%60), true
	}
	return fmt.Sprintf("%dd%dh 后重置", minutes/1440, minutes%1440/60), true
}
