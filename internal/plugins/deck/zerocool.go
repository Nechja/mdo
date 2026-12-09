package deck

import (
	"math"
	"strings"
	"sync"
	"time"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/ui/draw"
)

const (
	lookZerocool  = "zerocool"
	cursorBlink   = 530 * time.Millisecond
	bootCharEvery = 9 * time.Millisecond
	bootHold      = 450 * time.Millisecond
)

var (
	zerocoolOnce  sync.Once
	zerocoolTheme *theme.Theme
)

func zerocool() *theme.Theme {
	zerocoolOnce.Do(func() {
		green, cyan, magenta := theme.RGB(0x39, 0xff, 0x88), theme.RGB(0x00, 0xe5, 0xff), theme.RGB(0xff, 0x2b, 0xd6)
		amber, violet, lime := theme.RGB(0xff, 0xc4, 0x3d), theme.RGB(0x9d, 0x6b, 0xff), theme.RGB(0xb6, 0xff, 0x3b)
		zerocoolTheme = theme.Build(theme.Spec{
			ID: "deck-zerocool", Name: "Zerocool", Family: "zerocool", Dark: true,
			Stripes:      []theme.Color{magenta, violet, cyan, green, lime},
			Accents:      []theme.Color{cyan, magenta, green, amber, violet, lime},
			Background:   theme.RGB(0x04, 0x06, 0x0b),
			Foreground:   theme.RGB(0xd2, 0xff, 0xe6),
			ExactAccents: true,
			Seeds: map[theme.Role]theme.Color{
				theme.MDHeading1: cyan, theme.MDHeading2: magenta, theme.MDHeading3: green,
				theme.MDLinkText: cyan, theme.MDListMarker: green, theme.MDOrderedMarker: green,
				theme.MDBold: theme.RGB(0xf2, 0xff, 0xf8), theme.MDInlineCode: green, theme.MDTag: magenta,
			},
		})
	})
	return zerocoolTheme
}

var bootLines = []string{
	"MDO/OS 95 boot loader rev 4.2",
	"memory check ........ 640K ok",
	"mounting /dev/slides  [ ok ]",
	"spoofing nothing, this is a slideshow",
	"handshake with projector ........ [ ok ]",
	"loading deck: %s",
	"> present --style zerocool",
}

type bootState struct {
	started time.Time
	done    bool
}

func (v *presenter) effects() bool {
	return v.look() == lookZerocool && !v.reducedMotion()
}

func (v *presenter) zerocoolPost(c draw.Canvas, st *docState, page *slide.Page, top int) {
	if !v.effects() || page == nil {
		return
	}
	w, h := c.Width(), c.Height()
	if s := v.p.parsedSlide(st, v.index, false); s != nil && (v.index == 0 || s.Layout == slide.LayoutTitle || s.Layout == slide.LayoutSection) && v.trans == nil {
		v.backdrop(c, w, h)
	}
	v.titleGlow(c, w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cell := c.Get(x, y)
			if cell.Width == 0 {
				continue
			}
			dx, dy := (float64(x)/float64(max(w-1, 1)))*2-1, (float64(y)/float64(max(h-1, 1)))*2-1
			edge := math.Max(0, math.Hypot(dx*0.9, dy)-0.75) / 0.6
			dim := min(0.38, edge*edge*0.38)
			if y%2 == 1 {
				dim += 0.1
			}
			if dim <= 0 {
				continue
			}
			black := draw.RGB(0, 0, 0)
			cell.Style.BG = cell.Style.BG.Mix(black, dim)
			cell.Style.FG = cell.Style.FG.Mix(black, dim*0.45)
			c.Set(x, y, cell.Text, int(cell.Width), cell.Style)
		}
	}
	v.animate()
}

func blockGlyph(text string) bool {
	return strings.ContainsAny(text, "█▀▄▌▐")
}

func (v *presenter) titleRows(c draw.Canvas, w, h int) (first, last, right int, ok bool) {
	first, last = -1, -1
	limit := max(1, h*2/3)
	for y := 0; y < limit; y++ {
		count, leftmost, rightmost := 0, -1, -1
		for x := 0; x < w; x++ {
			cell := c.Get(x, y)
			if blockGlyph(cell.Text) && colorGap(cell.Style.FG, cell.Style.BG) > 120 {
				count++
				rightmost = x
				if leftmost < 0 {
					leftmost = x
				}
			}
		}
		gapped := count < rightmost-leftmost+1
		if count >= 6 && gapped {
			if first < 0 {
				first = y
			}
			last, right = y, max(right, rightmost)
		} else if first >= 0 {
			break
		}
	}
	return first, last, right, first >= 0
}

func (v *presenter) titleGlow(c draw.Canvas, w, h int) {
	first, last, right, ok := v.titleRows(c, w, h)
	if !ok {
		return
	}
	tick := time.Now().UnixMilli() / int64(idleFrame/time.Millisecond)
	flicker := 0.04 + 0.08*hash3(uint64(tick), 1, 2, 3)
	if hash3(uint64(tick), 4, 5, 6) < 0.06 {
		flicker = 0.22
	}
	var color draw.Color
	for y := first; y <= last; y++ {
		for x := 0; x <= right; x++ {
			cell := c.Get(x, y)
			if !blockGlyph(cell.Text) {
				continue
			}
			if !color.Set {
				color = cell.Style.FG
			}
			cell.Style.FG = cell.Style.FG.Mix(cell.Style.BG, flicker)
			c.Set(x, y, cell.Text, int(cell.Width), cell.Style)
		}
	}
	if (time.Now().UnixMilli()/int64(cursorBlink/time.Millisecond))%2 == 0 {
		x := right + 2
		for y := first; y <= last && x+1 < w; y++ {
			cell := c.Get(x, y)
			c.Set(x, y, "█", 1, draw.Style{FG: color, BG: cell.Style.BG})
			c.Set(x+1, y, "█", 1, draw.Style{FG: color, BG: cell.Style.BG})
		}
	}
}

