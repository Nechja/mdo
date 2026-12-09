package slide

import (
	"fmt"
	"math"
	"strings"

	"mdoffice/internal/core/theme"
)

type calloutTone struct {
	name string
	role theme.Role
	icon string
}

var calloutTones = []calloutTone{
	{"note", theme.GutterInfo, `<circle cx="8" cy="8" r="6.25"/><path d="M8 7.2v4"/><circle cx="8" cy="4.9" r=".55" fill="currentColor"/>`},
	{"tip", theme.MDTaskChecked, `<path d="M8 1.6a4.4 4.4 0 0 0-2.7 7.9c.5.4.8 1 .8 1.6v.5h3.8v-.5c0-.6.3-1.2.8-1.6A4.4 4.4 0 0 0 8 1.6z"/><path d="M6.2 13.4h3.6M6.9 15h2.2"/>`},
	{"important", theme.MDHeading2, `<path d="M2.2 2.5h11.6v8.3H8.6l-3.3 2.9v-2.9H2.2z"/><path d="M8 4.6v3.2"/><circle cx="8" cy="9.3" r=".55" fill="currentColor"/>`},
	{"warning", theme.GutterWarning, `<path d="M8 1.9l6.6 11.6H1.4z"/><path d="M8 6.2v3.6"/><circle cx="8" cy="11.6" r=".55" fill="currentColor"/>`},
	{"caution", theme.GutterError, `<path d="M5.4 1.7h5.2l3.7 3.7v5.2l-3.7 3.7H5.4l-3.7-3.7V5.4z"/><path d="M8 4.7v4"/><circle cx="8" cy="10.9" r=".55" fill="currentColor"/>`},
}

func calloutToneOf(kind string) calloutTone {
	name := "note"
	switch strings.ToLower(kind) {
	case "tip", "hint", "success", "check", "done":
		name = "tip"
	case "important":
		name = "important"
	case "warning", "attention":
		name = "warning"
	case "caution", "danger", "error", "bug", "failure", "fail", "missing":
		name = "caution"
	}
	for _, t := range calloutTones {
		if t.name == name {
			return t
		}
	}
	return calloutTones[0]
}

func hexList(cols []theme.Color) string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Hex()
	}
	return strings.Join(out, ",")
}

func hardStops(cols []theme.Color) string {
	n := len(cols)
	parts := make([]string, n)
	for i, c := range cols {
		parts[i] = fmt.Sprintf("%s %s %s", c.Hex(), percent(i, n), percent(i+1, n))
	}
	return strings.Join(parts, ",")
}

func percent(i, n int) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", float64(i)*100/float64(n)), "0"), ".") + "%"
}

func paperCSS(p Palette) string {
	switch {
	case len(p.Paper) == 1:
		return p.Paper[0].Hex()
	case p.Flag:
		return "linear-gradient(180deg," + hardStops(p.Paper) + ")"
	}
	return "linear-gradient(180deg," + hexList(p.Paper) + ")"
}

func (w *htmlWriter) titleStops(p Palette) []theme.Color {
	if p.Mono {
		return []theme.Color{p.Ink, p.Ink}
	}
	stripes := w.th.Stripes()
	if len(stripes) < 2 {
		return []theme.Color{p.Role(theme.MDHeading1), p.Role(theme.MDHeading2)}
	}
	out := make([]theme.Color, len(stripes))
	for i, c := range stripes {
		out[i] = c.WithContrast(2.2, p.Paper...)
	}
	return out
}

func (w *htmlWriter) paletteVars(p Palette) string {
	vars := [][2]string{
		{"bg", p.Base().Hex()},
		{"paper", paperCSS(p)},
		{"fg", p.Ink.Hex()},
		{"muted", p.Muted().Hex()},
		{"h1", p.Role(theme.MDHeading1).Hex()},
		{"h2", p.Role(theme.MDHeading2).Hex()},
		{"h3", p.Role(theme.MDHeading3).Hex()},
		{"link", p.Role(theme.MDLinkText).Hex()},
		{"border", p.Role(theme.MDTablePipe).Hex()},
		{"quote", p.Role(theme.MDBlockquoteMarker).Hex()},
		{"accent", p.Fit(w.th.Accent(0), 3).Hex()},
		{"title", "linear-gradient(90deg," + hexList(w.titleStops(p)) + ")"},
	}
	for _, t := range calloutTones {
		vars = append(vars, [2]string{t.name, p.Fit(w.toneColor(t), 3).Hex()})
	}
	var b strings.Builder
	for _, v := range vars {
		b.WriteString("--" + v[0] + ":" + v[1] + ";")
	}
	return b.String()
}

