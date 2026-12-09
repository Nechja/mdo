package svg

import (
	"fmt"
	"math"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

type marker struct {
	name          string
	length, tall  float64
	shorten       float64
	tipX          float64
	body          func(p Palette) string
	strokeOutline bool
}

var markers = map[graph.Head]marker{
	graph.HeadArrow: {name: "arrow", length: 10, tall: 10, shorten: 6, tipX: 10, body: func(p Palette) string {
		return `<path d="M0 0L10 5L0 10Z"` + paint(p.Edge, "", 0, "") + `/>`
	}},
	graph.HeadOpenArrow: {name: "open", length: 10, tall: 10, tipX: 9, body: func(p Palette) string {
		return `<path d="M1 1L9 5L1 9"` + paint("none", p.Edge, 1.5, "stroke-linecap:round;stroke-linejoin:round") + `/>`
	}},
	graph.HeadCircle: {name: "circle", length: 9, tall: 9, shorten: 9, tipX: 9, body: func(p Palette) string {
		return `<circle cx="4.5" cy="4.5" r="3.5"` + paint(p.Background, p.Edge, 1.5, "") + `/>`
	}},
	graph.HeadCross: {name: "cross", length: 10, tall: 10, tipX: 10, body: func(p Palette) string {
		return `<path d="M1 1L9 9M1 9L9 1"` + paint("none", p.Edge, 1.6, "stroke-linecap:round") + `/>`
	}},
	graph.HeadTriangle: {name: "triangle", length: 13, tall: 12, shorten: 13, tipX: 13, body: func(p Palette) string {
		return `<path d="M1 1L12 6L1 11Z"` + paint(p.Background, p.Edge, 1.4, "stroke-linejoin:round") + `/>`
	}},
	graph.HeadDiamond: {name: "diamond", length: 17, tall: 10, shorten: 17, tipX: 17, body: func(p Palette) string {
		return `<path d="M1 5L8.5 1L16 5L8.5 9Z"` + paint(p.Edge, p.Edge, 1.2, "stroke-linejoin:round") + `/>`
	}},
	graph.HeadDiamondOpen: {name: "diamond-open", length: 17, tall: 10, shorten: 17, tipX: 17, body: func(p Palette) string {
		return `<path d="M1 5L8.5 1L16 5L8.5 9Z"` + paint(p.Background, p.Edge, 1.4, "stroke-linejoin:round") + `/>`
	}},
	graph.HeadOne: {name: "one", length: 18, tall: 16, tipX: 18, body: func(p Palette) string {
		return `<path d="M10 2V14M14 2V14"` + paint("none", p.Edge, 1.5, "") + `/>`
	}},
	graph.HeadZeroOrOne: {name: "zero-one", length: 18, tall: 16, tipX: 18, body: func(p Palette) string {
		return `<circle cx="6" cy="8" r="3.5"` + paint(p.Background, p.Edge, 1.5, "") + `/><path d="M14 2V14"` + paint("none", p.Edge, 1.5, "") + `/>`
	}},
	graph.HeadOneOrMore: {name: "one-many", length: 18, tall: 16, tipX: 18, body: func(p Palette) string {
		return `<path d="M7 2V14M10 8L18 1.5M10 8L18 14.5"` + paint("none", p.Edge, 1.5, "") + `/>`
	}},
	graph.HeadZeroOrMore: {name: "zero-many", length: 18, tall: 16, tipX: 18, body: func(p Palette) string {
		return `<circle cx="5" cy="8" r="3.5"` + paint(p.Background, p.Edge, 1.5, "") + `/><path d="M10 8L18 1.5M10 8L18 14.5"` + paint("none", p.Edge, 1.5, "") + `/>`
	}},
}

var headOrder = []graph.Head{
	graph.HeadArrow, graph.HeadOpenArrow, graph.HeadCircle, graph.HeadCross, graph.HeadTriangle, graph.HeadDiamond,
	graph.HeadDiamondOpen, graph.HeadOne, graph.HeadZeroOrOne, graph.HeadOneOrMore, graph.HeadZeroOrMore,
}

func (w *writer) markerID(h graph.Head) string { return w.prefix + "-" + markers[h].name }

func (w *writer) defs() string {
	var b strings.Builder
	for _, h := range headOrder {
		if !w.used[h] {
			continue
		}
		m := markers[h]
		fmt.Fprintf(&b, `<marker id="%s" viewBox="0 0 %s %s" refX="%s" refY="%s" markerWidth="%s" markerHeight="%s" markerUnits="userSpaceOnUse" orient="auto-start-reverse">%s</marker>`,
			w.markerID(h), num(m.length), num(m.tall), num(m.tipX-m.shorten), num(m.tall/2), num(m.length), num(m.tall), m.body(w.o.Palette))
	}
	if b.Len() == 0 {
		return ""
	}
	return "<defs>" + b.String() + "</defs>"
}

func (w *writer) centre(p graph.Point) pt {
	return pt{w.x(float64(p.X) + 0.5), w.y(float64(p.Y) + 0.5)}
}

func simplify(points []pt) []pt {
	var out []pt
	for _, p := range points {
		if n := len(out); n > 0 && math.Abs(out[n-1].x-p.x) < 0.01 && math.Abs(out[n-1].y-p.y) < 0.01 {
			continue
		}
		if n := len(out); n >= 2 {
			a, b := out[n-2], out[n-1]
			cross := (b.x-a.x)*(p.y-b.y) - (b.y-a.y)*(p.x-b.x)
			dot := (b.x-a.x)*(p.x-b.x) + (b.y-a.y)*(p.y-b.y)
			if math.Abs(cross) < 0.01 && dot >= 0 {
				out[n-1] = p
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

func (w *writer) outlines() []outline {
	var out []outline
	for _, b := range w.scene.Boxes {
		if b.Rect.Empty() || b.Role == graph.RoleLegend {
			continue
		}
		out = append(out, w.outlineOf(b))
	}
	return out
}

func anyInside(outlines []outline, p pt) bool {
	for _, o := range outlines {
		if o.inside(p) {
			return true
		}
	}
	return false
}

func (w *writer) clip(end, from pt, outlines []outline) pt {
	dx, dy := end.x-from.x, end.y-from.y
	length := math.Hypot(dx, dy)
	if length < 0.01 {
		return end
	}
	dx, dy = dx/length, dy/length
	step := 0.5
	if anyInside(outlines, end) {
		for t := step; t < length; t += step {
			p := pt{end.x - dx*t, end.y - dy*t}
			if !anyInside(outlines, p) {
				return p
			}
		}
		return end
	}
	reach := math.Max(w.o.CellW, w.o.CellH) * 1.6
	for t := step; t <= reach; t += step {
		p := pt{end.x + dx*t, end.y + dy*t}
		if anyInside(outlines, p) {
			return pt{end.x + dx*(t-step), end.y + dy*(t-step)}
		}
	}
	return end
}

func shorten(points []pt, atEnd bool, by float64) {
	if by <= 0 || len(points) < 2 {
		return
	}
	i, j := len(points)-1, len(points)-2
	if !atEnd {
		i, j = 0, 1
	}
	dx, dy := points[i].x-points[j].x, points[i].y-points[j].y
	length := math.Hypot(dx, dy)
	if length < 0.01 {
		return
	}
	by = math.Min(by, length-1)
	if by <= 0 {
		return
	}
	points[i] = pt{points[i].x - dx/length*by, points[i].y - dy/length*by}
}

func roundedPath(points []pt) string {
	var b strings.Builder
	fmt.Fprintf(&b, "M%s %s", num(points[0].x), num(points[0].y))
	for i := 1; i < len(points)-1; i++ {
		prev, corner, next := points[i-1], points[i], points[i+1]
		in := math.Hypot(corner.x-prev.x, corner.y-prev.y)
		out := math.Hypot(next.x-corner.x, next.y-corner.y)
		r := math.Min(6, math.Min(in, out)/2)
		if r < 0.5 || in < 0.01 || out < 0.01 {
			fmt.Fprintf(&b, "L%s %s", num(corner.x), num(corner.y))
			continue
		}
		a := pt{corner.x - (corner.x-prev.x)/in*r, corner.y - (corner.y-prev.y)/in*r}
		c := pt{corner.x + (next.x-corner.x)/out*r, corner.y + (next.y-corner.y)/out*r}
		fmt.Fprintf(&b, "L%s %sQ%s %s %s %s", num(a.x), num(a.y), num(corner.x), num(corner.y), num(c.x), num(c.y))
	}
	last := points[len(points)-1]
	fmt.Fprintf(&b, "L%s %s", num(last.x), num(last.y))
	return b.String()
}

func strokeStyle(s graph.Stroke) (width float64, extra string) {
	switch s {
	case graph.StrokeDotted:
		return 1.5, "stroke-dasharray:3 4;stroke-linecap:round"
	case graph.StrokeThick:
		return 2.8, ""
	}
	return 1.5, ""
}

func (w *writer) path(p graph.Path) {
	if p.Stroke == graph.StrokeInvisible || len(p.Points) < 2 {
		return
	}
	points := make([]pt, len(p.Points))
	for i, c := range p.Points {
		points[i] = w.centre(c)
	}
	points = simplify(points)
	if len(points) < 2 {
		return
	}
	outlines := w.outlines()
	n := len(points)
	points[n-1] = w.clip(points[n-1], points[n-2], outlines)
	points[0] = w.clip(points[0], points[1], outlines)
	_, headOK := markers[p.Head]
	_, tailOK := markers[p.Tail]
	if headOK {
		shorten(points, true, markers[p.Head].shorten)
	}
	if tailOK {
		shorten(points, false, markers[p.Tail].shorten)
	}
	width, extra := strokeStyle(p.Stroke)
	fmt.Fprintf(&w.b, `<path d="%s"%s`, roundedPath(points), paint("none", w.o.Palette.Edge, width, joinStyle(extra, "stroke-linejoin:round")))
	if headOK {
		w.used[p.Head] = true
		fmt.Fprintf(&w.b, ` marker-end="url(#%s)"`, w.markerID(p.Head))
	}
	if tailOK {
		w.used[p.Tail] = true
		fmt.Fprintf(&w.b, ` marker-start="url(#%s)"`, w.markerID(p.Tail))
	}
	w.b.WriteString("/>")
}

func joinStyle(a, b string) string {
	if a == "" {
		return b
	}
	return a + ";" + b
}

func (w *writer) pathLabels(p graph.Path) {
	if p.Stroke == graph.StrokeInvisible && len(p.Label) == 0 {
		return
	}
	if width := widest(p.Label); width > 0 {
		x, y := w.x(float64(p.LabelAt.X)), w.y(float64(p.LabelAt.Y))
		wide, tall := w.x(float64(width)), w.y(float64(len(p.Label)))
		w.labelPlate(x-2, y+1, wide+4, tall-2, w.o.Palette.Background)
		w.lines(x+wide/2, y, p.Label, textStyle{fill: w.o.Palette.Text})
	}
	small := round1(w.fontSize() * 0.85)
	for _, end := range []struct {
		text string
		at   graph.Point
	}{{p.HeadLabel, p.HeadAt}, {p.TailLabel, p.TailAt}} {
		if strings.TrimSpace(end.text) == "" {
			continue
		}
		x, y := w.x(float64(end.at.X)), w.y(float64(end.at.Y))
		w.labelPlate(x-1, y+2, w.x(float64(cells(end.text)))+2, w.o.CellH-4, w.o.Palette.Background)
		w.textAt(x, y+w.o.CellH/2, end.text, textStyle{fill: w.o.Palette.Muted, anchor: "start", size: small})
	}
}

func (w *writer) segment(s graph.Segment) {
	if s.Stroke == graph.StrokeInvisible {
		return
	}
	a, b := w.centre(s.From), w.centre(s.To)
	width, extra := strokeStyle(s.Stroke)
	fmt.Fprintf(&w.b, `<path d="M%s %sL%s %s"%s/>`, num(a.x), num(a.y), num(b.x), num(b.y), paint("none", w.o.Palette.Muted, width-0.3, extra))
}
