package mdedit

import (
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerBlockCommands() {
	p.command("mdedit.heading-increase", "Increase Heading Level", "Format", func(d plugin.Document) {
		p.changeHeadings(d, func(level int) int { return min(level+1, 6) })
	}, "alt+=")
	p.command("mdedit.heading-decrease", "Decrease Heading Level", "Format", func(d plugin.Document) {
		p.changeHeadings(d, func(level int) int { return max(level-1, 0) })
	}, "alt+-")
	for level := 1; level <= 6; level++ {
		p.command("mdedit.heading-"+strconv.Itoa(level), "Heading "+strconv.Itoa(level), "Format", func(d plugin.Document) {
			p.changeHeadings(d, func(int) int { return level })
		})
	}
	p.command("mdedit.paragraph", "Paragraph", "Format", func(d plugin.Document) {
		p.changeHeadings(d, func(int) int { return 0 })
	})
	p.command("mdedit.bullet-list", "Bullet List", "Format", func(d plugin.Document) { p.toggleList(d, markdown.ListBullet) })
	p.command("mdedit.numbered-list", "Numbered List", "Format", func(d plugin.Document) { p.toggleList(d, markdown.ListOrdered) })
	p.command("mdedit.task-list", "Task List", "Format", func(d plugin.Document) { p.toggleList(d, markdown.ListTask) })
	p.command("mdedit.blockquote", "Blockquote", "Format", func(d plugin.Document) { p.transformLines(d, markdown.ToggleQuote) })
	p.command("mdedit.toggle-task", "Toggle Task Checkbox", "Format", p.toggleTasks, "alt+q")
	p.command("mdedit.code-block", "Code Block", "Format", p.toggleCodeBlock)
}

func isSetext(d plugin.Document, line int) bool {
	b := d.Buffer()
	return d.Markdown().HeadingLevel(line) > 0 && markdown.LineHeadingLevel(b.Line(line)) == 0 &&
		line+1 < b.LineCount() && d.Markdown().Info(line+1).Block == markdown.BlockSetextUnderline
}

func (p *Plugin) changeHeadings(d plugin.Document, change func(level int) int) {
	b := d.Buffer()
	first, last := selectedLines(b)
	sel := b.Selection()
	dr := newDraft(b)
	var removed []int
	for i := last; i >= first; i-- {
		line := b.Line(i)
		if structural(d, i) || d.Markdown().Info(i).Block == markdown.BlockSetextUnderline || first != last && strings.TrimSpace(line) == "" {
			continue
		}
		if isSetext(d, i) {
			dr.remove(i+1, i+1)
			removed = append(removed, i+1)
		}
		dr.set(i, markdown.SetHeading(line, change(d.Markdown().HeadingLevel(i))))
	}
	move := func(pos buffer.Pos) buffer.Pos {
		original := pos.Line
		for _, gone := range removed {
			if gone <= original {
				pos.Line--
			}
		}
		if slices.Contains(removed, original) {
			return buffer.Pos{Line: pos.Line, Col: len(dr.Line(pos.Line))}
		}
		pos.Col = mapCol(b.Line(original), dr.Line(pos.Line), pos.Col)
		return pos
	}
	p.commit(d, dr, buffer.Selection{Anchor: move(sel.Anchor), Head: move(sel.Head)})
}

func (p *Plugin) transformLines(d plugin.Document, transform func(lines []string) []string) {
	b := d.Buffer()
	first, last := selectedLines(b)
	lines := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		lines = append(lines, b.Line(i))
	}
	dr := newDraft(b)
	dr.replace(markdown.Edit{First: first, Last: last, Lines: transform(lines)})
	dr.renumberAround(first)
	dr.renumberAround(last)
	sel := b.Selection()
	move := func(pos buffer.Pos) buffer.Pos {
		pos.Col = mapCol(b.Line(pos.Line), dr.Line(pos.Line), pos.Col)
		return pos
	}
	p.commit(d, dr, buffer.Selection{Anchor: move(sel.Anchor), Head: move(sel.Head)})
}

var blankLineMarkers = map[markdown.ListKind]string{markdown.ListBullet: "- ", markdown.ListOrdered: "1. ", markdown.ListTask: "- [ ] "}

func (p *Plugin) toggleList(d plugin.Document, kind markdown.ListKind) {
	b := d.Buffer()
	if first, last := selectedLines(b); first == last && strings.TrimSpace(b.Line(first)) == "" {
		p.startList(d, first, blankLineMarkers[kind])
		return
	}
	p.transformLines(d, func(lines []string) []string { return markdown.ToggleList(lines, kind) })
}

