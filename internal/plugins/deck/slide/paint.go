package slide

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/theme"
)

type Band uint16

const (
	BandTop Band = 1 << iota
	BandBottom
	BandLeft
	BandRight
	BandSide
	BandDiagonal
	BandBanner
)

type Palette struct {
	Paper      []theme.Color
	Flag       bool
	Ink        theme.Color
	Custom     bool
	Mono       bool
	Center     bool
	Bands      Band
	BandColors []theme.Color
	bandPicked bool
	th         *theme.Theme
}

func ResolveColor(th *theme.Theme, name string) (theme.Color, bool) {
	v := strings.ToLower(strings.TrimSpace(name))
	if strings.HasPrefix(v, "#") {
		if !ColorSyntax(v) {
			return theme.Color{}, false
		}
		if len(v) == 4 {
			v = "#" + strings.Repeat(v[1:2], 2) + strings.Repeat(v[2:3], 2) + strings.Repeat(v[3:4], 2)
		}
		c, err := theme.Hex(v)
		return c, err == nil
	}
	for _, prefix := range []string{"stripe-", "accent-"} {
		rest, ok := strings.CutPrefix(v, prefix)
		if !ok {
			continue
		}
		n, err := strconv.Atoi(rest)
		if err != nil || n < 1 || n > 12 {
			return theme.Color{}, false
		}
		if prefix == "accent-" {
			return th.Accent(n - 1), true
		}
		stripes := th.Stripes()
		if len(stripes) == 0 {
			return th.Accent(n - 1), true
		}
		return stripes[(n-1)%len(stripes)], true
	}
	fg := func(r theme.Role) theme.Color { return th.On(r, theme.EditorBG).FG }
	switch v {
	case "accent":
		return th.Accent(0), true
	case "paper", "bg", "background":
		return th.Style(theme.EditorBG).BG, true
	case "ink", "fg", "text", "foreground":
		return fg(theme.Text), true
	case "muted":
		return fg(theme.TextMuted), true
	case "heading", "heading-1", "h1":
		return fg(theme.MDHeading1), true
	case "heading-2", "h2":
		return fg(theme.MDHeading2), true
	case "heading-3", "h3":
		return fg(theme.MDHeading3), true
	case "link":
		return fg(theme.MDLinkText), true
	case "code":
		if c := th.Style(theme.MDCodeBlock).BG; c.IsSet() {
			return c, true
		}
		return th.Style(theme.EditorBG).BG.Mix(fg(theme.Text), 0.08), true
	case "info", "note":
		return fg(theme.GutterInfo), true
	case "success", "tip":
		return fg(theme.MDTaskChecked), true
	case "important":
		return fg(theme.MDHeading2), true
	case "warning":
		return fg(theme.GutterWarning), true
	case "danger", "error", "caution":
		return fg(theme.GutterError), true
	case "highlight":
		return th.Style(theme.MDHighlight).BG, true
	case "black":
		return theme.RGB(0, 0, 0), true
	case "white":
		return theme.RGB(255, 255, 255), true
	}
	return theme.Color{}, false
}

func paperOf(th *theme.Theme) theme.Color { return th.Style(theme.EditorBG).BG }

func inkOf(th *theme.Theme) theme.Color { return th.On(theme.Text, theme.EditorBG).FG }

func Resolve(th *theme.Theme, st Style) Palette {
	p := Palette{th: th, Paper: []theme.Color{paperOf(th)}, Ink: inkOf(th)}
	for _, class := range st.Classes() {
		switch class {
		case "invert":
			p.Paper, p.Ink, p.Custom = []theme.Color{inkOf(th)}, paperOf(th), true
		case "spotlight":
			p.Paper, p.Custom, p.Mono, p.Center = []theme.Color{th.On(theme.MDHeading1, theme.EditorBG).FG}, true, true, true
		case "lead":
			p.Center = true
		}
	}
	painted := false
	if bg := strings.TrimSpace(st.Value(KeyBackground)); bg != "" {
		if stops, flag, ok := backgroundStops(th, bg); ok {
			p.Paper, p.Flag, p.Custom, painted = stops, flag, true, true
		}
	}
	if painted && st.HasClass("invert") {
		base := p.Base()
		p.Paper, p.Flag = []theme.Color{bestInk(p.Paper, inkOf(th), paperOf(th))}, false
		p.Ink = bestInk(p.Paper, base, inkOf(th), paperOf(th))
	} else if p.Custom {
		p.Ink = bestInk(p.Paper, inkOf(th), paperOf(th))
		if p.Mono {
			p.Ink = bestInk(p.Paper, theme.RGB(255, 255, 255), theme.RGB(0x10, 0x10, 0x14), inkOf(th), paperOf(th))
		}
	}
	if c, ok := ResolveColor(th, st.Value(KeyColor)); ok && strings.TrimSpace(st.Value(KeyColor)) != "" {
		p.Ink, p.Custom = c.WithContrast(4.5, p.Paper...), true
	}
	p.Bands, p.BandColors, p.bandPicked = bandsOf(th, st.Value(KeyBand))
	return p
}

