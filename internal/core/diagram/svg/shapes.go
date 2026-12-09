package svg

import (
	"fmt"
	"math"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

type pt struct{ x, y float64 }

type outlineKind int

const (
	outlineRect outlineKind = iota
	outlineEllipse
	outlinePolygon
)

type outline struct {
	kind           outlineKind
	x0, y0, x1, y1 float64
	poly           []pt
}

func (o outline) cx() float64 { return (o.x0 + o.x1) / 2 }
func (o outline) cy() float64 { return (o.y0 + o.y1) / 2 }
func (o outline) w() float64  { return o.x1 - o.x0 }
func (o outline) h() float64  { return o.y1 - o.y0 }

func (o outline) inside(p pt) bool {
	switch o.kind {
	case outlineEllipse:
		rx, ry := o.w()/2, o.h()/2
		if rx <= 0 || ry <= 0 {
			return false
		}
		dx, dy := (p.x-o.cx())/rx, (p.y-o.cy())/ry
		return dx*dx+dy*dy <= 1
	case outlinePolygon:
		in := false
		for i, j := 0, len(o.poly)-1; i < len(o.poly); j, i = i, i+1 {
			a, b := o.poly[i], o.poly[j]
			if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
				in = !in
			}
		}
		return in
	}
	return p.x >= o.x0 && p.x <= o.x1 && p.y >= o.y0 && p.y <= o.y1
}

func (w *writer) inset(r graph.Rect) (x0, y0, x1, y1 float64) {
	x0, y0 = w.x(float64(r.X)), w.y(float64(r.Y))
	x1, y1 = w.x(float64(r.Right())), w.y(float64(r.Bottom()))
	if r.W >= 2 {
		x0, x1 = x0+w.o.CellW/2, x1-w.o.CellW/2
	}
	if r.H >= 2 {
		y0, y1 = y0+w.o.CellH/2, y1-w.o.CellH/2
	}
	return
}

func (w *writer) smallCircle(r graph.Rect) (cx, cy, radius float64) {
	x0, y0 := w.x(float64(r.X)), w.y(float64(r.Y))
	x1, y1 := w.x(float64(r.Right())), w.y(float64(r.Bottom()))
	radius = math.Min(math.Min(x1-x0, y1-y0)/2, w.o.CellH*0.42)
	return (x0 + x1) / 2, (y0 + y1) / 2, math.Max(radius, 3)
}

func (w *writer) outlineOf(b graph.Box) outline {
	x0, y0, x1, y1 := w.inset(b.Rect)
	o := outline{kind: outlineRect, x0: x0, y0: y0, x1: x1, y1: y1}
	cy := (y0 + y1) / 2
	k := math.Min((y1-y0)/2, (x1-x0)/4)
	switch b.Shape {
	case graph.ShapeCircle, graph.ShapeDoubleCircle:
		o.kind = outlineEllipse
	case graph.ShapeStart, graph.ShapeEnd:
		cx, cy, r := w.smallCircle(b.Rect)
		o = outline{kind: outlineEllipse, x0: cx - r, y0: cy - r, x1: cx + r, y1: cy + r}
	case graph.ShapeDiamond:
		cx := (x0 + x1) / 2
		o.kind, o.poly = outlinePolygon, []pt{{cx, y0}, {x1, cy}, {cx, y1}, {x0, cy}}
	case graph.ShapeHexagon:
		o.kind, o.poly = outlinePolygon, []pt{{x0 + k, y0}, {x1 - k, y0}, {x1, cy}, {x1 - k, y1}, {x0 + k, y1}, {x0, cy}}
	case graph.ShapeParallelogram:
		o.kind, o.poly = outlinePolygon, []pt{{x0 + k, y0}, {x1, y0}, {x1 - k, y1}, {x0, y1}}
	case graph.ShapeParallelogramAlt:
		o.kind, o.poly = outlinePolygon, []pt{{x0, y0}, {x1 - k, y0}, {x1, y1}, {x0 + k, y1}}
	case graph.ShapeTrapezoid:
		o.kind, o.poly = outlinePolygon, []pt{{x0 + k, y0}, {x1 - k, y0}, {x1, y1}, {x0, y1}}
	case graph.ShapeTrapezoidAlt:
		o.kind, o.poly = outlinePolygon, []pt{{x0, y0}, {x1, y0}, {x1 - k, y1}, {x0 + k, y1}}
	case graph.ShapeAsymmetric:
		o.kind, o.poly = outlinePolygon, []pt{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}, {x0 + k, cy}}
	case graph.ShapeFork:
		cx, cy := (x0+x1)/2, (y0+y1)/2
		if x1-x0 >= y1-y0 {
			o.y0, o.y1 = cy-3, cy+3
		} else {
			o.x0, o.x1 = cx-3, cx+3
		}
	}
	return o
}