func (p *Plugin) startList(d plugin.Document, line int, marker string) {
	dr := newDraft(d.Buffer())
	text := dr.Line(line) + marker
	dr.set(line, text)
	dr.renumberAround(line)
	p.commit(d, dr, caret(buffer.Pos{Line: line, Col: len(dr.Line(line))}))
}

func (p *Plugin) toggleTasks(d plugin.Document) {
	p.transformLines(d, func(lines []string) []string {
		out := make([]string, len(lines))
		for i, line := range lines {
			out[i] = line
			if strings.TrimSpace(line) != "" || len(lines) == 1 {
				out[i] = markdown.ToggleTask(line)
			}
		}
		return out
	})
}

type fenceSpan struct {
	open, closing int
	closed        bool
}

func fenceAround(d plugin.Document, line int) (fenceSpan, bool) {
	md := d.Markdown()
	count := d.Buffer().LineCount()
	open := line
	switch md.Info(line).Block {
	case markdown.BlockFence:
		if md.StartState(line).Mode() == markdown.ModeFence {
			open = line - 1
		}
	case markdown.BlockCode:
	default:
		return fenceSpan{}, false
	}
	for open >= 0 && md.Info(open).Block == markdown.BlockCode {
		open--
	}
	if open < 0 || md.Info(open).Block != markdown.BlockFence || md.StartState(open).Mode() == markdown.ModeFence {
		return fenceSpan{}, false
	}
	closing := open + 1
	for closing < count && md.Info(closing).Block == markdown.BlockCode {
		closing++
	}
	closed := closing < count && md.Info(closing).Block == markdown.BlockFence
	return fenceSpan{open: open, closing: closing, closed: closed}, true
}

func fenceFor(lines []string) string {
	longest := 0
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " ")
		run := len(trimmed) - len(strings.TrimLeft(trimmed, "`"))
		longest = max(longest, run)
	}
	return strings.Repeat("`", max(3, longest+1))
}

func (p *Plugin) toggleCodeBlock(d plugin.Document) {
	b := d.Buffer()
	first, last := selectedLines(b)
	if span, ok := fenceAround(d, first); ok {
		p.removeFence(d, span)
		return
	}
	p.fenceLines(d, first, last, "")
}

func (p *Plugin) removeFence(d plugin.Document, span fenceSpan) {
	b := d.Buffer()
	dr := newDraft(b)
	if span.closed {
		dr.remove(span.closing, span.closing)
	}
	if dr.Len() == 1 {
		dr.set(span.open, "")
	} else {
		dr.remove(span.open, span.open)
	}
	sel := b.Selection()
	move := func(pos buffer.Pos) buffer.Pos {
		switch {
		case pos.Line == span.open || span.closed && pos.Line == span.closing:
			pos.Col = 0
		}
		if span.closed && pos.Line >= span.closing {
			pos.Line--
		}
		if pos.Line > span.open {
			pos.Line--
		}
		pos.Line = max(0, min(pos.Line, dr.Len()-1))
		return pos
	}
	p.commit(d, dr, buffer.Selection{Anchor: move(sel.Anchor), Head: move(sel.Head)})
}

func (p *Plugin) fenceLines(d plugin.Document, first, last int, language string) {
	b := d.Buffer()
	lines := make([]string, 0, last-first+1)
	for i := first; i <= last; i++ {
		lines = append(lines, b.Line(i))
	}
	fence := fenceFor(lines)
	sel := b.Selection()
	if sel.Empty() && strings.TrimSpace(lines[0]) != "" || !sel.Empty() {
		dr := newDraft(b)
		dr.insert(last+1, fence)
		dr.insert(first, fence+language)
		sel.Anchor.Line++
		sel.Head.Line++
		p.commit(d, dr, sel)
		return
	}
	p.insertBlock(d, []string{fence + language, "", fence}, func(at int) buffer.Selection {
		return caret(buffer.Pos{Line: at + 1})
	})
}

func (p *Plugin) insertBlock(d plugin.Document, block []string, selection func(at int) buffer.Selection) int {
	b := d.Buffer()
	line := b.Cursor().Line
	dr := newDraft(b)
	at := line
	if strings.TrimSpace(b.Line(line)) == "" {
		dr.replace(markdown.Edit{First: line, Last: line, Lines: block})
	} else {
		at = line + 1
		dr.insert(at, block...)
	}
	if end := at + len(block); end < dr.Len() && strings.TrimSpace(dr.Line(end)) != "" {
		dr.insert(end, "")
	}
	if at > 0 && strings.TrimSpace(dr.Line(at-1)) != "" {
		dr.insert(at, "")
		at++
	}
	p.commit(d, dr, selection(at))
	return at
}
