package svg

import (
	"fmt"
	"math"
	"strconv"

	"mdoffice/internal/core/diagram/graph"
)

var wedgeColours = []string{
	"#4E79A7", "#F28E2B", "#59A14F", "#E15759", "#76B7B2", "#EDC948", "#B07AA1", "#FF9DA7", "#9C755F", "#BAB0AC",
}

func wedgeColour(index int) string {
	if index < 0 {
		index = -index
	}
	return wedgeColours[index%len(wedgeColours)]
}

func fractions(wedges []graph.Wedge) []float64 {
	out := make([]float64, len(wedges))
	percent, value := 0.0, 0.0
	for _, wd := range wedges {
		if wd.Percent > 0 && !math.IsInf(wd.Percent, 0) {
			percent += wd.Percent
		}
		if wd.Value > 0 && !math.IsInf(wd.Value, 0) {
			value += wd.Value
		}
	}
	for i, wd := range wedges {
		switch {
		case percent > 0 && wd.Percent > 0 && !math.IsInf(wd.Percent, 0):
			out[i] = wd.Percent / percent
		case percent <= 0 && value > 0 && wd.Value > 0 && !math.IsInf(wd.Value, 0):
			out[i] = wd.Value / value
		}
	}
	return out
}

func (w *writer) titleBottom() int {
	bottom := 0
	for _, t := range w.scene.Texts {
		if t.Role == graph.TextTitle {
			bottom = max(bottom, t.At.Y+1)
		}
	}
	return bottom
}

func percentLabel(f float64) string {
	return strconv.FormatFloat(math.Round(f*1000)/10, 'f', -1, 64) + "%"
}

func (w *writer) pie() {
	s := w.scene
	fr := fractions(s.Wedges)
	pad := w.o.CellW * 1.5
	top := w.y(float64(w.titleBottom())) + pad
	totalW, totalH := w.x(float64(s.W)), w.y(float64(s.H))
	longest := 0
	for i, wd := range s.Wedges {
		longest = max(longest, cells(wd.Label)+cells(percentLabel(fr[i]))+4)
	}
	legend := w.x(float64(longest)) + w.o.CellW*2
	diameter := math.Min(totalH-top-pad, totalW-legend-pad*3)
	diameter = math.Max(diameter, 40)
	r := diameter / 2
	cx, cy := pad+r, top+r
	angle := -math.Pi / 2
	w.b.WriteString(`<g data-pie="">`)
	for i, wd := range s.Wedges {
		f := fr[i]
		if f <= 0 {
			continue
		}
		fill := wedgeColour(wd.Index)
		if f >= 0.99999 {
			fmt.Fprintf(&w.b, `<circle cx="%s" cy="%s" r="%s"%s/>`, num(cx), num(cy), num(r), paint(fill, w.o.Palette.Background, 1.5, ""))
		} else {
			end := angle + f*2*math.Pi
			large := 0
			if f > 0.5 {
				large = 1
			}
			fmt.Fprintf(&w.b, `<path d="M%s %sL%s %sA%s %s 0 %d 1 %s %sZ"%s/>`,
				num(cx), num(cy), num(cx+r*math.Cos(angle)), num(cy+r*math.Sin(angle)), num(r), num(r), large,
				num(cx+r*math.Cos(end)), num(cy+r*math.Sin(end)), paint(fill, w.o.Palette.Background, 1.5, "stroke-linejoin:round"))
		}
		mid := angle + f*math.Pi
		if f >= 0.06 {
			w.textAt(cx+r*0.62*math.Cos(mid), cy+r*0.62*math.Sin(mid), percentLabel(f), textStyle{fill: inkOn(fill, "#1f2328"), bold: true, size: round1(w.fontSize() * 0.9)})
		}
		angle += f * 2 * math.Pi
	}
	lx := cx + r + pad*2
	row := w.o.CellH * 1.3
	ly := cy - row*float64(len(s.Wedges))/2 + row/2
	for i, wd := range s.Wedges {
		y := ly + row*float64(i)
		fmt.Fprintf(&w.b, `<rect x="%s" y="%s" width="12" height="12" rx="2"%s/>`, num(lx), num(y-6), paint(wedgeColour(wd.Index), "", 0, ""))
		w.textAt(lx+18, y, wd.Label, textStyle{fill: w.o.Palette.Text, anchor: "start"})
		w.textAt(lx+18+w.x(float64(cells(wd.Label)+1)), y, percentLabel(fr[i]), textStyle{fill: w.o.Palette.Muted, anchor: "start"})
	}
	w.b.WriteString("</g>")
}
