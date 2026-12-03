package main

import "strings"

type petStats struct {
	Project        string   `json:"project"`
	Model          string   `json:"model"`
	Branch         string   `json:"branch"`
	State          string   `json:"state"`
	Lang           string   `json:"lang"`
	Planning       bool     `json:"planning"`
	Confirm        bool     `json:"confirm"`
	DoneUntil      int64    `json:"done_until"`
	TurnInput      *int64   `json:"turn_input"`
	TurnOutput     *int64   `json:"turn_output"`
	Input          *int64   `json:"input"`
	Output         *int64   `json:"output"`
	Quota          string   `json:"quota"`
	OtherQuota     string   `json:"other_quota"`
	ContextPercent *float64 `json:"context_percent"`
	Agents         int      `json:"agents"`
	Tasks          int      `json:"tasks"`
	TerminalWidth  int      `json:"terminal_width,omitempty"`
}

func statsForPet(s hudState) petStats {
	branch := cleanLabel(s.Branch)
	if s.Dirty && branch != "" {
		branch += "*"
	}
	quota := func(label, value, reset string) string {
		if value == "" {
			return ""
		}
		line := strings.TrimSpace(label + " " + value)
		if reset != "" {
			line += " · " + reset
		}
		return cleanLabel(line)
	}
	return petStats{Project: cleanLabel(s.Project), Model: cleanLabel(s.Model), Branch: branch, State: s.State,
		Lang: s.Lang, Planning: s.Planning, Confirm: s.Confirm, DoneUntil: s.DoneUntil,
		TurnInput: s.TurnInput, TurnOutput: s.TurnOutput, Input: s.Input, Output: s.Output,
		Quota: quota(s.QuotaLabel, s.QuotaValue, s.QuotaReset), OtherQuota: quota(s.OtherQuotaLabel, s.OtherQuotaValue, s.OtherQuotaReset),
		ContextPercent: s.ContextPercent, Agents: s.RunningAgents, Tasks: s.BackgroundTasks, TerminalWidth: s.Width}
}
