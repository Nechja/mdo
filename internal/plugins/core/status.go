package core

import (
	"fmt"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerStatus() {
	h := p.h
	withDoc := func(text func(d plugin.Document) string) func() string {
		return func() string {
			if d := h.ActiveDocument(); d != nil {
				return text(d)
			}
			return ""
		}
	}
	inWrite := func(text func(d plugin.Document) string) func() string {
		return withDoc(func(d plugin.Document) string {
			if h.ActiveViewID(d) != "" {
				return ""
			}
			return text(d)
		})
	}
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.file", Side: plugin.SideLeft, Priority: plugin.StatusPriorityFile, Shrinkable: true, Role: theme.StatusMode, HasRole: true,
		Text: p.fileStatusText,
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.theme", Side: plugin.SideRight, Priority: plugin.StatusPriorityTheme, Role: theme.StatusMuted, HasRole: true,
		Text:    func() string { return h.Icons().Glyph(icons.Palette) + " " + h.Theme().Name },
		OnClick: func() { h.RunCommand("view.theme-picker") },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.language", Side: plugin.SideRight, Priority: plugin.StatusPrioritySyntax,
		Text:    withDoc(p.markdownLanguageStatus),
		OnClick: func() { h.RunCommand("view.language") },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.language-code", Side: plugin.SideRight, Priority: plugin.StatusPriorityWordCount, Position: plugin.StatusPrioritySyntax,
		Text:    withDoc(codeLanguageStatus),
		OnClick: func() { h.RunCommand("view.language") },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.indent", Side: plugin.SideRight, Priority: plugin.StatusPriorityIndent,
		Text:    withDoc(indentStatusText),
		OnClick: func() { h.RunCommand("edit.indentation") },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.line-ending", Side: plugin.SideRight, Priority: plugin.StatusPriorityLineEnding,
		Text:    withDoc(lineEndingStatusText),
		OnClick: func() { h.RunCommand("edit.toggle-line-ending") },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.line-ending-mixed", Side: plugin.SideRight, Priority: plugin.StatusPriorityAnomaly, Position: plugin.StatusPriorityLineEnding,
		Role: theme.StatusAccent, HasRole: true,
		Text:    withDoc(func(d plugin.Document) string { return lineEndingStatus(d.Buffer(), true) }),
		OnClick: func() { h.RunCommand("edit.toggle-line-ending") },
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.selection", Side: plugin.SideRight, Priority: plugin.StatusPrioritySelection, Role: theme.StatusAccent, HasRole: true,
		Text:    inWrite(rememberedSelectionSummary(selectionSummary)),
		Compact: inWrite(rememberedSelectionSummary(compactSelectionSummary)),
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "core.cursor", Side: plugin.SideRight, Priority: plugin.StatusPriorityCursor,
		Text:    inWrite(cursorStatusText),
		OnClick: func() { h.RunCommand("go.line") },
	})
}

func (p *Plugin) fileStatusText() string {
	d := p.h.ActiveDocument()
	if d == nil {
		return "MDO"
	}
	name := d.Name()
	if !d.Untitled() {
		name = p.h.RelPath(d.Path())
	}
	if d.Modified() {
		return name + " " + p.h.Icons().Glyph(icons.Dirty)
	}
	return name
}

func (p *Plugin) markdownLanguageStatus(d plugin.Document) string {
	if !d.Markdown().IsMarkdown() || p.plainNotesFolder() {
		return ""
	}
	return markdown.LanguageLabel(d.Markdown().Language())
}

func codeLanguageStatus(d plugin.Document) string {
	if d.Markdown().IsMarkdown() {
		return ""
	}
	return markdown.LanguageLabel(d.Markdown().Language())
}

func indentStatusText(d plugin.Document) string {
	o := d.Buffer().Options()
	if prose(d) && !o.UseTabs && o.TabWidth == settings.Default().Editor.TabWidth {
		return ""
	}
	if !o.UseTabs && !prose(d) {
		return fmt.Sprintf("Spaces: %d", o.IndentWidth)
	}
	if !o.UseTabs {
		return fmt.Sprintf("Spaces: %d", o.TabWidth)
	}
	return fmt.Sprintf("Tabs: %d", o.TabWidth)
}

func lineEndingStatusText(d plugin.Document) string {
	if prose(d) && d.Buffer().LineEnding() != buffer.CRLF {
		return ""
	}
	return lineEndingStatus(d.Buffer(), false)
}

func cursorStatusText(d plugin.Document) string {
	b := d.Buffer()
	cur := b.Cursor()
	return fmt.Sprintf("Ln %d, Col %d", cur.Line+1, buffer.ColToGrapheme(b.Line(cur.Line), cur.Col)+1)
}

func prose(d plugin.Document) bool {
	return d.Markdown().IsMarkdown() || d.Markdown().Language() == markdown.LanguageText
}

func lineEndingStatus(b *buffer.Buffer, mixed bool) string {
	switch {
	case b.MixedLineEndings() != mixed:
		return ""
	case mixed:
		return "Mixed"
	}
	return lineEndingLabel(b.LineEnding())
}

func lineEndingLabel(e buffer.LineEnding) string {
	if e == buffer.CRLF {
		return "CRLF"
	}
	return "LF"
}

func rememberedSelectionSummary(summarise func(d plugin.Document) string) func(d plugin.Document) string {
	var (
		docID   int
		version uint64
		span    buffer.Range
		summary string
		known   bool
	)
	return func(d plugin.Document) string {
		b := d.Buffer()
		if !b.HasSelection() {
			known = false
			return ""
		}
		r := b.Selection().Range()
		if !known || docID != d.ID() || version != b.Version() || span != r {
			docID, version, span, known = d.ID(), b.Version(), r, true
			summary = summarise(d)
		}
		return summary
	}
}

func selectionSummary(d plugin.Document) string {
	lines, chars := selectionSize(d)
	switch {
	case chars < 0:
		return ""
	case lines > 1:
		return fmt.Sprintf("%d lines, %d chars selected", lines, chars)
	}
	return fmt.Sprintf("%d selected", chars)
}

func compactSelectionSummary(d plugin.Document) string {
	if _, chars := selectionSize(d); chars >= 0 {
		return fmt.Sprintf("%d selected", chars)
	}
	return ""
}

func selectionSize(d plugin.Document) (lines, chars int) {
	b := d.Buffer()
	if !b.HasSelection() {
		return 0, -1
	}
	r := b.Selection().Range()
	for line := r.Start.Line; line <= r.End.Line; line++ {
		text := b.Line(line)
		from, to := 0, len(text)
		if line == r.Start.Line {
			from = r.Start.Col
		}
		if line == r.End.Line {
			to = r.End.Col
		} else {
			chars++
		}
		if from < to {
			chars += buffer.GraphemeCount(text[from:to])
		}
	}
	return r.End.Line - r.Start.Line + 1, chars
}
