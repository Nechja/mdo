package mermaid

import (
	"math"
	"strconv"
	"strings"

	"mdoffice/internal/core/diagram/graph"
)

func (p *parser) pie(header int) {
	pie := &graph.PieModel{}
	p.d.Pie = pie
	head := strings.Fields(p.lines[header])[1:]
	for k := 0; k < len(head); k++ {
		switch head[k] {
		case "showData":
			pie.ShowData = true
		case "title":
			p.d.Title = cleanLabel(strings.Join(head[k+1:], " "))
			k = len(head)
		}
	}
	for i := header + 1; i < len(p.lines); i++ {
		if p.comment(i) {
			continue
		}
		line := p.lines[i]
		text := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(stripInlineComment(line)), ";"))
		if text == "" {
			continue
		}
		p.src.add(Statement{Line: i, Kind: StmtOther, Span: Span{leadingSpace(line), trimRightSpace(line, len(line))}})
		switch word := firstWord(text); word {
		case "title":
			p.d.Title = cleanLabel(text[len(word):])
			continue
		case "showData":
			pie.ShowData = true
			continue
		case "accTitle:", "accDescr:":
			continue
		}
		colon := strings.LastIndexByte(text, ':')
		if !strings.HasPrefix(text, `"`) || colon < 0 {
			p.problem(i, leadingSpace(line), `expected a slice like "Dogs" : 42`)
			continue
		}
		label := strings.TrimSpace(text[:colon])
		if len(label) < 2 || !strings.HasSuffix(label, `"`) {
			p.problem(i, leadingSpace(line), "the slice name is missing its closing quote")
			continue
		}
		value, err := strconv.ParseFloat(strings.TrimSpace(text[colon+1:]), 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			p.problem(i, strings.LastIndexByte(line, ':')+1, "a slice value must be a positive number")
			continue
		}
		pie.Slices = append(pie.Slices, graph.Slice{Label: cleanLabel(label), Value: value})
	}
}
