package svg

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

const (
	defaultCellW = 9
	defaultCellH = 18
	defaultFont  = `system-ui, -apple-system, "Segoe UI", Roboto, "Noto Sans", "Helvetica Neue", sans-serif`
)

type Palette struct {
	Background  string
	Text        string
	Muted       string
	Border      string
	NodeFill    string
	Edge        string
	FrameFill   string
	FrameBorder string
	NoteFill    string
	NoteBorder  string
	Accent      string
}

type Options struct {
	CellW      float64
	CellH      float64
	Title      string
	FontFamily string
	Palette    Palette
}

func LightPalette() Palette {
	return Palette{
		Background: "#ffffff", Text: "#1f2328", Muted: "#59636e", Border: "#57606a", NodeFill: "#f6f8fa",
		Edge: "#424a53", FrameFill: "#f6f8fa", FrameBorder: "#d0d7de", NoteFill: "#fff8c5", NoteBorder: "#d4a72c",
		Accent: "#0969da",
	}
}

func DarkPalette() Palette {
	return Palette{
		Background: "#0d1117", Text: "#e6edf3", Muted: "#9198a1", Border: "#8b949e", NodeFill: "#161b22",
		Edge: "#b1bac4", FrameFill: "#151b23", FrameBorder: "#3d444d", NoteFill: "#2e2a1a", NoteBorder: "#9e6a03",
		Accent: "#4493f8",
	}
}

func CSSPalette() Palette {
	l := LightPalette()
	v := func(name, fallback string) string { return "var(--" + name + ", " + fallback + ")" }
	return Palette{
		Background: v("bg", l.Background), Text: v("text", l.Text), Muted: v("muted", l.Muted),
		Border: v("muted", l.Border), NodeFill: v("code-bg", l.NodeFill), Edge: v("text", l.Edge),
		FrameFill: v("row-bg", l.FrameFill), FrameBorder: v("border", l.FrameBorder),
		NoteFill: v("mark-bg", l.NoteFill), NoteBorder: v("callout", l.NoteBorder), Accent: v("link", l.Accent),
	}
}

func (o Options) normalised() Options {
	if o.CellW <= 0 {
		o.CellW = defaultCellW
	}
	if o.CellH <= 0 {
		o.CellH = defaultCellH
	}
	if o.FontFamily == "" {
		o.FontFamily = defaultFont
	}
	fill := LightPalette()
	p := &o.Palette
	for _, pair := range []struct {
		dst *string
		src string
	}{
		{&p.Background, fill.Background}, {&p.Text, fill.Text}, {&p.Muted, fill.Muted}, {&p.Border, fill.Border},
		{&p.NodeFill, fill.NodeFill}, {&p.Edge, fill.Edge}, {&p.FrameFill, fill.FrameFill},
		{&p.FrameBorder, fill.FrameBorder}, {&p.NoteFill, fill.NoteFill}, {&p.NoteBorder, fill.NoteBorder},
		{&p.Accent, fill.Accent},
	} {
		if strings.TrimSpace(*pair.dst) == "" {
			*pair.dst = pair.src
		}
	}
	return o
}

type writer struct {
	b      strings.Builder
	o      Options
	prefix string
	scene  *graph.Scene
	used   map[graph.Head]bool
}

func Render(s *graph.Scene, o Options) string {
	o = o.normalised()
	w := &writer{o: o, scene: s, used: map[graph.Head]bool{}}
	if s == nil {
		s = &graph.Scene{}
		w.scene = s
	}
	w.prefix = idPrefix(s, o.Title)
	width, height := float64(max(s.W, 0))*o.CellW, float64(max(s.H, 0))*o.CellH
	if width <= 0 || height <= 0 {
		width, height = 1, 1
	}
	body := w.body()
	var out strings.Builder
	fmt.Fprintf(&out, `<svg xmlns="http://www.w3.org/2000/svg" role="img" width="%s" height="%s" viewBox="0 0 %s %s" font-family="%s" font-size="%s" style="max-width:100%%;height:auto"`,
		num(width), num(height), num(width), num(height), esc(o.FontFamily), num(w.fontSize()))
	if o.Title != "" {
		fmt.Fprintf(&out, ` aria-label="%s"`, esc(o.Title))
	}
	out.WriteString(">")
	if o.Title != "" {
		fmt.Fprintf(&out, "<title>%s</title>", esc(o.Title))
	}
	out.WriteString(w.defs())
	out.WriteString(body)
	out.WriteString("</svg>")
	return out.String()
}

func idPrefix(s *graph.Scene, title string) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s\x00%+v", title, *s)
	return "mdo" + strconv.FormatUint(h.Sum64(), 36)
}

func (w *writer) fontSize() float64 { return round1(w.o.CellH * 0.72) }

func (w *writer) body() string {
	s := w.scene
	frames := append([]graph.Frame(nil), s.Frames...)
	sort.SliceStable(frames, func(i, j int) bool { return frames[i].Depth < frames[j].Depth })
	for _, f := range frames {
		w.frame(f)
	}
	for _, seg := range s.Segments {
		w.segment(seg)
	}
	pie := len(s.Wedges) > 0
	for _, b := range s.Boxes {
		if b.Role == graph.RoleActivation {
			w.box(b)
		}
	}
	for _, p := range s.Paths {
		w.path(p)
	}
	for _, b := range s.Boxes {
		if b.Role == graph.RoleActivation || (pie && b.Role == graph.RoleLegend) {
			continue
		}
		w.box(b)
	}
	for _, p := range s.Paths {
		w.pathLabels(p)
	}
	for _, t := range s.Texts {
		if pie && t.Role != graph.TextTitle {
			continue
		}
		w.text(t)
	}
	if pie {
		w.pie()
	}
	return w.b.String()
}

func (w *writer) x(cell float64) float64 { return cell * w.o.CellW }
func (w *writer) y(cell float64) float64 { return cell * w.o.CellH }

func num(f float64) string {
	return strconv.FormatFloat(round1(f), 'f', -1, 64)
}

func round1(f float64) float64 {
	if f < 0 {
		return -float64(int64(-f*10+0.5)) / 10
	}
	return float64(int64(f*10+0.5)) / 10
}

func esc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\'':
			b.WriteString("&#39;")
		case r == '\t' || r == '\n' || r == '\r':
			b.WriteByte(' ')
		case r < 0x20 || r == 0xFFFE || r == 0xFFFF || (r >= 0xD800 && r <= 0xDFFF):
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func colour(value, fallback string) string {
	v := strings.TrimSpace(value)
	if v == "" || len(v) > 64 {
		return fallback
	}
	for _, r := range v {
		ok := r == '#' || r == '(' || r == ')' || r == ',' || r == '.' || r == '%' || r == ' ' || r == '-' ||
			(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return fallback
		}
	}
	return v
}

func paint(fill, stroke string, width float64, extra string) string {
	var b strings.Builder
	b.WriteString(` style="fill:`)
	b.WriteString(esc(fill))
	if stroke != "" {
		b.WriteString(";stroke:")
		b.WriteString(esc(stroke))
		b.WriteString(";stroke-width:")
		b.WriteString(num(width))
	}
	if extra != "" {
		b.WriteString(";")
		b.WriteString(extra)
	}
	b.WriteString(`"`)
	return b.String()
}