func polygonPoints(poly []pt) string {
	parts := make([]string, len(poly))
	for i, p := range poly {
		parts[i] = num(p.x) + "," + num(p.y)
	}
	return strings.Join(parts, " ")
}

type boxPaint struct {
	fill, stroke, ink string
	width             float64
	dash              string
}

func (w *writer) boxPaint(b graph.Box) boxPaint {
	p := w.o.Palette
	bp := boxPaint{fill: p.NodeFill, stroke: p.Border, ink: p.Text, width: 1.5}
	switch {
	case b.Role == graph.RoleNote || b.Shape == graph.ShapeNote:
		bp.fill, bp.stroke = p.NoteFill, p.NoteBorder
	case b.Role == graph.RoleActivation:
		bp.fill = p.FrameFill
	case b.Shape == graph.ShapeStart || b.Shape == graph.ShapeEnd || b.Shape == graph.ShapeFork:
		bp.fill, bp.stroke = p.Text, p.Text
	case b.Shape == graph.ShapeText:
		bp.fill, bp.stroke = "none", ""
	}
	if b.Style.Fill != "" {
		bp.fill = colour(b.Style.Fill, bp.fill)
		bp.ink = inkOn(bp.fill, bp.ink)
	}
	if b.Style.Stroke != "" {
		bp.stroke = colour(b.Style.Stroke, bp.stroke)
	}
	if b.Style.Color != "" {
		bp.ink = colour(b.Style.Color, bp.ink)
	}
	if b.Style.Bold {
		bp.width = 2.5
	}
	if b.Style.Dashed {
		bp.dash = "stroke-dasharray:5 4"
	}
	return bp
}

func (w *writer) box(b graph.Box) {
	if b.Rect.Empty() {
		return
	}
	o := w.outlineOf(b)
	bp := w.boxPaint(b)
	style := paint(bp.fill, bp.stroke, bp.width, bp.dash)
	fmt.Fprintf(&w.b, `<g data-id="%s">`, esc(b.ID))
	shape := b.Shape
	if b.Role == graph.RoleNote {
		shape = graph.ShapeNote
	}
	switch shape {
	case graph.ShapeRound:
		w.rect(o, math.Min(8, o.h()/3), style)
	case graph.ShapeStadium:
		w.rect(o, o.h()/2, style)
	case graph.ShapeSubroutine:
		w.rect(o, 0, style)
		bar := math.Min(w.o.CellW*0.7, o.w()/6)
		fmt.Fprintf(&w.b, `<path d="M%s %sV%sM%s %sV%s"%s/>`, num(o.x0+bar), num(o.y0), num(o.y1), num(o.x1-bar), num(o.y0), num(o.y1), paint("none", bp.stroke, bp.width, ""))
	case graph.ShapeDatabase:
		w.cylinder(o, style, bp)
	case graph.ShapeCircle, graph.ShapeStart:
		w.ellipse(o, 0, style)
	case graph.ShapeDoubleCircle:
		w.ellipse(o, 0, style)
		w.ellipse(o, 4, paint("none", bp.stroke, bp.width, bp.dash))
	case graph.ShapeEnd:
		w.ellipse(o, 0, paint(w.o.Palette.Background, bp.stroke, bp.width, ""))
		w.ellipse(o, math.Max(2.5, o.w()*0.22), paint(bp.fill, "", 0, ""))
	case graph.ShapeDiamond, graph.ShapeHexagon, graph.ShapeParallelogram, graph.ShapeParallelogramAlt,
		graph.ShapeTrapezoid, graph.ShapeTrapezoidAlt, graph.ShapeAsymmetric:
		fmt.Fprintf(&w.b, `<polygon points="%s"%s/>`, polygonPoints(o.poly), style)
	case graph.ShapeFork:
		w.rect(o, 1.5, style)
	case graph.ShapeNote:
		w.note(o, style, bp)
	case graph.ShapeActor:
		w.actor(b, bp)
		w.b.WriteString("</g>")
		return
	case graph.ShapeText:
	default:
		w.rect(o, 0, style)
	}
	w.boxText(b, o, bp)
	w.b.WriteString("</g>")
}

func (w *writer) rect(o outline, radius float64, style string) {
	fmt.Fprintf(&w.b, `<rect x="%s" y="%s" width="%s" height="%s"`, num(o.x0), num(o.y0), num(math.Max(o.w(), 0)), num(math.Max(o.h(), 0)))
	if radius > 0 {
		fmt.Fprintf(&w.b, ` rx="%s"`, num(radius))
	}
	w.b.WriteString(style)
	w.b.WriteString("/>")
}

