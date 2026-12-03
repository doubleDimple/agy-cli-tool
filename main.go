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

const usageText = `agy-hud — Antigravity CLI 的项目状态栏

  agy-hud setup                    安装并启用状态栏和终端标题
  agy-hud uninstall                卸载并恢复先前的配置
  agy-hud preview [--width 80]     预览轨道灯和不同工作状态
  agy-hud status                   从标准输入读取 agy JSON，输出状态栏
  agy-hud title                    从标准输入读取 agy JSON，输出标签页标题

status 和 preview 支持 --ascii，可在字形不全的终端使用。
`

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		_, err := io.WriteString(out, usageText)
		return err
	}
	command := args[0]
	switch command {
	case "help", "-h", "--help":
		_, err := io.WriteString(out, usageText)
		return err
	case "setup", "uninstall":
		if len(args) != 1 {
			return fmt.Errorf("%s 不接受额外参数", command)
		}
		return manageInstallation(command)
	case "status", "title", "preview":
	default:
		return fmt.Errorf("未知命令 %q。运行 agy-hud help 查看用法", command)
	}

	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(out)
	ascii := flags.Bool("ascii", os.Getenv("AGY_HUD_ASCII") == "1", "使用 ASCII 状态图标")
	var width int
	if command == "preview" {
		flags.IntVar(&width, "width", 0, "模拟终端列数")
	}
	if err := flags.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("%s 不接受位置参数", command)
	}
	if command == "preview" {
		if width < 0 || width > 4096 {
			return fmt.Errorf("预览宽度须在 1 到 4096 列之间")
		}
		return preview(out, width, *ascii)
	}

	now := time.Now()
	s, err := readSnapshot(in, now)
	if err != nil {
		// An empty title would clear the user's tab. Keep a short, neutral label.
		line := "agy · 等待数据"
		if command == "title" {
			line = "agy"
		}
		_, err = fmt.Fprintln(out, line)
		return err
	}
	s.ASCII = *ascii
	s.Color = useColor() && !s.ASCII
	s.Frame = now.UnixNano() / int64(350*time.Millisecond)
	if command == "title" {
		s.Host = sshHost()
		_, err = fmt.Fprintln(out, renderTitle(s))
	} else {
		completeGitState(&s)
		_, err = fmt.Fprintln(out, renderStatus(s))
	}
	return err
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

func readSnapshot(in io.Reader, now time.Time) (hudState, error) {
	// A host can keep the pipe open. A complete JSON object is sufficient,
	// and an incomplete write must not keep the renderer alive until agy's timeout.
	type result struct {
		state hudState
		err   error
	}
	done := make(chan result, 1)
	go func() {
		s, err := readState(in, now)
		done <- result{s, err}
	}()
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case value := <-done:
		return value.state, value.err
	case <-timer.C:
		return hudState{}, fmt.Errorf("等待 agy 数据超时")
	}
}

func preview(out io.Writer, width int, ascii bool) error {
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
	s := hudState{Project: project, Branch: "feat/hud", Dirty: true,
		Width: width, ASCII: ascii, Input: &input, Output: &output,
		Color:      interactive && useColor() && !ascii,
		QuotaLabel: "5h", QuotaValue: "已用 92%", QuotaReset: "24m 后重置",
		OtherQuotaLabel: "7天", OtherQuotaValue: "已用 36%", OtherQuotaReset: "3d2h 后重置"}
	states := []string{"idle", "thinking", "tool_use", "confirm", "idle"}
	for i, state := range states {
		s.State = state
		s.Confirm = state == "confirm"
		frames := 1
		if interactive && state == "thinking" {
			frames = 8
		}
		for frame := 0; frame < frames; frame++ {
			s.Frame = int64(frame)
			line := renderStatus(s)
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
