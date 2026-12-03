package main

import "strings"

// agy lays these lines out inside its own status area. Only the preview
// animates the cursor itself; a status callback emits ordinary text and SGR.
func renderTerminalPet(s hudState, finished, full bool) string {
	s.State = petActivity(s)
	width := hudContentWidth(s.Width)
	if width < orbitSpriteWidth {
		if full {
			return renderStatus(s)
		}
		return renderPetSummary(s, finished, s.TurnInput, s.TurnOutput)
	}
	project := cleanLabel(s.Project)
	if project == "" {
		project = "agy"
	}
	phase := petPhase(s.State, s.Planning, s.Confirm, finished)
	info := []string{project, petLabel(s, phase, false)}
	if phase == "finished" {
		count := func(n *int64) string {
			if n == nil || *n < 0 {
				return "—"
			}
			return compactNumber(uint64(*n))
		}
		info = append(info, hudText(s.Lang, "Turn in/out ", "本轮输入/输出 ")+count(s.TurnInput)+" / "+count(s.TurnOutput))
		if s.QuotaValue != "" {
			info = append(info, cleanLabel(strings.TrimSpace(s.QuotaLabel+" "+s.QuotaValue)))
		}
	}
	rows := terminalOrbit(s)
	space := width - orbitSpriteWidth
	// On phone-sized screens, give the text a separate row when it would
	// otherwise be hidden behind the orbit.
	if space < 12 {
		for i := range rows {
			rows[i] = strings.Repeat(" ", space) + rows[i]
		}
		for _, field := range info {
			rows = append(rows, rightAlignPetLabel(field, width))
		}
	} else {
		start := len(rows) - len(info)
		for i := range rows {
			label := ""
			if i >= start {
				label = info[i-start]
			}
			rows[i] = rightAlignPetLabel(label, space-2) + "  " + rows[i]
		}
	}
	if full {
		rows = append(rows, renderStatus(s))
	}
	return strings.Join(rows, "\n")
}

func rightAlignPetLabel(label string, width int) string {
	label = shortenLabel(label, width)
	return strings.Repeat(" ", width-columns(label)) + label
}
