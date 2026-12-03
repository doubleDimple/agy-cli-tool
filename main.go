package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Each invocation renders one complete snapshot supplied by agy.
type hudState struct {
	Lang            string
	ConversationID  string `json:"-"`
	CycleMode       string
	Model           string
	Planning        bool
	DoneUntil       int64
	TurnInput       *int64
	TurnOutput      *int64
	Project         string
	Workspace       string
	VCSType         string
	Branch          string
	Dirty           bool
	GitDirtyKnown   bool
	Host            string
	State           string
	Confirm         bool
	RunningAgents   int
	BackgroundTasks int
	Input, Output   *int64
	ContextPercent  *float64
	QuotaLabel      string
	QuotaValue      string
	QuotaReset      string
	OtherQuotaLabel string
	OtherQuotaValue string
	OtherQuotaReset string
	Width           int
	Frame           int64
	ASCII           bool
	Color           bool
}

const usageZH = `agy-hud — Antigravity CLI 的项目状态栏

  agy-hud setup                    安装并启用状态栏和终端标题
  agy-hud uninstall                卸载并恢复先前的配置
  agy-hud preview [--width 80]     预览小猫、奔跑动作和完成摘要
  agy-hud pet [agy 参数]           在本地终端运行 agy 和可点击的小猫
  agy-hud pet-access [off]         启用 macOS 窗口定位，或关闭此功能
  agy-hud live [agy 参数]          使用 tmux 或 Screen 运行 agy（tmux 3.2+ 支持点击小猫）
  agy-hud lang [en|zh]             查看当前语言，或保存默认语言
  agy-hud status                   从标准输入读取 agy JSON，输出状态栏
  agy-hud title                    从标准输入读取 agy JSON，输出标签页标题

status、title 和 preview 支持 --lang en|zh 和 --ascii。
`

