package layout

import (
	"fmt"
	"math"

	"mdoffice/internal/core/diagram/graph"
)

const pieBar = 30

func layoutPie(d *graph.Diagram, o Options) *graph.Scene {
	s := &graph.Scene{}
	y := 0
	if d.Title != "" {
		s.Texts = append(s.Texts, graph.Text{At: graph.Point{}, Text: truncate(clean(d.Title), 80), Role: graph.TextTitle})
		y = 2
	}
	total := 0.0
	labelW := 0
	for _, sl := range d.Pie.Slices {
		if sl.Value > 0 && !math.IsInf(sl.Value, 0) && !math.IsNaN(sl.Value) {
			total += sl.Value
		}
		labelW = max(labelW, Width(truncate(clean(sl.Label), o.labelLimit())))
	}
	for i, sl := range d.Pie.Slices {
		v := sl.Value
		if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		pct := 0.0
		if total > 0 {
			pct = v / total * 100
		}
		label := truncate(clean(sl.Label), o.labelLimit())
		s.Texts = append(s.Texts, graph.Text{At: graph.Point{X: 0, Y: y}, Text: label})
		bar := int(math.Round(pct / 100 * pieBar))
		if v > 0 {
			bar = max(bar, 1)
		}
		x := labelW + 2
		s.Wedges = append(s.Wedges, graph.Wedge{Label: label, Value: v, Percent: pct, Index: i, Rect: graph.Rect{X: x, Y: y, W: bar, H: 1}})
		text := fmt.Sprintf("%.1f%%", pct)
		if d.Pie.ShowData {
			text += fmt.Sprintf(" (%s)", trimFloat(v))
		}
		s.Texts = append(s.Texts, graph.Text{At: graph.Point{X: x + bar + 1, Y: y}, Text: text, Role: graph.TextMuted})
		y++
	}
	normalize(s, false)
	return s
}

func trimFloat(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return fmt.Sprintf("%d", int64(v))
	}
	return fmt.Sprintf("%g", v)
}
