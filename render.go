package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// agy draws the prompt panel around our line. Leave room for its edges.
const panelMargin = 2

func renderStatus(s hudState) string {
	width := s.Width
	if width <= 0 {
		width = 80
	}
	if width > 4096 {
		width = 4096
	}
	if width > panelMargin {
		width -= panelMargin
	}
	project := cleanLabel(s.Project)
	if project == "" {
		project = "agy"
	}
	status, logo := agentDisplay(s)
	separator := " │ "
	quota := cleanLabel(s.QuotaValue)
	if quota == "" {
		quota = "—"
	}
	quotaLabel := cleanLabel(s.QuotaLabel)
	if quotaLabel == "" {
		quotaLabel = "额度"
	}
	quota = quotaLabel + " " + quota
	token := tokenDisplay(s.Input, s.Output)
	splitTokens := ""
	if s.Input != nil && *s.Input >= 0 && s.Output != nil && *s.Output >= 0 {
		splitTokens = "↑" + compactNumber(uint64(*s.Input)) + " ↓" + compactNumber(uint64(*s.Output))
	}
	stateDisplay := logo + " " + status
	compact := width <= 54
	if compact {
		separator = " "
		if !s.Confirm {
			short := strings.TrimSuffix(status, "中")
			if s.State == "tool_use" {
				short = "工具"
			}
			stateDisplay = logo + short
		}
		quota = strings.ReplaceAll(strings.Replace(quota, "已用", "用", 1), " ", "")
		token = strings.ReplaceAll(token, " ", "")
		splitTokens = ""
	}
	// Keep a recognizable project name even on a phone-sized terminal.
	projectBudget := width / 3
	if projectBudget < 12 {
		projectBudget = 12
	}
	if compact {
		// With enough room for all four essentials, trim just the project
		// until its name and all three readings fit on the same row.
		spare := width - columns(stateDisplay) - columns(quota) - columns(token) - 3*columns(separator)
		if spare >= 8 && projectBudget > spare {
			projectBudget = spare
		}
	}
	if s.Confirm {
		reserve := columns(status) + columns(separator)
		if width > columns(stateDisplay)+columns(separator) {
			reserve = columns(stateDisplay) + columns(separator)
		}
		if width > reserve && projectBudget > width-reserve {
			projectBudget = width - reserve
		}
	}
	if projectBudget > width {
		projectBudget = width
	}
	shortProject := shortenLabel(project, projectBudget)

	// Reserve space in importance order, then emit segments in reading order.
	const (
		projectSlot = iota
		branchSlot
		stateSlot
		quotaSlot
		resetSlot
		otherQuotaSlot
		otherResetSlot
		tokenSlot
		contextSlot
		agentsSlot
		segmentCount
	)
	var segments [segmentCount]string
	segments[projectSlot] = shortProject
	room := width - columns(shortProject)
	add := func(slot int, options ...string) {
		for _, value := range options {
			if value == "" {
				continue
			}
			needed := columns(separator) + columns(value)
			if needed <= room {
				segments[slot] = value
				room -= needed
				return
			}
		}
	}
	add(stateSlot, stateDisplay, status)
	add(quotaSlot, quota)
	add(tokenSlot, splitTokens, token)
	if segments[quotaSlot] != "" {
		add(resetSlot, cleanLabel(s.QuotaReset))
		if !compact {
			label, value := cleanLabel(s.OtherQuotaLabel), cleanLabel(s.OtherQuotaValue)
			if label != "" && value != "" {
				add(otherQuotaSlot, label+" "+value)
			}
		}
	}
	branch := cleanLabel(s.Branch)
	if branch != "" {
		if s.Dirty {
			branch += "*"
		}
		if available := room - columns(separator); available >= 6 {
			add(branchSlot, shortenLabel(branch, available))
		} else {
			add(branchSlot, branch)
		}
	}
	if s.ContextPercent != nil && *s.ContextPercent >= 80 && !math.IsInf(*s.ContextPercent, 0) {
		add(contextSlot, fmt.Sprintf("上下文 %.0f%%", *s.ContextPercent))
	}
	if s.RunningAgents > 0 {
		add(agentsSlot, fmt.Sprintf("子代理 %d", s.RunningAgents))
	}
	if segments[otherQuotaSlot] != "" {
		add(otherResetSlot, cleanLabel(s.OtherQuotaReset))
	}
	if shortProject != project {
		longer := shortenLabel(project, columns(shortProject)+room)
		room -= columns(longer) - columns(shortProject)
		segments[projectSlot] = longer
	}
	if s.Color && segments[stateSlot] != "" {
		var color string
		switch {
		case s.Confirm:
			color = "\x1b[33m"
		case s.State == "error":
			color = "\x1b[31m"
		case s.State == "working" || s.State == "thinking":
			color = "\x1b[36m"
		}
		if color != "" {
			segments[stateSlot] = color + segments[stateSlot] + "\x1b[0m"
		}
	}
	line := make([]string, 0, len(segments))
	for _, part := range segments {
		if part != "" {
			line = append(line, part)
		}
	}
	return strings.Repeat(" ", room) + strings.Join(line, separator)
}

func renderTitle(s hudState) string {
	state, _ := agentDisplay(s)
	prefix := "●"
	if s.ASCII {
		prefix = "o"
	}
	if s.Confirm {
		prefix = "[!]"
	}
	parts := []string{prefix + " " + state}
	for _, value := range []string{s.Project, s.Host} {
		if clean := cleanLabel(value); clean != "" {
			parts = append(parts, clean)
		}
	}
	return strings.Join(parts, " · ")
}

