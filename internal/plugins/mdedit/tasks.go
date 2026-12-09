package mdedit

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type checkbox struct {
	line int
}

func (checkbox) PlainClick() bool { return true }

var unstyled = &draw.Style{}

func (p *Plugin) registerTasks() {
	p.h.AddDecorator(checkboxSpans)
	p.h.AddClickHandler(p.clickCheckbox)
}

func checkboxSpans(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	for _, span := range d.Markdown().Line(line) {
		if span.Kind == markdown.KindTaskUnchecked || span.Kind == markdown.KindTaskChecked {
			out.Spans = append(out.Spans, plugin.SpanDecoration{Start: span.Start, End: span.End, Style: unstyled, Tag: checkbox{line: line}})
		}
	}
	return out
}

func (p *Plugin) clickCheckbox(e plugin.ClickEvent) bool {
	if e.Ctrl || e.Alt || e.Shift {
		return false
	}
	for _, tag := range e.Tags {
		box, ok := tag.(checkbox)
		if !ok {
			continue
		}
		it := parseItem(e.Doc.Buffer().Line(box.line))
		if !it.hasTask() {
			return false
		}
		mark := "x"
		if e.Doc.Buffer().Line(box.line)[it.taskStart+1] != ' ' {
			mark = " "
		}
		at := buffer.Range{Start: buffer.Pos{Line: box.line, Col: it.taskStart + 1}, End: buffer.Pos{Line: box.line, Col: it.taskStart + 2}}
		p.report("Toggle task", e.Doc.Apply([]buffer.Edit{{Range: at, Text: mark}}))
		return true
	}
	return false
}
