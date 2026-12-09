package code

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	peekMinHeight = 8
	peekMaxWidth  = 110
	peekLead      = 2
	peekScanLines = 2000
)

type peekView struct {
	p      *Plugin
	q      symbolQuery
	c      cc.Candidate
	lines  []string
	top    int
	height int
	handle plugin.OverlayHandle
}

func (p *Plugin) peek(q symbolQuery, c cc.Candidate) {
	lines := p.fileLines(c.Path)
	if len(lines) == 0 {
		p.h.SetStatusMessage("Cannot read " + p.rel(c.Path))
		return
	}
	v := &peekView{p: p, q: q, c: c, lines: lines, top: max(0, c.Pos.Line-peekLead)}
	sw, sh := p.h.ScreenSize()
	w := min(peekMaxWidth, max(20, sw-4))
	h := min(peekHeightFor(lines, c.Pos.Line), max(4, sh*2/3))
	v.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: v, Title: p.rel(c.Path) + ":" + strconv.Itoa(c.Pos.Line+1) + " — Enter opens · Esc closes",
		Width: w, Height: h, Anchor: plugin.AnchorCursor, DismissOutside: true,
	})
}

func peekHeightFor(lines []string, at int) int {
	at = min(max(at, 0), len(lines))
	end := min(len(lines), at+peekScanLines)
	span := 0
	for _, f := range cc.IndentFolds(lines[at:end], 4) {
		if f.Start == 0 {
			span = f.End
			break
		}
	}
	return max(peekMinHeight, span+1+peekLead+1)
}

func (v *peekView) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	v.height = h
	v.top = max(0, min(v.top, len(v.lines)-h))
	surface := c.Style(theme.EditorBG)
	c.Clear(surface)
	numW := len(strconv.Itoa(min(len(v.lines), v.top+h)))
	for y := 0; y < h && v.top+y < len(v.lines); y++ {
		i := v.top + y
		st := c.Style(theme.Text)
		num := c.Style(theme.LineNumber)
		if i == v.c.Pos.Line {
			band := c.Style(theme.CurrentLine)
			c.Fill(draw.Rect{Y: y, W: w, H: 1}, band)
			st, num = st.WithBG(band.BG), c.Style(theme.LineNumberActive).WithBG(band.BG)
		}
		c.TextRight(numW, y, strconv.Itoa(i+1), num)
		var ranges [][2]int
		if i == v.c.Pos.Line {
			ranges = [][2]int{{v.c.Pos.Col, v.c.Pos.Col + len(v.q.name)}}
		}
		text, shifted := expandTabs(v.lines[i], ranges)
		drawRanges(c, numW+2, y, w-numW-2, text, shifted, st, c.Style(theme.FindMatch).Over(st))
	}
	c.OnMouse(draw.Rect{W: w, H: h}, func(e draw.MouseEvent) {
		switch e.Action {
		case draw.MouseWheel:
			v.scroll(3 * e.WheelY)
		case draw.MousePress:
			if e.Button == draw.ButtonLeft && e.Clicks >= 2 {
				v.open()
			}
		}
	})
}

func (v *peekView) scroll(delta int) {
	v.top = max(0, min(v.top+delta, len(v.lines)-max(1, v.height)))
}

func (v *peekView) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "up":
		v.scroll(-1)
	case "down":
		v.scroll(1)
	case "pgup":
		v.scroll(-max(1, v.height-1))
	case "pgdown":
		v.scroll(max(1, v.height-1))
	case "enter", "f12":
		v.open()
	default:
		return false
	}
	return true
}

func (v *peekView) HandleMouse(plugin.MouseEvent) bool { return false }

func (v *peekView) open() {
	v.handle.Close()
	end := v.c.Pos
	if line := lineAt(v.lines, v.c.Pos.Line); v.c.Pos.Col <= len(line) && strings.HasPrefix(line[v.c.Pos.Col:], v.q.name) {
		end.Col += len(v.q.name)
	}
	v.p.jump(v.c.Path, buffer.Range{Start: v.c.Pos, End: end}, landOnName)
}
