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
	ConversationID string `json:"conversation_id"`
	SessionID      string `json:"session_id"`
	CycleMode      string `json:"cycle_mode"`
	CWD            string `json:"cwd"`
	Workspace      struct {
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
	Tasks     int    `json:"task_count"`
	Subagents []struct {
		Status string `json:"status"`
	} `json:"subagents"`
	Quota map[string]json.RawMessage `json:"quota"`
}

func readState(r io.Reader, now time.Time) (hudState, error) {
	return readStateLanguage(r, now, "en")
}

func readStateLanguage(r io.Reader, now time.Time, lang string) (hudState, error) {
	var p *statusPayload
	// The CLI can keep stdin open after the closing brace. Decode one value.
	if err := json.NewDecoder(io.LimitReader(r, maxPayloadBytes)).Decode(&p); err != nil {
		return hudState{}, err
	}
	if p == nil {
		return hudState{}, errors.New("expected status line object")
	}
	s := hudState{Lang: lang, Width: p.Width, State: p.State, Confirm: p.Confirm,
		VCSType: strings.ToLower(strings.TrimSpace(p.VCS.Type)),
		Input:   p.Window.Input, Output: p.Window.Output, ContextPercent: p.Window.Percent}
	s.Model = p.Model.Display
	if s.Model == "" {
		s.Model = p.Model.ID
	}
	s.ConversationID = p.ConversationID
	if s.ConversationID == "" {
		s.ConversationID = p.SessionID
	}
	s.CycleMode = p.CycleMode
	if p.Tasks > 0 {
		s.BackgroundTasks = p.Tasks
	}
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
	s.Planning = s.State == "planning" || s.CycleMode == "plan" && petBusy(s)
	family := modelQuotaFamily(p.Model.ID)
	if family == "" {
		family = modelQuotaFamily(p.Model.Display)
	}
	primary, other := selectQuota(p.Quota, family, now)
	s.QuotaLabel, s.QuotaValue, s.QuotaReset = primary.format(lang)
	s.OtherQuotaLabel, s.OtherQuotaValue, s.OtherQuotaReset = other.format(lang)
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
		{"weekly", "7d"}, {"7d", "7d"}, {"5h", "5h"}, {"daily", "24h"}, {"monthly", "month"},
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
	id, window, value, reset string
	score                    float64
	amount, sharedFallback   bool
}

func (reading quotaReading) format(lang string) (label, value, reset string) {
	if reading.value == "" {
		return "", "", ""
	}
	label = reading.window
	switch label {
	case "7d":
		label = hudText(lang, "7d", "7天")
	case "month":
		label = hudText(lang, "month", "月")
	}
	if reading.sharedFallback {
		label = strings.TrimSpace(hudText(lang, "Gemini shared ", "Gemini 共享 ") + label)
	}
	if reading.amount {
		value = fmt.Sprintf(hudText(lang, "%s left", "剩 %s"), reading.value)
	} else {
		value = fmt.Sprintf(hudText(lang, "%s used", "已用 %s"), reading.value)
	}
	if reading.reset != "" {
		reset = fmt.Sprintf(hudText(lang, "resets in %s", "%s 后重置"), reading.reset)
	}
	return label, value, reset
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
		var value string
		var amount bool
		switch {
		case q.Fraction != nil && *q.Fraction >= 0 && *q.Fraction <= 1:
			score = 2 - *q.Fraction
			value = fmt.Sprintf("%.0f%%", math.Round((1-*q.Fraction)*100))
		case q.Amount != nil && *q.Amount >= 0:
			value = strconv.FormatFloat(*q.Amount, 'f', -1, 64)
			amount = true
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
		readings = append(readings, quotaReading{
			id: id, window: window, value: value, reset: countdown,
			score: score, amount: amount, sharedFallback: sharedFallback,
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
		return fmt.Sprintf("%dm", minutes), true
	}
	if minutes < 24*60 {
		return fmt.Sprintf("%dh%02dm", minutes/60, minutes%60), true
	}
	return fmt.Sprintf("%dd%dh", minutes/1440, minutes%1440/60), true
}