func agentDisplay(s hudState) (label, logo string) {
	if s.Confirm {
		return "待确认", "[!]"
	}
	logo = "·●·"
	if s.ASCII {
		logo = ".o."
	}
	switch s.State {
	case "working", "thinking":
		frames := [4]string{"⠁●⢀", "⠈●⡀", "⢀●⠁", "⡀●⠈"}
		if s.ASCII {
			frames = [4]string{"*o.", "'o.", ".o*", ".o'"}
		}
		label = "处理中"
		if s.State == "thinking" {
			label = "思考中"
		}
		return label, frames[uint64(s.Frame)%uint64(len(frames))]
	case "tool_use":
		return "执行工具", logo
	case "reviewing":
		return "审阅中", logo
	case "authenticating":
		return "认证中", logo
	case "initializing":
		return "启动中", logo
	case "error":
		return "错误", "[!]"
	case "idle":
		return "就绪", logo
	default:
		return "状态未知", logo
	}
}

func tokenDisplay(in, out *int64) string {
	var value uint64
	var direction string
	haveIn, haveOut := in != nil && *in >= 0, out != nil && *out >= 0
	if !haveIn && !haveOut {
		return "tok —"
	}
	if haveIn {
		value += uint64(*in)
	} else {
		direction = "出 "
	}
	if haveOut {
		value += uint64(*out)
	} else {
		direction = "入 "
	}
	return direction + compactNumber(value) + " tok"
}

func compactNumber(value uint64) string {
	suffix := ""
	n := strconv.FormatUint(value, 10)
	if value >= 1000 {
		units := []string{"k", "M", "B", "T", "P", "E"}
		magnitude := float64(value)
		for _, unit := range units {
			magnitude /= 1000
			suffix = unit
			if math.Round(magnitude*10) < 10000 {
				break
			}
		}
		n = strings.TrimSuffix(strconv.FormatFloat(magnitude, 'f', 1, 64), ".0")
	}
	return n + suffix
}

// Drop terminal control sequences even if a repository name or host contains
// their payload. Preserve ordinary text inside OSC 8 hyperlinks.
func cleanLabel(value string) string {
	const (
		plain = iota
		escape
		csi
		controlString
		stringEscape
	)
	state := plain
	var b strings.Builder
	for _, r := range value {
		switch state {
		case escape:
			switch r {
			case '[':
				state = csi
			case ']', 'P', 'X', '^', '_':
				state = controlString
			default:
				state = plain
			}
		case csi:
			if r >= 0x40 && r <= 0x7e {
				state = plain
			}
		case controlString:
			switch r {
			case '\a', 0x9c:
				state = plain
			case '\x1b':
				state = stringEscape
			}
		case stringEscape:
			state = controlString
			if r == '\\' {
				state = plain
			}
		default:
			switch {
			case r == '\x1b':
				state = escape
			case r == 0x9b:
				state = csi
			case r == 0x90 || r == 0x98 || r == 0x9d || r == 0x9e || r == 0x9f:
				state = controlString
			case unicode.IsSpace(r):
				b.WriteByte(' ')
			case unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && r != '\u200d'):
			default:
				b.WriteRune(r)
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func wideRune(r rune) bool {
	return r >= 0x1100 && (r <= 0x115f || r == 0x2329 || r == 0x232a ||
		(r >= 0x2e80 && r <= 0xa4cf && r != 0x303f) ||
		(r >= 0xac00 && r <= 0xd7a3) || (r >= 0xf900 && r <= 0xfaff) ||
		(r >= 0xfe10 && r <= 0xfe19) || (r >= 0xfe30 && r <= 0xfe6f) ||
		(r >= 0xff01 && r <= 0xff60) || (r >= 0xffe0 && r <= 0xffe6) ||
		(r >= 0x1f300 && r <= 0x1faff) || (r >= 0x20000 && r <= 0x3fffd))
}

func flagRune(r rune) bool { return r >= 0x1f1e6 && r <= 0x1f1ff }

// Measure terminal cells, including common composed names, emoji and flags.
// East Asian ambiguous characters use the usual terminal width of one.
func nextCell(s string) (bytes, width int) {
	r, bytes := utf8.DecodeRuneInString(s)
	width = 1
	if wideRune(r) || flagRune(r) {
		width = 2
	} else if unicode.IsMark(r) || r == '\u200d' {
		width = 0
	}
	flag, join := flagRune(r), false
	for bytes < len(s) {
		next, size := utf8.DecodeRuneInString(s[bytes:])
		switch {
		case next == '\u200d':
			join = true
		case next == '\ufe0f' || next == '\u20e3':
			width = 2
		case unicode.IsMark(next) || next >= 0x1f3fb && next <= 0x1f3ff:
		case join:
			join = false
			if wideRune(next) {
				width = 2
			}
		case flag && flagRune(next):
			flag = false
		default:
			return bytes, width
		}
		bytes += size
	}
	return bytes, width
}

func columns(s string) int {
	width := 0
	for len(s) > 0 {
		n, w := nextCell(s)
		width += w
		s = s[n:]
	}
	return width
}

func shortenLabel(s string, limit int) string {
	w := columns(s)
	if w <= limit {
		return s
	}
	if limit < 1 {
		return ""
	}
	for w > limit-1 {
		n, lost := nextCell(s)
		s = s[n:]
		w -= lost
	}
	return "…" + s
}