func backgroundStops(th *theme.Theme, spec string) ([]theme.Color, bool, bool) {
	ws := words(spec)
	paper := paperOf(th)
	if len(ws) == 1 && (ws[0] == "gradient" || ws[0] == "flag") {
		stripes := th.Stripes()
		if len(stripes) == 0 {
			stripes = th.Accents()
		}
		if ws[0] == "gradient" {
			return []theme.Color{stripes[0].Mix(paper, 0.55), stripes[len(stripes)-1].Mix(paper, 0.55)}, false, true
		}
		stops := make([]theme.Color, len(stripes))
		for i, c := range stripes {
			stops[i] = c.Mix(paper, 0.4)
		}
		return stops, true, true
	}
	var stops []theme.Color
	for _, w := range ws {
		c, ok := ResolveColor(th, w)
		if !ok {
			return nil, false, false
		}
		stops = append(stops, c)
	}
	return stops, false, len(stops) > 0
}

func bestInk(paper []theme.Color, candidates ...theme.Color) theme.Color {
	best, score := candidates[0], -1.0
	for _, c := range candidates {
		worst := 99.0
		for _, p := range paper {
			worst = min(worst, theme.Contrast(c, p))
		}
		if worst > score+0.01 {
			best, score = c, worst
		}
	}
	return best.WithContrast(4.5, paper...)
}

func bandsOf(th *theme.Theme, spec string) (Band, []theme.Color, bool) {
	var bands Band
	var colors []theme.Color
	for _, w := range words(spec) {
		switch w {
		case "top":
			bands |= BandTop
		case "bottom":
			bands |= BandBottom
		case "frame":
			bands |= BandTop | BandBottom
		case "left":
			bands |= BandLeft
		case "right":
			bands |= BandRight
		case "side":
			bands |= BandSide
		case "diagonal":
			bands |= BandDiagonal
		case "banner":
			bands |= BandBanner
		case "none":
			bands, colors = 0, nil
		default:
			if c, ok := ResolveColor(th, w); ok {
				colors = append(colors, c)
			}
		}
	}
	picked := len(colors) > 0
	if !picked {
		colors = th.Stripes()
		if len(colors) == 0 {
			colors = th.Accents()
		}
	}
	return bands, colors, picked
}

func (p Palette) Base() theme.Color { return p.At(0.5) }

func (p Palette) Banner() Palette {
	c := p.Role(theme.MDHeading1)
	if p.bandPicked {
		c = p.BandColors[0]
	}
	b := Palette{th: p.th, Paper: []theme.Color{c}, Custom: true, Mono: true}
	b.Ink = bestInk(b.Paper, theme.RGB(255, 255, 255), theme.RGB(0x10, 0x10, 0x14), paperOf(p.th), inkOf(p.th))
	return b
}

func (p Palette) At(t float64) theme.Color {
	n := len(p.Paper)
	switch {
	case n == 0:
		return theme.Color{}
	case n == 1:
		return p.Paper[0]
	}
	t = min(max(t, 0), 1)
	if p.Flag {
		return p.Paper[min(int(t*float64(n)), n-1)]
	}
	pos := t * float64(n-1)
	i := min(int(pos), n-2)
	return p.Paper[i].Mix(p.Paper[i+1], pos-float64(i))
}

func (p Palette) Fit(c theme.Color, target float64) theme.Color {
	if !p.Custom {
		return c
	}
	if p.Mono {
		return p.Ink
	}
	return c.WithContrast(target, p.Paper...)
}

func (p Palette) Muted() theme.Color {
	if !p.Custom {
		return p.th.On(theme.TextMuted, theme.EditorBG).FG
	}
	return p.Ink.Mix(p.Base(), 0.3).WithContrast(3.2, p.Paper...)
}

func (p Palette) Role(r theme.Role) theme.Color {
	if r == theme.TextMuted {
		return p.Muted()
	}
	if r == theme.Text {
		return p.Ink
	}
	target := 4.5
	switch r {
	case theme.MDHeading1, theme.MDHeading2, theme.MDHeading3:
		if p.Flipped() {
			break
		}
		target = 3
	case theme.MDHeadingMarker, theme.MDListMarker,
		theme.MDOrderedMarker, theme.MDBlockquoteMarker, theme.MDHorizontalRule, theme.MDTablePipe:
		target = 3
	}
	return p.Fit(p.th.On(r, theme.EditorBG).FG, target)
}

func (p Palette) BandColor(i int) theme.Color {
	if len(p.BandColors) == 0 {
		return p.Ink
	}
	return p.BandColors[((i%len(p.BandColors))+len(p.BandColors))%len(p.BandColors)]
}

func (p Palette) Flipped() bool {
	return p.Custom && p.th != nil && theme.Contrast(p.Base(), paperOf(p.th)) > 4
}
