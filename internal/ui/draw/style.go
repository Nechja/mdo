package draw

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/theme"
)

type Color struct {
	R, G, B uint8
	Set     bool
	index   bool
}

func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, Set: true} }

func FromThemeColor(c theme.Color) Color {
	if !c.IsSet() {
		return Color{}
	}
	r, g, b := c.RGB8()
	return RGB(r, g, b)
}

func (c Color) Mix(o Color, t float64) Color {
	if !c.Set || !o.Set {
		return c
	}
	mix := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return RGB(mix(c.R, o.R), mix(c.G, o.G), mix(c.B, o.B))
}

type Attr uint8

const (
	Bold Attr = 1 << iota
	Faint
	Italic
	Strike
	Reverse
	Conceal
)

type Underline uint8

const (
	UnderlineNone Underline = iota
	UnderlineSingle
	UnderlineDouble
	UnderlineCurly
	UnderlineDotted
	UnderlineDashed
)

type Style struct {
	FG, BG, UL Color
	Underline  Underline
	Attr       Attr
}

func FromTheme(s theme.Style) Style {
	out := Style{
		FG:        FromThemeColor(s.FG),
		BG:        FromThemeColor(s.BG),
		UL:        FromThemeColor(s.UnderlineColor),
		Underline: Underline(s.Underline),
	}
	if s.Bold {
		out.Attr |= Bold
	}
	if s.Italic {
		out.Attr |= Italic
	}
	if s.Strike {
		out.Attr |= Strike
	}
	if s.Faint {
		out.Attr |= Faint
	}
	return out
}

func (s Style) Over(base Style) Style {
	out := base
	if s.FG.Set {
		out.FG = s.FG
	}
	if s.BG.Set {
		out.BG = s.BG
	}
	if s.Underline != UnderlineNone {
		out.Underline = s.Underline
		out.UL = s.UL
	} else if s.UL.Set {
		out.UL = s.UL
	}
	out.Attr |= s.Attr
	return out
}

func (s Style) WithFG(c Color) Style { s.FG = c; return s }
func (s Style) WithBG(c Color) Style { s.BG = c; return s }
func (s Style) With(a Attr) Style    { s.Attr |= a; return s }
func (s Style) Without(a Attr) Style { s.Attr &^= a; return s }

func (s Style) Swapped() Style {
	s.FG, s.BG = s.BG, s.FG
	return s
}

func (s Style) writeSGR(b *strings.Builder) {
	b.WriteString("\x1b[0")
	if s.Attr&Bold != 0 {
		b.WriteString(";1")
	}
	if s.Attr&Faint != 0 {
		b.WriteString(";2")
	}
	if s.Attr&Italic != 0 {
		b.WriteString(";3")
	}
	if s.Attr&Reverse != 0 {
		b.WriteString(";7")
	}
	if s.Attr&Strike != 0 {
		b.WriteString(";9")
	}
	if s.Attr&Conceal != 0 {
		b.WriteString(";8")
	}
	if s.Underline != UnderlineNone {
		b.WriteString(";4:")
		writeUint(b, int(s.Underline))
		switch {
		case s.UL.index:
			writeIndexed(b, 58, s.UL)
		case s.UL.Set:
			writeColor(b, ";58:2::", ':', s.UL)
		}
	}
	switch {
	case s.FG.index:
		writeIndexed(b, 30, s.FG)
	case s.FG.Set:
		writeColor(b, ";38;2;", ';', s.FG)
	}
	switch {
	case s.BG.index:
		writeIndexed(b, 40, s.BG)
	case s.BG.Set:
		writeColor(b, ";48;2;", ';', s.BG)
	}
	b.WriteByte('m')
}

func writeColor(b *strings.Builder, prefix string, sep byte, c Color) {
	var buf [24]byte
	out := append(buf[:0], prefix...)
	out = strconv.AppendUint(out, uint64(c.R), 10)
	out = append(out, sep)
	out = strconv.AppendUint(out, uint64(c.G), 10)
	out = append(out, sep)
	out = strconv.AppendUint(out, uint64(c.B), 10)
	b.Write(out)
}

func writeUint(b *strings.Builder, n int) {
	var buf [20]byte
	b.Write(strconv.AppendInt(buf[:0], int64(n), 10))
}