func readableOn(bg theme.Color, candidates ...theme.Color) theme.Color {
	best, score := candidates[0], -1.0
	for _, c := range candidates {
		if s := theme.Contrast(c, bg); s > score+0.01 {
			best, score = c, s
		}
	}
	return best.WithContrast(4.5, bg)
}

var bandClassNames = []struct {
	band Band
	name string
}{
	{BandTop, "band-top"}, {BandBottom, "band-bottom"}, {BandLeft, "band-left"}, {BandRight, "band-right"},
	{BandSide, "band-side"}, {BandDiagonal, "band-diagonal"}, {BandBanner, "band-banner"},
}

func bandClasses(b Band) []string {
	var out []string
	for _, c := range bandClassNames {
		if b&c.band != 0 {
			out = append(out, c.name)
		}
	}
	return out
}

func bandColors(p Palette) []theme.Color {
	n := max(len(p.BandColors), 1)
	out := make([]theme.Color, n)
	for i := range out {
		out[i] = p.BandColor(i)
	}
	return out
}

func (w *htmlWriter) bands(p Palette) {
	cols := bandColors(p)
	stack := "background:linear-gradient(180deg," + hardStops(cols) + ")"
	across := "background:linear-gradient(90deg," + hardStops(cols) + ")"
	for _, b := range []struct {
		band  Band
		class string
		paint string
	}{
		{BandTop, "band-strip top", stack},
		{BandBottom, "band-strip bottom", stack},
		{BandLeft, "band-strip left", across},
		{BandRight, "band-strip right", across},
		{BandSide, "band-strip side", across},
	} {
		if p.Bands&b.band != 0 {
			w.printf("<div class=\"%s\" style=\"%s\" aria-hidden=\"true\"></div>\n", b.class, b.paint)
		}
	}
	if p.Bands&BandDiagonal != 0 {
		w.printf("<div class=\"sash\" aria-hidden=\"true\"><i style=\"%s\"></i></div>\n", stack)
	}
}

func (w *htmlWriter) bannerVars(p Palette) string {
	bar := p.Role(theme.MDHeading1)
	if p.Mono {
		bar = p.Ink
	}
	ink := readableOn(bar, p.Base(), p.Ink, theme.RGB(255, 255, 255), theme.RGB(0x10, 0x10, 0x14))
	return fmt.Sprintf("--banner:%s;--banner-ink:%s;--banner-flag:linear-gradient(90deg,%s)", bar.Hex(), ink.Hex(), hardStops(bandColors(p)))
}

func (w *htmlWriter) slideRules(d *Deck) {
	for i := range d.Slides {
		p := Resolve(w.th, d.StyleOf(i))
		if p.Custom {
			w.printf("#slide-%d{%s}\n", i+1, w.paletteVars(p))
		}
	}
}

func (w *htmlWriter) toneColor(t calloutTone) theme.Color {
	base := w.th.On(t.role, theme.EditorBG).FG
	if t.name != "important" {
		return base
	}
	var others []float64
	for _, o := range calloutTones {
		if o.name != t.name {
			_, _, h := w.th.On(o.role, theme.EditorBG).FG.OKLCH()
			others = append(others, h)
		}
	}
	best, gap := base, hueGap(base, others)
	for _, c := range append(w.th.Accents(), w.th.Stripes()...) {
		if _, ch, _ := c.OKLCH(); ch < 0.06 {
			continue
		}
		if g := hueGap(c, others); g > gap+5 {
			best, gap = c.WithContrast(4.5, w.th.Style(theme.EditorBG).BG), g
		}
	}
	return best
}

func hueGap(c theme.Color, hues []float64) float64 {
	_, _, h := c.OKLCH()
	gap := 360.0
	for _, o := range hues {
		d := math.Mod(math.Abs(h-o), 360)
		gap = min(gap, min(d, 360-d))
	}
	return gap
}
