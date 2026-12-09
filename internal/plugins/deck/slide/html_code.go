package slide

import (
	"mdoffice/internal/core/diagram"
	"strconv"
	"strings"

	"mdoffice/internal/core/markdown"
)

func markSteps(b Block) [][]int {
	if len(b.Marks) == 0 {
		return nil
	}
	steps := make([][]int, len(b.Code))
	for g, group := range b.Marks {
		for _, n := range group {
			if n < 1 || n > len(b.Code) {
				continue
			}
			at := b.Step + g
			if k := len(steps[n-1]); k == 0 || steps[n-1][k-1] != at {
				steps[n-1] = append(steps[n-1], at)
			}
		}
	}
	return steps
}

func joinInts(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, " ")
}

func hasInt(ns []int, n int) bool {
	for _, x := range ns {
		if x == n {
			return true
		}
	}
	return false
}

func (w *htmlWriter) code(b Block, attr string) {
	if Diagram(b) {
		if svg := diagram.SVG(codeLines(b), diagram.SVGOptions{CSS: true}); svg != "" {
			w.printf("<figure class=\"diagram\"%s>%s</figure>\n", attr, svg)
			return
		}
	}
	steps := markSteps(b)
	if steps == nil {
		w.printf("<pre%s>", attr)
	} else {
		focus := ""
		for _, s := range steps {
			if hasInt(s, b.Step) {
				focus = " focus"
				break
			}
		}
		w.printf("<pre class=\"marked%s\"%s data-marks=\"%d-%d\">", focus, attr, b.Step, b.Step+len(b.Marks)-1)
	}
	if b.Lang != "" {
		w.printf("<span class=\"lang\">%s</span>", esc(b.Lang))
	}
	w.b.WriteString("<code>")
	for i, line := range b.Code {
		if i > 0 {
			w.b.WriteByte('\n')
		}
		switch {
		case steps == nil:
			w.b.WriteString(`<span class="line">`)
		case len(steps[i]) == 0:
			w.b.WriteString(`<span class="line">`)
		default:
			on := ""
			if hasInt(steps[i], b.Step) {
				on = " on"
			}
			w.printf("<span class=\"line mark%s\" data-on=\"%s\">", on, joinInts(steps[i]))
		}
		for _, r := range line {
			if class := markdown.CodeClassOf(r.Kind); class != "" {
				w.printf("<span class=\"%s\">%s</span>", class, esc(r.Text))
				continue
			}
			w.b.WriteString(esc(r.Text))
		}
		w.b.WriteString("</span>")
	}
	w.b.WriteString("</code></pre>\n")
}

func slideSteps(s *Slide) int {
	steps := max(1, s.Steps)
	for _, b := range s.Blocks {
		if b.Kind == BlockCode && len(b.Marks) > 1 {
			steps = max(steps, b.Step+len(b.Marks))
		}
	}
	return steps
}