const usageEN = `agy-hud — project status for Antigravity CLI

  agy-hud setup                   Install the status line and window title
  agy-hud uninstall               Uninstall and restore previous settings
  agy-hud preview [--width 80]    Preview the resting cat, run cycle and turn summary
  agy-hud pet [agy arguments]     Run agy with a clickable cat on your Mac
  agy-hud pet-access [off]        Enable or turn off macOS window tracking
  agy-hud live [agy arguments]    Run agy in tmux or Screen (clickable cat in tmux 3.2+)
  agy-hud lang [en|zh]            Show or set the default HUD language
  agy-hud status                  Read an agy snapshot and print the status line
  agy-hud title                   Read an agy snapshot and print the tab title

status, title and preview accept --lang en|zh and --ascii.
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	lang := effectiveLanguage()
	if len(args) == 0 {
		_, err := io.WriteString(out, hudText(lang, usageEN, usageZH))
		return err
	}
	command := args[0]
	switch command {
	case "help", "-h", "--help":
		_, err := io.WriteString(out, hudText(lang, usageEN, usageZH))
		return err
	case "lang":
		switch len(args) {
		case 1:
			_, err := fmt.Fprintln(out, lang)
			return err
		case 2:
			path, err := languagePath()
			if err != nil {
				return err
			}
			code, err := saveLanguage(path, args[1])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(out, hudText(code, "HUD default language: English", "HUD 默认语言已设为中文"))
			return err
		default:
			return fmt.Errorf("usage: agy-hud lang [en|zh]")
		}
	case "live":
		return runLive(args[1:])
	case "pet":
		return runPet(args[1:])
	case "pet-access":
		return requestPetAccess(args[1:])
	case "live-capture":
		return captureLive(in, out, lang)
	case "live-feed":
		return feedLive(out, lang)
	case "setup", "uninstall":
		if len(args) != 1 {
			return fmt.Errorf(hudText(lang, "%s takes no arguments", "%s 不接受额外参数"), command)
		}
		return manageInstallation(command)
	case "status", "title", "preview":
	default:
		return fmt.Errorf(hudText(lang, "unknown command %q; run agy-hud help", "未知命令 %q。运行 agy-hud help 查看用法"), command)
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(out)
	ascii := flags.Bool("ascii", os.Getenv("AGY_HUD_ASCII") == "1", hudText(lang, "use ASCII status icons", "使用 ASCII 状态图标"))
	language := flags.String("lang", lang, hudText(lang, "HUD language (en or zh)", "界面语言（en 或 zh）"))
	var full bool
	if command == "status" || command == "preview" {
		flags.BoolVar(&full, "full", os.Getenv("AGY_HUD_VIEW") == "full", hudText(lang, "show all available usage", "显示完整用量"))
	}
	var width int
	if command == "preview" {
		flags.IntVar(&width, "width", 0, hudText(lang, "preview terminal width in columns", "模拟终端列数"))
	}
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf(hudText(lang, "%s takes no positional arguments", "%s 不接受位置参数"), command)
	}
	lang = languageCode(*language)
	if lang == "" {
		return fmt.Errorf("unknown language %q (en, zh)", *language)
	}
	if command == "preview" {
		if width < 0 || width > 4096 {
			return fmt.Errorf(hudText(lang, "preview width must be from 1 to 4096 columns", "预览宽度须在 1 到 4096 列之间"))
		}
		return preview(out, width, *ascii, lang, full)
	}

	now := time.Now()
	s, err := readSnapshot(in, now, lang)
	if err != nil {
		// An empty title would clear the user's tab. Keep a short, neutral label.
		line := hudText(lang, "agy · Waiting for data", "agy · 等待数据")
		if command == "title" {
			line = "agy"
		}
		_, err = fmt.Fprintln(out, line)
		return err
	}
	s.Lang = lang
	s.ASCII = *ascii
	s.Color = useColor() && !s.ASCII
	s.Frame = now.UnixNano() / int64(350*time.Millisecond)
	if command == "title" {
		s.Host = sshHost()
		_, err = fmt.Fprintln(out, renderTitle(s))
	} else {
		completeGitState(&s)
		_ = trackPet(&s, now)
		visible, marker := updateDesktopPet(s)
		_, err = fmt.Fprintln(out, renderDesktopStatus(s, now, full, visible, marker))
	}
	return err
}

func renderDesktopStatus(s hudState, now time.Time, full, visible bool, marker *petMarker) string {
	prefix := ""
	if marker != nil && canRenderPetMarker(s) {
		prefix = marker.prefix()
		s.Width = hudContentWidth(s.Width) - petMarkerColumns + panelMargin
	}
	if full {
		return prefix + renderStatus(s)
	}
	if visible && prefix != "" {
		// Leave room for the clickable companion and keep the project label.
		return prefix + shortenLabel(cleanLabel(s.Project), hudContentWidth(s.Width))
	}
	return prefix + renderPetSummary(s, s.DoneUntil > now.Unix(), s.TurnInput, s.TurnOutput)
}

func sshHost() string {
	if os.Getenv("SSH_CONNECTION") == "" && os.Getenv("SSH_TTY") == "" {
		return ""
	}
	name, err := os.Hostname()
	if err != nil || name == "" {
		// Some macOS terminal sandboxes deny the sysctl used by older Go runtimes.
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		data, _ := exec.CommandContext(ctx, "hostname").Output()
		name = strings.TrimSpace(string(data))
	}
	return strings.SplitN(name, ".", 2)[0]
}

func readSnapshot(in io.Reader, now time.Time, lang string) (hudState, error) {
	// A host can keep the pipe open. A complete JSON object is sufficient,
	// and an incomplete write must not keep the renderer alive until agy's timeout.
	type result struct {
		state hudState
		err   error
	}
	done := make(chan result, 1)
	go func() {
		s, err := readStateLanguage(in, now, lang)
		s.State = petActivity(s)
		done <- result{s, err}
	}()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case value := <-done:
		return value.state, value.err
	case <-timer.C:
		return hudState{}, fmt.Errorf(hudText(lang, "timed out waiting for agy", "等待 agy 数据超时"))
	}
}

func preview(out io.Writer, width int, ascii bool, lang string, full bool) error {
	f, isFile := out.(*os.File)
	interactive := false
	if isFile {
		stat, err := f.Stat()
		interactive = err == nil && stat.Mode()&os.ModeCharDevice != 0 && os.Getenv("TERM") != "dumb"
	}
	if width == 0 {
		width = 80
		if interactive {
			width = terminalColumns(f, width)
		}
	}
	project := "agy-cli-tool"
	if cwd, err := os.Getwd(); err == nil && filepath.Base(cwd) != "/" {
		project = filepath.Base(cwd)
	}
	input, output := int64(12400), int64(2100)
	s := hudState{Lang: lang, Project: project, Branch: "feat/hud", Dirty: true,
		Width: width, ASCII: ascii, Input: &input, Output: &output,
		Color:      interactive && useColor() && !ascii,
		QuotaLabel: "5h", QuotaValue: hudText(lang, "92% used", "已用 92%"), QuotaReset: hudText(lang, "resets in 24m", "24m 后重置"),
		OtherQuotaLabel: hudText(lang, "7d", "7天"), OtherQuotaValue: hudText(lang, "36% used", "已用 36%"), OtherQuotaReset: hudText(lang, "resets in 3d2h", "3d2h 后重置")}
	turnIn, turnOut := int64(2450), int64(365)
	states := []string{"idle", "planning", "thinking", "tool_use", "done", "idle"}
	for i, state := range states {
		s.State = state
		s.Planning = state == "planning"
		if s.Planning {
			s.State = "working"
		}
		if state == "done" {
			s.State = "idle"
		}
		frames := 1
		if interactive && (petBusy(s) || state == "done") {
			frames = 5
		}
		for frame := 0; frame < frames; frame++ {
			s.Frame = int64(frame)
			line := renderPetSummary(s, state == "done", &turnIn, &turnOut)
			if full {
				line = renderStatus(s)
			}
			if interactive {
				line = "\r\x1b[2K" + line
			} else {
				line += "\n"
			}
			if _, err := io.WriteString(out, line); err != nil {
				return err
			}
			if interactive && i < len(states)-1 {
				time.Sleep(350 * time.Millisecond)
			}
		}
	}
	if interactive {
		_, err := fmt.Fprintln(out)
		return err
	}
	return nil
}

func useColor() bool {
	term := os.Getenv("TERM")
	return term != "" && term != "dumb" && os.Getenv("NO_COLOR") == ""
}

func terminalColumns(file *os.File, fallback int) int {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "stty", "size")
	cmd.Stdin = file
	data, _ := cmd.Output()
	fields := strings.Fields(string(data))
	value := os.Getenv("COLUMNS")
	if len(fields) == 2 {
		value = fields[1]
	}
	if n, err := strconv.Atoi(value); err == nil && n > 0 && n <= 4096 {
		return n
	}
	return fallback
}
