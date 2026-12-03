package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func findLiveTmux() string {
	path, err := exec.LookPath("tmux")
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, path, "-V").Output()
	var major, minor int
	_, scanErr := fmt.Sscanf(string(data), "tmux %d.%d", &major, &minor)
	if err != nil || scanErr != nil || major < 3 || major == 3 && minor < 2 {
		return ""
	}
	return path
}

func writeTmuxSnapshot(dir string, s hudState) error {
	data, err := json.Marshal(statsForPet(s))
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "tmux-view.json"), data, 0600)
}

// Only the orbit's cells carry a mouse range. Expanding upward preserves both
// the click target and keyboard focus in agy. Use a private server/config.
const tmuxPetConfig = `set -g mouse on
set -g prefix None
set -g status-position bottom
set -g status-style default
set -g status-interval 0
set -g status 4
set -g @orbit_open 0
set -g status-format[0] '#[align=right]#{?@orbit_open,#{ORBIT_LINE0},#[range=right]#{ORBIT_SPRITE0}#[norange]}'
set -g status-format[1] '#[align=right]#{?@orbit_open,#{ORBIT_LINE1}  ,}#[range=right]#{?@orbit_open,#{ORBIT_SPRITE0},#{ORBIT_SPRITE1}}#[norange]'
set -g status-format[2] '#[align=right]#{?@orbit_open,#{ORBIT_LINE2}  ,}#[range=right]#{?@orbit_open,#{ORBIT_SPRITE1},#{ORBIT_SPRITE2}}#[norange]'
set -g status-format[3] '#[align=right]#{?@orbit_open,#{ORBIT_LINE3}  ,#{ORBIT_RECEIPT}}#[range=right]#{?@orbit_open,#{ORBIT_SPRITE2},#{ORBIT_SPRITE3}}#[norange]'
set -g status-format[4] '#[align=right,range=right]#{ORBIT_SPRITE3}#[norange]'
bind-key -T root MouseUp1StatusRight if-shell -F '#{@orbit_open}' { set -g @orbit_open 0 ; set -g status 4 } { set -g @orbit_open 1 ; set -g status 5 }
`

func runTmuxLive(tmux, agy, dir string, args []string) error {
	config := filepath.Join(dir, "tmux.conf")
	if err := os.WriteFile(config, []byte(tmuxPetConfig), 0600); err != nil {
		return err
	}
	// tmux accepts a shell command when launching a pane. Give it a fixed,
	// private launcher so arguments cannot be reinterpreted as tmux syntax.
	launcher := filepath.Join(dir, "run-agy")
	words := []string{"exec", shellPath(agy)}
	for _, arg := range args {
		words = append(words, shellPath(arg))
	}
	if err := os.WriteFile(launcher, []byte("#!/bin/sh\n"+strings.Join(words, " ")+"\n"), 0700); err != nil {
		return err
	}
	socket := filepath.Join(dir, "tmux.sock")
	start := exec.Command(tmux, "-S", socket, "-f", config, "new-session", "-d", "-s", "orbit", "/bin/sh", launcher)
	for _, pair := range os.Environ() {
		switch strings.SplitN(pair, "=", 2)[0] {
		case "TMUX", "TMUX_PANE", liveDirEnv, "AGY_HUD_LIVE_BACKEND":
			continue
		}
		start.Env = append(start.Env, pair)
	}
	start.Env = append(start.Env, liveDirEnv+"="+dir, "AGY_HUD_LIVE_BACKEND=tmux")
	if data, err := start.CombinedOutput(); err != nil {
		return fmt.Errorf("start tmux: %w: %s", err, strings.TrimSpace(string(data)))
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, tmux, "-S", socket, "kill-server").Run()
	}()
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		updateTmuxPet(ctx, tmux, socket, dir)
	}()
	attach := exec.Command(tmux, "-S", socket, "attach-session", "-t", "orbit")
	attach.Env = start.Env
	attach.Stdin, attach.Stdout, attach.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := waitLiveProcess(attach)
	cancel()
	<-finished
	return err
}

