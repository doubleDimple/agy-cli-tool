package main

import "strings"

const restingGlyph = "--(>_)--"

// One line keeps the orbit visible on SSH clients with only an ASCII font.
// The planet stays put while the satellite sweeps across the ring.
var circlingGlyph = [...]string{
	`o-(>_)--`,
	`-o(>_)--`,
	`--(>_)o-`,
	`--(>_)-o`,
}

func petPhase(state string, planning, confirm, finished bool) string {
	if confirm {
		return "confirm"
	}
	switch state {
	case "working", "thinking", "tool_use", "reviewing":
		if planning {
			return "planning"
		}
	case "idle", "":
		if finished {
			return "finished"
		}
	}
	return state
}

func orbitIsMoving(phase string) bool {
	switch phase {
	case "working", "thinking", "tool_use", "reviewing", "planning", "confirm":
		return true
	}
	return false
}

func petGlyph(state string, planning, confirm, finished bool, frame int64) string {
	if orbitIsMoving(petPhase(state, planning, confirm, finished)) {
		return circlingGlyph[uint64(frame)%uint64(len(circlingGlyph))]
	}
	return restingGlyph
}

func petLabel(s hudState, phase string, short bool) string {
	switch phase {
	case "planning":
		return hudText(s.Lang, "Planning", "规划中")
	case "finished":
		check := "✓ "
		if s.ASCII {
			check = "+ "
		}
		return check + hudText(s.Lang, "Done", "完成")
	}
	label, _ := agentDisplay(s, short)
	return label
}

func renderPetSummary(s hudState, finished bool, deltaInput, deltaOutput *int64) string {
	line, _, _ := petSummaryLayout(s, finished, deltaInput, deltaOutput)
	return line
}

// The inclusive, 1-based cell positions cover only the drawn orbit. The live
// interface can use the same layout for painting and hit testing. A tiny pane
// with no room for the orbit receives an empty hit region (0, 0).
func petSummaryLayout(s hudState, finished bool, deltaInput, deltaOutput *int64) (line string, first, last int) {
	s.State = petActivity(s)
	width := hudContentWidth(s.Width)
	project := cleanLabel(s.Project)
	if project == "" {
		project = "agy"
	}
	phase := petPhase(s.State, s.Planning, s.Confirm, finished)
	glyph := petGlyph(s.State, s.Planning, s.Confirm, finished, s.Frame)
	glyphWidth := len(glyph) // all orbit frames are printable ASCII
	if width < glyphWidth {
		part := shortenLabel(project, width)
		return strings.Repeat(" ", width-columns(part)) + part, 0, 0
	}
	space := width - glyphWidth
	label := petLabel(s, phase, false)
	if columns(label)+3 > space {
		label = petLabel(s, phase, true)
	}
	if columns(label)+1 <= space {
		space -= columns(label) + 1
	} else {
		label = ""
	}
	// Keep the project identifiable before adding completion statistics. Any
	// unused columns can be returned to a longer project name afterwards.
	projectWidth := columns(project)
	if projectWidth > 16 {
		projectWidth = 16
	}
	if projectWidth >= space {
		projectWidth = space - 1
	}
	projectPart := ""
	if projectWidth > 0 {
		projectPart = shortenLabel(project, projectWidth)
		space -= columns(projectPart) + 1
	}
	stats := ""
	if phase == "finished" {
		count := tokenDisplay(s.Lang, deltaInput, deltaOutput)
		if deltaInput == nil && deltaOutput == nil {
			count = hudText(s.Lang, "turn tokens —", "本轮 token —")
		} else {
			count = "+" + count
		}
		quota := cleanLabel(s.QuotaValue)
		quotaLabel := cleanLabel(s.QuotaLabel)
		if quotaLabel == "" {
			quotaLabel = hudText(s.Lang, "Quota", "额度")
		}
		if quota == "" {
			quota = "—"
		}
		for _, field := range []string{count, quotaLabel + " " + quota} {
			if needed := 3 + columns(field); needed <= space {
				stats += " · " + field
				space -= needed
			}
		}
	}
	if projectPart != "" && projectPart != project {
		longer := shortenLabel(project, columns(projectPart)+space)
		space -= columns(longer) - columns(projectPart)
		projectPart = longer
	}
	prefix := strings.Repeat(" ", space)
	if projectPart != "" {
		prefix += projectPart + " "
	}
	first = columns(prefix) + 1
	last = first + glyphWidth - 1
	pet := glyph
	if label != "" {
		pet += " " + label
	}
	if s.Color {
		color := ""
		switch {
		case phase == "confirm":
			color = "\x1b[33m"
		case phase == "finished":
			color = "\x1b[32m"
		case phase == "error":
			color = "\x1b[31m"
		case orbitIsMoving(phase):
			color = "\x1b[36m"
		}
		if color != "" {
			pet = color + pet + "\x1b[0m"
		}
	}
	return prefix + pet + stats, first, last
}
