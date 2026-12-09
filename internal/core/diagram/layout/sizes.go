package layout

import "mdoffice/internal/core/diagram/graph"

func nodeLabel(n *graph.Node, limit int) []string {
	return WrapLabel(n.Label, limit)
}

func sectionsOf(n *graph.Node, limit int) [][]string {
	if len(n.Sections) == 0 {
		return nil
	}
	var out [][]string
	for _, s := range n.Sections {
		var rows []string
		for _, row := range s {
			rows = append(rows, truncate(clean(row), limit*2))
		}
		if len(rows) > 0 {
			out = append(out, rows)
		}
	}
	return out
}

func truncate(s string, limit int) string {
	if Width(s) <= limit {
		return s
	}
	w, n := 0, 0
	for _, g := range Graphemes(s) {
		if w+g.Width > limit-1 {
			break
		}
		w += g.Width
		n += len(g.Text)
	}
	return s[:n] + "…"
}

func boxSize(shape graph.Shape, label []string, sections [][]string, horizontal bool) (int, int) {
	lw, lh := widest(label), len(label)
	for _, s := range sections {
		lw = max(lw, widest(s))
		lh += 1 + len(s)
	}
	lh = max(lh, 1)
	switch shape {
	case graph.ShapeStart, graph.ShapeEnd:
		return 1, 1
	case graph.ShapeFork:
		if horizontal {
			return 1, 3
		}
		return 9, 1
	case graph.ShapeText:
		return max(lw, 1), lh
	case graph.ShapeSubroutine:
		return max(lw+6, 7), lh + 2
	case graph.ShapeCircle, graph.ShapeDoubleCircle:
		return max(lw+6, 7), lh + 2
	case graph.ShapeDatabase:
		return max(lw+4, 6), lh + 3
	case graph.ShapeDiamond:
		return max(lw+6, 7), lh + 2
	case graph.ShapeHexagon:
		return max(lw+4, 6), lh + 2
	case graph.ShapeParallelogram, graph.ShapeParallelogramAlt, graph.ShapeTrapezoid, graph.ShapeTrapezoidAlt, graph.ShapeAsymmetric:
		return max(lw+5, 7), lh + 2
	}
	return max(lw+4, 5), lh + 2
}
