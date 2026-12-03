package main

import (
	"fmt"
	"os"
	"strings"
)

const orbitSpriteWidth = 18

// Two square pixels fit in each terminal cell. Dots leave the terminal's
// background visible around the planet and between the strokes of the ring.
type orbitPixels [8]string

// The planet carries a terminal prompt. The back half of the ring is darker
// and passes behind the planet, the front half crosses over it.
var restingOrbit = orbitPixels{
	".......pppo.......",
	"......pppooobbbbbb",
	".....ppiooooo....t",
	"...bbpooioooo...tt",
	".bb..ooioiiss.ttt.",
	"bb...ooooostttt...",
	"tt....tttttt......",
	".ttttttssss.......",
}

// While agy works, a satellite circles the ring: left, front, right, back.
var circlingOrbit = [...]orbitPixels{
	{
		".......pppo.......",
		"......pppooobbbbbb",
		".....ppiooooo....t",
		"...bbpooioooo...tt",
		".bb..ooioiiss.ttt.",
		"bb...ooooostttt...",
		"cc....tttttt......",
		".ttttttssss.......",
	}, {
		".......pppo.......",
		"......pppooobbbbbb",
		".....ppiooooo....t",
		"...bbpooioooo...tt",
		".bb..ooioiiss.ttt.",
		"bb...ooooostttt...",
		"tt....ttcctt......",
		".ttttttssss.......",
	}, {
		".......pppo.......",
		"......pppooobbbbbb",
		".....ppiooooo...cc",
		"...bbpooioooo...tt",
		".bb..ooioiiss.ttt.",
		"bb...ooooostttt...",
		"tt....tttttt......",
		".ttttttssss.......",
	}, {
		".......pppo.......",
		"......pppoooccbbbb",
		".....ppiooooo....t",
		"...bbpooioooo...tt",
		".bb..ooioiiss.ttt.",
		"bb...ooooostttt...",
		"tt....tttttt......",
		".ttttttssss.......",
	},
}

var restingOutline = [4]string{
	`       .--.`,
	`  .---( >_ )----.`,
	` (     '--'     )`,
	`  '------------'`,
}

var circlingOutline = [...][4]string{
	{`       .--.`, `  .---( >_ )----.`, ` o     '--'     )`, `  '------------'`},
	{`       .--.`, `  .---( >_ )----.`, ` (     '--'     )`, `  '-----o------'`},
	{`       .--.`, `  .---( >_ )----.`, ` (     '--'     o`, `  '------------'`},
	{`       .--.  o`, `  .---( >_ )----.`, ` (     '--'     )`, `  '------------'`},
}

// Each color has a second choice from the xterm palette for terminals that
// advertise 256 colors (including Apple Terminal).
var orbitColors = map[byte]struct {
	rgb   uint32
	xterm int
}{
	'i': {0x342936, 236}, // prompt carved into the planet
	'o': {0xe8a05e, 215}, // planet
	's': {0xb76c49, 131}, // planet shadow
	'p': {0xf4c08a, 222}, // planet highlight
	'c': {0xffdaa1, 223}, // satellite
	't': {0x619d9a, 73},  // front of the ring
	'b': {0x395b65, 23},  // back of the ring
}

type spriteColorMode int

const (
	spriteOutline spriteColorMode = iota
	spriteANSI256
	spriteTrueColor
	spriteTmux
)

func terminalSpriteMode() spriteColorMode {
	term := strings.ToLower(os.Getenv("TERM"))
	// A Linux console or a VT emulation may inherit COLORTERM or WT_SESSION
	// from a different terminal. Respect the explicitly limited terminal.
	switch term {
	case "dumb", "unknown", "ansi", "linux", "xterm-color", "cons25", "wsvt25":
		return spriteOutline
	}
	if strings.HasPrefix(term, "vt") || strings.HasSuffix(term, "-16color") || strings.HasSuffix(term, "-8color") {
		return spriteOutline
	}
	colorTerm := strings.ToLower(os.Getenv("COLORTERM"))
	if colorTerm == "truecolor" || colorTerm == "24bit" || strings.Contains(term, "-direct") || os.Getenv("WT_SESSION") != "" {
		return spriteTrueColor
	}
	if strings.Contains(term, "256color") || os.Getenv("TERM_PROGRAM") == "Apple_Terminal" {
		return spriteANSI256
	}
	return spriteOutline
}

func terminalOrbit(s hudState) []string { return drawOrbit(s, terminalSpriteMode()) }

func tmuxOrbit(s hudState) []string {
	if terminalSpriteMode() == spriteOutline {
		return drawOrbit(s, spriteOutline)
	}
	return drawOrbit(s, spriteTmux)
}

func drawOrbit(s hudState, mode spriteColorMode) []string {
	pixels, outline := restingOrbit, restingOutline
	if petBusy(s) {
		f := uint64(s.Frame) % uint64(len(circlingOrbit))
		pixels, outline = circlingOrbit[f], circlingOutline[f]
	}
	lines := make([]string, len(outline))
	for y := range lines {
		if s.ASCII || !s.Color || mode == spriteOutline {
			lines[y] = outline[y] + strings.Repeat(" ", orbitSpriteWidth-len(outline[y]))
		} else {
			lines[y] = drawPixelRow(pixels[2*y], pixels[2*y+1], mode)
		}
	}
	return lines
}

func drawPixelRow(upper, lower string, mode spriteColorMode) string {
	var b strings.Builder
	var oldFG, oldBG byte
	for x := 0; x < orbitSpriteWidth; x++ {
		fg, bg, half := upper[x], lower[x], '▀'
		if fg == '.' {
			fg, bg, half = bg, '.', '▄'
			if fg == '.' {
				half = ' '
			}
		}
		if fg != oldFG || bg != oldBG {
			if mode == spriteTmux {
				fmt.Fprintf(&b, "#[fg=%s,bg=%s]", spriteTmuxColor(fg), spriteTmuxColor(bg))
			} else {
				fmt.Fprintf(&b, "\x1b[%s;%sm", spriteSGR(fg, 38, mode), spriteSGR(bg, 48, mode))
			}
			oldFG, oldBG = fg, bg
		}
		b.WriteRune(half)
	}
	if mode == spriteTmux {
		b.WriteString("#[fg=default,bg=default]")
	} else {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

func spriteTmuxColor(pixel byte) string {
	if pixel == '.' {
		return "default"
	}
	return fmt.Sprintf("#%06x", orbitColors[pixel].rgb)
}

func spriteSGR(pixel byte, base int, mode spriteColorMode) string {
	if pixel == '.' {
		return fmt.Sprint(base + 1) // 39 or 49 restores the terminal default
	}
	color := orbitColors[pixel]
	if mode == spriteANSI256 {
		return fmt.Sprintf("%d;5;%d", base, color.xterm)
	}
	rgb := color.rgb
	return fmt.Sprintf("%d;2;%d;%d;%d", base, rgb>>16, rgb>>8&255, rgb&255)
}
