package deck

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

type helpState struct {
	scroll    int
	maxScroll int
}

type helpLine struct {
	key, text string
	heading   bool
}

var helpKeys = []helpLine{
	{heading: true, text: "Presenting"},
	{"→ Space Enter PgDn", "next step or slide", false},
	{"← Backspace PgUp", "previous step or slide", false},
	{"Home / End", "first / last slide", false},
	{"12 Enter", "jump to slide 12", false},
	{"G", "pick a slide by title", false},
	{"O", "overview grid", false},
	{"N", "speaker notes and timer", false},
	{"P / R", "pause / reset the timer", false},
	{"B or .", "blank the screen, any key returns", false},
	{"T or F8", "next theme while presenting", false},
	{"↑ ↓ / [ ]", "scroll the slide / the notes", false},
	{"Click / Right-click", "next / previous", false},
	{"Wheel", "scroll, then next / previous", false},
	{"Progress bar", "click to jump along the deck", false},
	{"Click \"more\"", "scroll a tall slide or notes by a page", false},
	{"? or H", "this help", false},
	{"Esc or Q", "back to Write", false},
}

var helpSyntax = []helpLine{
	{heading: true, text: "Writing slides"},
	{"---", "a line of dashes starts a new slide", false},
	{"<!-- pause -->", "reveal the rest step by step", false},
	{"<!-- notes: … -->", "speaker notes (or Notes: / ???)", false},
	{"<!-- layout: title -->", "section, split, grid, quote", false},
	{"<!-- align: center -->", "also left, right", false},
	{"<!-- bg: gradient -->", "a colour, two colours, or flag", false},
	{"<!-- band: top -->", "bottom, side, diagonal, banner", false},
	{"<!-- _bg: flag -->", "_ means this slide only", false},
	{"<!-- transition: zoom -->", "dissolve, hack… plus 800ms ease-in", false},
	{"<!-- build: items fade -->", "list items one step each", false},
	{":::", "on an empty line: slide elements", false},
	{heading: true, text: "Front matter"},
	{"deck:", "theme, align, footer, author,", false},
	{"", "date, bg, band (indented keys)", false},
	{"  style: zerocool", "the whole deck in hacker green", false},
}

func (v *presenter) openHelp() {
	v.back = v.mode
	v.mode = modeHelp
	v.help.scroll = 0
}

func (v *presenter) closeHelp() { v.mode = v.back }

func (v *presenter) helpKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "down":
		v.help.scroll = min(v.help.scroll+1, v.help.maxScroll)
	case "up":
		v.help.scroll = max(v.help.scroll-1, 0)
	case "pgdown":
		v.help.scroll = min(v.help.scroll+5, v.help.maxScroll)
	case "pgup":
		v.help.scroll = max(v.help.scroll-5, 0)
	default:
		v.closeHelp()
	}
	return true
}

func (v *presenter) helpMouse(e plugin.MouseEvent) bool {
	switch e.Action {
	case draw.MousePress:
		v.closeHelp()
	case draw.MouseWheel:
		v.help.scroll = min(max(v.help.scroll+e.WheelY, 0), v.help.maxScroll)
	default:
		return false
	}
	return true
}

func asciiKeys(key string) string {
	switch key {
	case "→ Space Enter PgDn":
		return "Right Space Enter PgDn"
	case "← Backspace PgUp":
		return "Left Backspace PgUp"
	case "↑ ↓ / [ ]":
		return "Up Down / [ ]"
	case "<!-- notes: … -->":
		return "<!-- notes: ... -->"
	}
	return key
}

func helpColumn(lines []helpLine, ascii bool) (keyWidth, textWidth int) {
	for _, l := range lines {
		key := l.key
		if ascii {
			key = asciiKeys(key)
		}
		keyWidth = max(keyWidth, draw.TextWidth(key))
		if !l.heading {
			textWidth = max(textWidth, draw.TextWidth(l.text))
		}
	}
	return keyWidth, textWidth
}

func (v *presenter) drawHelp(c draw.Canvas) {
	ascii := !slide.GlyphsFor(c.Icons()).Blocks
	columns := [][]helpLine{helpKeys, helpSyntax}
	leftKey, leftText := helpColumn(helpKeys, ascii)
	rightKey, rightText := helpColumn(helpSyntax, ascii)
	leftWidth, rightWidth := leftKey+2+leftText, rightKey+2+rightText
	wide := c.Width() >= leftWidth+rightWidth+12
	if !wide {
		columns = [][]helpLine{append(append([]helpLine{}, helpKeys...), append([]helpLine{{}}, helpSyntax...)...)}
		leftKey = max(leftKey, rightKey)
		leftWidth = leftKey + 2 + max(leftText, rightText)
	}
	contentWidth := leftWidth
	contentHeight := len(columns[0])
	if wide {
		contentWidth += 4 + rightWidth
		contentHeight = max(len(helpKeys), len(helpSyntax))
	}
	boxWidth := min(contentWidth+6, c.Width()-2)
	boxHeight := min(contentHeight+4, c.Height()-2)
	box := c.Bounds().Centered(boxWidth, boxHeight)
	dialog := c.Style(theme.Dialog)
	c.Fill(box, dialog)
	drawFrame(c, box, slide.GlyphsFor(c.Icons()), c.StyleOn(theme.DialogBorder, theme.Dialog))
	c.Text(box.X+2, box.Y, " Deck help ", c.StyleOn(theme.DialogTitle, theme.Dialog))
	visible := box.H - 3
	v.help.maxScroll = max(0, contentHeight-visible)
	v.help.scroll = min(v.help.scroll, v.help.maxScroll)
	inner := c.Sub(draw.Rect{X: box.X + 3, Y: box.Y + 1, W: box.W - 6, H: visible})
	v.drawHelpColumn(inner, 0, columns[0], leftKey, ascii)
	if wide {
		v.drawHelpColumn(inner, leftWidth+4, columns[1], rightKey, ascii)
	}
	hint := "Any key closes"
	if v.help.maxScroll > 0 {
		hint = "Up/Down scroll, any other key closes"
	}
	c.TextTruncated(box.X+3, box.Bottom()-2, box.W-6, hint, c.StyleOn(theme.TextMuted, theme.Dialog))
}

func (v *presenter) drawHelpColumn(c draw.Canvas, x int, lines []helpLine, keyWidth int, ascii bool) {
	text := c.StyleOn(theme.Text, theme.Dialog)
	key := c.StyleOn(theme.MenuShortcut, theme.Dialog).With(draw.Bold)
	heading := c.StyleOn(theme.DialogTitle, theme.Dialog).With(draw.Bold)
	for i, l := range lines {
		y := i - v.help.scroll
		if y < 0 || y >= c.Height() {
			continue
		}
		if l.heading {
			c.TextTruncated(x, y, c.Width()-x, l.text, heading)
			continue
		}
		label := l.key
		if ascii {
			label = asciiKeys(label)
		}
		c.Text(x, y, label, key)
		c.TextTruncated(x+keyWidth+2, y, c.Width()-x-keyWidth-2, l.text, text)
	}
}
