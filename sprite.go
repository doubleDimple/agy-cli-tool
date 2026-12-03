package main

import (
	"fmt"
	"os"
	"strings"
)

const terminalCatWidth = 18

// Two square pixels fit in each terminal cell. Dots leave the terminal's
// background visible around the ears, under the paws and around the cushion.
type catPixels [8]string

var sleepingTabby = catPixels{
	"..........o....o..",
	".....iii..op..opo.",
	"...iososooooosoooi",
	"..iossoooooosoosoo",
	"..ioooioosoiicciic",
	".tioiosccoooocpcci",
	"ttttoooccccttttttb",
	"..bbttttttttttbb..",
}

// The near paws are orange, the far paws russet. The head drops as the
// front paws land, then lifts as the hind legs push off.
var gallopingTabby = [...]catPixels{
	{
		"..........o....o..",
		"c.........op..opo.",
		"oc...isssoooosoooi",
		".oo.ioossotoicoico",
		"..oiooooottocpccci",
		"....ooocctccicooci",
		".ooooss....ss.oooc",
		"cc..cc......cc....",
	}, {
		"..c...............",
		".oo.......o....o..",
		".o........op..opo.",
		"..o..isssoooosoooi",
		"...oioossotoicoico",
		"...iooooottocpccci",
		"....soocctccicooci",
		"....cccc.cc...cc..",
	}, {
		"...c......o....o..",
		"..oo......op..opo.",
		".oo..isssoooosoooi",
		".o..ioossotoicoico",
		"..oiooooottocpccci",
		"....soooctccicooci",
		".......ooo.soo....",
		".........cc.cc....",
	}, {
		"..................",
		"..........o....o..",
		"c.........op..opo.",
		"oo...isssoooosoooi",
		".oooioossotoicoico",
		"...iooooottocpccci",
		"....ooocctccicooi.",
		"..cccc.......ccccc",
	},
}

var sleepingOutline = [4]string{
	`        /\_/\`,
	`   .---( -.- )`,
	`  (_____)u_u_)`,
	`  \__________/`,
}

var gallopingOutline = [...][4]string{
	{`         /\_/\`, ` ~\_____( o.o )`, `  /  __  '-^-'`, `_/ _/  \_\  \__`},
	{`  _`, ` / \_____ /\_/\`, ` \_/  __ ( o.o )`, `   /_/  \_\_^-/'`},
	{`  __     /\_/\`, ` /  \___( o.o )`, ` \__/  _ '-^-'`, `    \_\ \_\`},
	{``, `         /\_/\`, ` ~\_____( o.o )`, `_/__/  \__^-\__`},
}

// Keep the original tabby's colors, with a second choice from the xterm
// palette for terminals that advertise 256 colors (including Apple Terminal).
var tabbyColors = map[byte]struct {
	rgb   uint32
	xterm int
}{
	'i': {0x342936, 236}, // outline
	'o': {0xe8a05e, 215}, // orange fur
	's': {0xb76c49, 131}, // tabby stripe
	'c': {0xffdaa1, 223}, // muzzle, belly and paws
	'p': {0xefaa92, 216}, // inner ear and nose
	't': {0x619d9a, 73},  // bandana and cushion
	'b': {0x395b65, 23},  // cushion shadow
}

type catColorMode int

const (
	catOutline catColorMode = iota
	catANSI256
	catTrueColor
	catTmux
)

func terminalCatMode() catColorMode {
	term := strings.ToLower(os.Getenv("TERM"))
	// A Linux console or a VT emulation may inherit COLORTERM or WT_SESSION
	// from a different terminal. Respect the explicitly limited terminal.
	switch term {
	case "dumb", "unknown", "ansi", "linux", "xterm-color", "cons25", "wsvt25":
		return catOutline
	}
	if strings.HasPrefix(term, "vt") || strings.HasSuffix(term, "-16color") || strings.HasSuffix(term, "-8color") {
		return catOutline
	}
	colorTerm := strings.ToLower(os.Getenv("COLORTERM"))
	if colorTerm == "truecolor" || colorTerm == "24bit" || strings.Contains(term, "-direct") || os.Getenv("WT_SESSION") != "" {
		return catTrueColor
	}
	if strings.Contains(term, "256color") || os.Getenv("TERM_PROGRAM") == "Apple_Terminal" {
		return catANSI256
	}
	return catOutline
}

func terminalCat(s hudState) []string { return drawCat(s, terminalCatMode()) }

func tmuxCat(s hudState) []string {
	if terminalCatMode() == catOutline {
		return drawCat(s, catOutline)
	}
	return drawCat(s, catTmux)
}

func drawCat(s hudState, mode catColorMode) []string {
	pixels, outline := sleepingTabby, sleepingOutline
	if petBusy(s) {
		f := uint64(s.Frame) % uint64(len(gallopingTabby))
		pixels, outline = gallopingTabby[f], gallopingOutline[f]
	}
	lines := make([]string, len(outline))
	for y := range lines {
		if s.ASCII || !s.Color || mode == catOutline {
			lines[y] = outline[y] + strings.Repeat(" ", terminalCatWidth-len(outline[y]))
		} else {
			lines[y] = drawPixelRow(pixels[2*y], pixels[2*y+1], mode)
		}
	}
	return lines
}

func drawPixelRow(upper, lower string, mode catColorMode) string {
	var b strings.Builder
	var oldFG, oldBG byte
	for x := 0; x < terminalCatWidth; x++ {
		fg, bg, half := upper[x], lower[x], '▀'
		if fg == '.' {
			fg, bg, half = bg, '.', '▄'
			if fg == '.' {
				half = ' '
			}
		}
		if fg != oldFG || bg != oldBG {
			if mode == catTmux {
				fmt.Fprintf(&b, "#[fg=%s,bg=%s]", catTmuxColor(fg), catTmuxColor(bg))
			} else {
				fmt.Fprintf(&b, "\x1b[%s;%sm", catSGR(fg, 38, mode), catSGR(bg, 48, mode))
			}
			oldFG, oldBG = fg, bg
		}
		b.WriteRune(half)
	}
	if mode == catTmux {
		b.WriteString("#[fg=default,bg=default]")
	} else {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

func catTmuxColor(pixel byte) string {
	if pixel == '.' {
		return "default"
	}
	return fmt.Sprintf("#%06x", tabbyColors[pixel].rgb)
}

func catSGR(pixel byte, base int, mode catColorMode) string {
	if pixel == '.' {
		return fmt.Sprint(base + 1) // 39 or 49 restores the terminal default
	}
	color := tabbyColors[pixel]
	if mode == catANSI256 {
		return fmt.Sprintf("%d;5;%d", base, color.xterm)
	}
	rgb := color.rgb
	return fmt.Sprintf("%d;2;%d;%d;%d", base, rgb>>16, rgb>>8&255, rgb&255)
}
