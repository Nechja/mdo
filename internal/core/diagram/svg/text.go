package svg

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"mdoffice/internal/core/diagram/graph"
)

func runeCells(r rune) int {
	switch {
	case r == 0x200D || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || (r >= 0xFE00 && r <= 0xFE0F):
		return 0
	case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE4F, r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6, r >= 0x1F300 && r <= 0x1FAFF, r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

func cells(s string) int {
	n := 0
	for _, r := range s {
		n += runeCells(r)
	}
	return n
}

func widest(lines []string) int {
	n := 0
	for _, l := range lines {
		n = max(n, cells(l))
	}
	return n
}

type textStyle struct {
	fill   string
	size   float64
	bold   bool
	italic bool
	anchor string
}

func (w *writer) textAt(x, y float64, s string, st textStyle) {
	if strings.TrimSpace(s) == "" {
		return
	}
	anchor := st.anchor
	if anchor == "" {
		anchor = "middle"
	}
	fmt.Fprintf(&w.b, `<text x="%s" y="%s" text-anchor="%s" dominant-baseline="central"`, num(x), num(y), anchor)
	if st.size > 0 {
		fmt.Fprintf(&w.b, ` font-size="%s"`, num(st.size))
	}
	if st.bold {
		w.b.WriteString(` font-weight="bold"`)
	}
	if st.italic {
		w.b.WriteString(` font-style="italic"`)
	}
	w.b.WriteString(paint(st.fill, "", 0, ""))
	w.b.WriteString(">")
	w.b.WriteString(esc(s))
	w.b.WriteString("</text>")
}

func (w *writer) lines(cx, top float64, lines []string, st textStyle) {
	for i, l := range lines {
		w.textAt(cx, top+w.y(float64(i)+0.5), l, st)
	}
}

func (w *writer) text(t graph.Text) {
	st := textStyle{fill: w.o.Palette.Text, anchor: "start"}
	switch t.Role {
	case graph.TextTitle:
		st.bold, st.size = true, round1(w.fontSize()*1.25)
	case graph.TextMuted:
		st.fill = w.o.Palette.Muted
	case graph.TextNumber:
		st.fill, st.bold, st.size = w.o.Palette.Accent, true, round1(w.fontSize()*0.85)
	}
	w.textAt(w.x(float64(t.At.X)), w.y(float64(t.At.Y)+0.5), t.Text, st)
}

func (w *writer) labelPlate(x, y, width, height float64, fill string) {
	fmt.Fprintf(&w.b, `<rect x="%s" y="%s" width="%s" height="%s" rx="3"%s/>`,
		num(x), num(y), num(width), num(height), paint(fill, "", 0, "opacity:0.92"))
}

func parseHex(s string) (r, g, b float64, ok bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(s) {
	case 3, 4:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 6, 8:
		s = s[:6]
	default:
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return float64(v>>16&0xFF) / 255, float64(v>>8&0xFF) / 255, float64(v&0xFF) / 255, true
}

func inkOn(fill, fallback string) string {
	r, g, b, ok := parseHex(fill)
	if !ok {
		return fallback
	}
	if 0.2126*r+0.7152*g+0.0722*b > 0.5 {
		return "#1f2328"
	}
	return "#f0f3f6"
}