func (w *writer) ellipse(o outline, shrink float64, style string) {
	rx, ry := o.w()/2-shrink, o.h()/2-shrink
	if rx <= 0 || ry <= 0 {
		return
	}
	fmt.Fprintf(&w.b, `<ellipse cx="%s" cy="%s" rx="%s" ry="%s"%s/>`, num(o.cx()), num(o.cy()), num(rx), num(ry), style)
}

func (w *writer) cylinder(o outline, style string, bp boxPaint) {
	rx := o.w() / 2
	ry := math.Min(o.h()/5, 7)
	fmt.Fprintf(&w.b, `<path d="M%s %sV%sA%s %s 0 0 0 %s %sV%sA%s %s 0 0 0 %s %sZ"%s/>`,
		num(o.x0), num(o.y0+ry), num(o.y1-ry), num(rx), num(ry), num(o.x1), num(o.y1-ry), num(o.y0+ry),
		num(rx), num(ry), num(o.x0), num(o.y0+ry), style)
	fmt.Fprintf(&w.b, `<path d="M%s %sA%s %s 0 0 0 %s %s"%s/>`,
		num(o.x0), num(o.y0+ry), num(rx), num(ry), num(o.x1), num(o.y0+ry), paint("none", bp.stroke, bp.width, bp.dash))
}

func (w *writer) note(o outline, style string, bp boxPaint) {
	fold := math.Min(10, math.Min(o.w(), o.h())/3)
	fmt.Fprintf(&w.b, `<path d="M%s %sH%sL%s %sV%sH%sZ"%s/>`,
		num(o.x0), num(o.y0), num(o.x1-fold), num(o.x1), num(o.y0+fold), num(o.y1), num(o.x0), style)
	fmt.Fprintf(&w.b, `<path d="M%s %sV%sH%s"%s/>`,
		num(o.x1-fold), num(o.y0), num(o.y0+fold), num(o.x1), paint("none", bp.stroke, bp.width, ""))
}

func (w *writer) actor(b graph.Box, bp boxPaint) {
	x0, y0 := w.x(float64(b.Rect.X)), w.y(float64(b.Rect.Y))
	x1, y1 := w.x(float64(b.Rect.Right())), w.y(float64(b.Rect.Bottom()))
	labelRows := float64(max(len(b.Label), 1))
	figureBottom := y1 - labelRows*w.o.CellH
	height := math.Max(figureBottom-y0-4, 18)
	cx := (x0 + x1) / 2
	head := height * 0.16
	top := y0 + 2
	neck := top + head*2
	hip := top + height*0.62
	arm := top + height*0.38
	span := height * 0.3
	fmt.Fprintf(&w.b, `<circle cx="%s" cy="%s" r="%s"%s/>`, num(cx), num(top+head), num(head), paint(bp.fill, bp.stroke, bp.width, ""))
	fmt.Fprintf(&w.b, `<path d="M%s %sV%sM%s %sH%sM%s %sL%s %sM%s %sL%s %s"%s/>`,
		num(cx), num(neck), num(hip), num(cx-span), num(arm), num(cx+span),
		num(cx-span), num(top+height), num(cx), num(hip), num(cx+span), num(top+height), num(cx), num(hip),
		paint("none", bp.stroke, bp.width, "stroke-linecap:round"))
	w.lines(cx, figureBottom, b.Label, textStyle{fill: bp.ink})
}

func (w *writer) boxText(b graph.Box, o outline, bp boxPaint) {
	cx := (w.x(float64(b.Rect.X)) + w.x(float64(b.Rect.Right()))) / 2
	if len(b.Sections) == 0 {
		top := (w.y(float64(b.Rect.Y))+w.y(float64(b.Rect.Bottom())))/2 - w.y(float64(len(b.Label)))/2
		w.lines(cx, top, b.Label, textStyle{fill: bp.ink, bold: b.Role == graph.RoleParticipant})
		return
	}
	row := b.Rect.Y + 1
	w.lines(cx, w.y(float64(row)), b.Label, textStyle{fill: bp.ink, bold: true})
	row += len(b.Label)
	left := w.x(float64(b.Rect.X) + 1.5)
	for _, section := range b.Sections {
		if row >= b.Rect.Bottom()-1 {
			return
		}
		y := w.y(float64(row) + 0.5)
		fmt.Fprintf(&w.b, `<path d="M%s %sH%s"%s/>`, num(o.x0), num(y), num(o.x1), paint("none", bp.stroke, 1, ""))
		row++
		for _, line := range section {
			if row >= b.Rect.Bottom()-1 {
				return
			}
			w.textAt(left, w.y(float64(row)+0.5), line, textStyle{fill: bp.ink, anchor: "start", size: round1(w.fontSize() * 0.92)})
			row++
		}
	}
}