var tmuxFields = [...]string{"LINE0", "LINE1", "LINE2", "LINE3", "RECEIPT", "SPRITE0", "SPRITE1", "SPRITE2", "SPRITE3"}

func tmuxView(s petStats, now time.Time) [len(tmuxFields)]string {
	tr := func(en, zh string) string { return hudText(s.Lang, en, zh) }
	number := func(n *int64) string {
		if n == nil {
			return "—"
		}
		return strconv.FormatInt(*n, 10)
	}
	h := hudState{Lang: s.Lang, State: s.State, Confirm: s.Confirm, Planning: s.Planning,
		ASCII: os.Getenv("AGY_HUD_ASCII") == "1", Color: useColor(), Frame: now.UnixNano() / int64(250*time.Millisecond)}
	finished := now.Unix() < s.DoneUntil
	phase := petPhase(s.State, s.Planning, s.Confirm, finished)
	header := []string{petLabel(h, phase, false)}
	for _, v := range []string{s.Project, s.Branch, s.Model} {
		if v != "" {
			header = append(header, v)
		}
	}
	counts := tr("Turn in/out ", "本轮入/出 ") + number(s.TurnInput) + "/" + number(s.TurnOutput) +
		tr("  ·  Session in/out ", "  ·  会话入/出 ") + number(s.Input) + "/" + number(s.Output)
	counters := []string{}
	if s.OtherQuota != "" {
		counters = append(counters, s.OtherQuota)
	}
	if s.ContextPercent != nil {
		counters = append(counters, fmt.Sprintf(tr("Context %.0f%%", "上下文 %.0f%%"), *s.ContextPercent))
	}
	if s.Agents > 0 {
		counters = append(counters, fmt.Sprintf(tr("Agents %d", "子代理 %d"), s.Agents))
	}
	if s.Tasks > 0 {
		counters = append(counters, fmt.Sprintf(tr("Tasks %d", "任务 %d"), s.Tasks))
	}
	quota := s.Quota
	if quota == "" {
		quota = "—"
	}
	receipt := ""
	if finished {
		receipt = tr("Done ", "完成 ") + "↑" + number(s.TurnInput) + " ↓" + number(s.TurnOutput) + " · " + quota
		width := s.TerminalWidth
		if width <= 0 {
			width = 80
		}
		receipt = shortenLabel(receipt, width-orbitSpriteWidth-2)
	} else if s.Confirm {
		receipt = "[!]"
	}
	view := [len(tmuxFields)]string{strings.Join(header, "  ·  "), counts, tr("Quota ", "额度 ") + quota,
		strings.Join(counters, "  ·  "), receipt}
	// Only the generated sprite contains tmux styles. Keep repository,
	// model, and quota text literal even when a name contains "#[...]".
	for i := 0; i < 5; i++ {
		view[i] = strings.ReplaceAll(cleanLabel(view[i]), "#", "##")
	}
	if view[4] != "" {
		view[4] += "  "
	}
	copy(view[5:], tmuxOrbit(h))
	return view
}

func updateTmuxPet(ctx context.Context, tmux, socket, dir string) {
	var last [len(tmuxFields)]string
	var raw []byte
	s := petStats{State: "initializing", Lang: effectiveLanguage()}
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if data, err := os.ReadFile(filepath.Join(dir, "tmux-view.json")); err == nil && !bytes.Equal(raw, data) {
			var next petStats
			if json.Unmarshal(data, &next) == nil {
				s, raw = next, data
			}
		}
		view := tmuxView(s, time.Now())
		var commands strings.Builder
		for i, text := range view {
			if text != last[i] {
				// Hidden variables stay in the private server; writing a user
				// option on every frame would redraw all panes over SSH.
				fmt.Fprintf(&commands, "set-environment -gh ORBIT_%s %s\n", tmuxFields[i], shellPath(text))
			}
		}
		if commands.Len() > 0 {
			commands.WriteString("refresh-client -S\n")
			update, cancel := context.WithTimeout(ctx, time.Second)
			command := exec.CommandContext(update, tmux, "-S", socket, "source-file", "-")
			command.Stdin = strings.NewReader(commands.String())
			if command.Run() == nil {
				last = view
			}
			cancel()
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}