func (v *presenter) backdrop(c draw.Canvas, w, h int) {
	horizon := h * 3 / 5
	cx := float64(w) / 2
	grid := draw.FromThemeColor(theme.RGB(0xff, 0x2b, 0xd6))
	city := draw.RGB(0x10, 0x14, 0x2a)
	lit := []draw.Color{draw.RGB(0x00, 0xe5, 0xff), draw.RGB(0xff, 0xc4, 0x3d), draw.RGB(0x39, 0xff, 0x88)}
	empty := func(x, y int) (draw.Cell, bool) {
		cell := c.Get(x, y)
		if cell.Width != 1 {
			return cell, false
		}
		return cell, cell.Text == " " || cell.Text == "" || cell.Text == "▀" && colorGap(cell.Style.FG, cell.Style.BG) < 60
	}
	for x := 0; x < w; x++ {
		lot := x / 4
		height := int(hash3(uint64(lot), 77, 1, 9) * float64(h) * 0.28)
		if hash3(uint64(lot), 78, 1, 9) < 0.25 {
			height /= 3
		}
		for y := horizon - height; y < horizon; y++ {
			cell, ok := empty(x, y)
			if !ok || y < 0 {
				continue
			}
			bg := cell.Style.BG.Mix(city, 0.85)
			text, fg := " ", bg
			if x%4 != 3 && y%2 == 0 && hash3(uint64(x), uint64(y), 5, 9) < 0.18 {
				text, fg = "▪", lit[int(hash3(uint64(x), uint64(y), 6, 9)*3)%3].Mix(bg, 0.35)
			}
			c.Set(x, y, text, 1, draw.Style{FG: fg, BG: bg})
		}
	}
	depth := float64(h - horizon)
	put := func(x, y int, text string, z float64) {
		if x < 0 || x >= w {
			return
		}
		cell, ok := empty(x, y)
		if !ok {
			return
		}
		c.Set(x, y, text, 1, draw.Style{FG: grid.Mix(cell.Style.BG, 0.8-0.6*z), BG: cell.Style.BG})
	}
	for k := 0; k < 7; k++ {
		y := horizon + int(math.Round(depth*math.Pow(float64(k)/6, 1.8)))
		if y >= h {
			continue
		}
		z := float64(y-horizon) / max(depth, 1)
		for x := 0; x < w; x++ {
			put(x, y, "─", z)
		}
	}
	spacing := float64(w) / 9
	for k := -12; k <= 12; k++ {
		slope := float64(k) * spacing * 1.6 / max(depth, 1)
		if math.Abs(slope) > 2.6 {
			continue
		}
		text := "│"
		switch {
		case slope > 0.4:
			text = "╲"
		case slope < -0.4:
			text = "╱"
		}
		for y := horizon + 1; y < h; y++ {
			z := float64(y-horizon) / max(depth, 1)
			x := int(math.Round(cx + slope*float64(y-horizon)))
			put(x, y, text, z)
		}
	}
}

func (v *presenter) bootActive(st *docState) bool {
	if v.boot.done || !v.effects() || v.index != 0 {
		v.boot.done = true
		return false
	}
	if v.boot.started.IsZero() {
		v.boot.started = time.Now()
	}
	if time.Since(v.boot.started) > v.bootLength(st) {
		v.boot.done = true
		return false
	}
	return true
}

func (v *presenter) bootText(st *docState) []string {
	title := strings.TrimSpace(st.meta.Title)
	if title == "" {
		title = "untitled.md"
	}
	out := make([]string, len(bootLines))
	for i, l := range bootLines {
		out[i] = strings.Replace(l, "%s", title, 1)
	}
	return out
}

func (v *presenter) bootLength(st *docState) time.Duration {
	n := 0
	for _, l := range v.bootText(st) {
		n += len([]rune(l))
	}
	return time.Duration(n)*bootCharEvery + bootHold
}

func (v *presenter) drawBoot(c draw.Canvas, st *docState) {
	v.animate()
	bg := draw.RGB(0x02, 0x03, 0x06)
	c.Clear(draw.Style{BG: bg})
	green := draw.RGB(0x39, 0xff, 0x88)
	typed := int(time.Since(v.boot.started) / bootCharEvery)
	y := max(1, c.Height()/2-len(bootLines))
	x := max(2, c.Width()/2-24)
	for i, line := range v.bootText(st) {
		runes := []rune(line)
		shown := min(len(runes), typed)
		typed -= shown
		style := draw.Style{FG: green.Mix(bg, 0.35), BG: bg}
		if strings.HasPrefix(line, ">") || i == len(bootLines)-1 {
			style.FG = green
		}
		c.TextTruncated(x, y+i*2, c.Width()-x-1, string(runes[:shown]), style)
		if shown < len(runes) {
			if (time.Now().UnixMilli()/120)%2 == 0 {
				c.Set(x+shown, y+i*2, "█", 1, draw.Style{FG: green, BG: bg})
			}
			break
		}
	}
	for yy := 1; yy < c.Height(); yy += 2 {
		c.Restyle(draw.Rect{Y: yy, W: c.Width(), H: 1}, func(s draw.Style) draw.Style {
			s.BG = s.BG.Mix(draw.RGB(0, 0, 0), 0.3)
			s.FG = s.FG.Mix(draw.RGB(0, 0, 0), 0.15)
			return s
		})
	}
}
