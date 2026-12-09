package svg

import (
	"fmt"
	"math"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

func (w *writer) frame(f graph.Frame) {
	if f.Rect.Empty() {
		return
	}
	x0, y0, x1, y1 := w.inset(f.Rect)
	p := w.o.Palette
	fill, stroke, ink := p.FrameFill, p.FrameBorder, p.Muted
	if f.Kind == graph.FrameFragment {
		fill, stroke = "none", p.Border
	}
	if f.Style.Fill != "" {
		fill = colour(f.Style.Fill, fill)
		ink = inkOn(fill, ink)
	}
	if f.Style.Stroke != "" {
		stroke = colour(f.Style.Stroke, stroke)
	}
	if f.Style.Color != "" {
		ink = colour(f.Style.Color, ink)
	}
	dash := ""
	if f.Style.Dashed {
		dash = "stroke-dasharray:5 4"
	}
	radius := 6.0
	if f.Kind == graph.FrameFragment {
		radius = 0
	}
	w.b.WriteString(`<g data-frame="` + esc(f.ID) + `">`)
	w.rect(outline{x0: x0, y0: y0, x1: x1, y1: y1}, radius, paint(fill, stroke, 1.2, dash))
	if f.Kind == graph.FrameFragment {
		w.fragmentTab(f, x0, y0, stroke)
		for _, d := range f.Dividers {
			y := w.y(float64(d.Y) + 0.5)
			fmt.Fprintf(&w.b, `<path d="M%s %sH%s"%s/>`, num(x0), num(y), num(x1), paint("none", stroke, 1.2, "stroke-dasharray:5 4"))
			if d.Label != "" {
				label := d.Label
				if !strings.HasPrefix(label, "[") {
					label = "[" + label + "]"
				}
				cx := (x0 + x1) / 2
				wide := w.x(float64(cells(label)))
				w.labelPlate(cx-wide/2-3, y+2, wide+6, w.o.CellH-4, p.Background)
				w.textAt(cx, y+w.o.CellH/2, label, textStyle{fill: ink, italic: true})
			}
		}
	} else if f.Title != "" {
		x := x0 + w.o.CellW
		if f.TitleOffset > 2 {
			x = w.x(float64(f.Rect.X + f.TitleOffset))
		}
		wide := w.x(float64(cells(f.Title)))
		w.labelPlate(x-4, y0-w.o.CellH/2+2, wide+8, w.o.CellH-4, p.Background)
		w.textAt(x, y0, f.Title, textStyle{fill: ink, bold: true, anchor: "start", size: round1(w.fontSize() * 0.9)})
	}
	w.b.WriteString("</g>")
}

func (w *writer) fragmentTab(f graph.Frame, x0, y0 float64, stroke string) {
	if f.Title == "" {
		return
	}
	wide := w.x(float64(cells(f.Title) + 2))
	tall := w.o.CellH
	notch := math.Min(6, tall/3)
	fmt.Fprintf(&w.b, `<path d="M%s %sH%sV%sL%s %sH%sZ"%s/>`,
		num(x0), num(y0), num(x0+wide), num(y0+tall-notch), num(x0+wide-notch), num(y0+tall), num(x0),
		paint(w.o.Palette.FrameFill, stroke, 1.2, ""))
	w.textAt(x0+w.o.CellW, y0+tall/2, f.Title, textStyle{fill: w.o.Palette.Text, bold: true, anchor: "start", size: round1(w.fontSize() * 0.9)})
}
