package export

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const ID = "export"

type Plugin struct {
	h        plugin.Host
	exported map[string]bool
}

func New() *Plugin { return &Plugin{exported: map[string]bool{}} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Export", Description: "Export documents to HTML, plain text and PDF",
		Remembers: []string{optionLastFormat, optionLeftOut, optionSeen, optionCompileOrder}}
}

type formatKind int

const (
	formatHTML formatKind = iota
	formatThemeHTML
	formatNeutralHTML
	formatText
	formatPDF
	formatCopyHTML
	formatCopyText
)

type format struct {
	kind     formatKind
	command  string
	title    string
	label    string
	ext      string
	icon     icons.Name
	keywords []string
}

func (f format) commandTitle() string {
	if f.kind == formatPDF {
		return f.title + "…"
	}
	return f.title
}

var formats = []format{
	{formatHTML, "export.html", "Export as HTML", "HTML, print-friendly light", ".html", icons.Write, []string{"save as html", "web page"}},
	{formatThemeHTML, "export.html-theme", "Export as HTML in App Theme", "HTML in app theme", ".html", icons.Code, nil},
	{formatNeutralHTML, "export.html-neutral", "Export as Neutral HTML", "HTML, neutral black on white", ".html", icons.Text, nil},
	{formatText, "export.text", "Export as Plain Text", "Plain text", ".txt", icons.Text, nil},
	{formatPDF, "export.pdf", "Export as PDF", "PDF", ".pdf", icons.File, []string{"print", "printer", "paper", "page size", "a4", "letter"}},
	{formatCopyHTML, "export.copy-html", "Copy as HTML", "Copy as HTML", "", icons.Code, nil},
	{formatCopyText, "export.copy-text", "Copy as Plain Text", "Copy as plain text", "", icons.Text, nil},
}

func (f format) copies() bool { return f.kind == formatCopyHTML || f.kind == formatCopyText }

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.declareOptions()
	h.AddCommand(plugin.Command{
		ID: "export.open", Title: "Export…", Category: "File", Keywords: []string{"export", "slides", "save as", "handout"},
		Enabled: p.hasDocument, Run: func() { p.openChooser(-1) },
	})
	direct := make([]plugin.MenuItem, 0, len(formats))
	for _, f := range formats {
		run := func() { p.start(f) }
		if f.kind == formatPDF {
			run = func() { p.openChooser(formatPDF) }
		}
		h.AddCommand(plugin.Command{
			ID: f.command, Title: f.commandTitle(), Category: "File", Keywords: f.keywords,
			Enabled: func() bool { return p.available(f) },
			Run:     run,
		})
		if f.kind == formatCopyHTML {
			direct = append(direct, plugin.Separator())
		}
		direct = append(direct, plugin.CommandItem(f.command))
	}
	direct = append(direct, plugin.Separator(), plugin.CommandItem(compileCommand))
	h.AddCommand(plugin.Command{
		ID: compileCommand, Title: compileTitle + "…", Category: "File", Keywords: []string{"title page", "book", "chapters", "combine", "thesis", "manuscript", "pdf", "combine notes"},
		Run: p.compileFolder,
	})
	h.AddMenuItems(plugin.MenuFile, 30, plugin.CommandItem("export.open"), plugin.Submenu("Export As", direct...))
	h.AddCommand(plugin.Command{
		ID: insertPageBreakCommand, Title: "Insert Page Break", Category: "Insert",
		Enabled: p.hasDocument, Run: p.insertPageBreak,
	})
	h.AddMenuItems(plugin.MenuInsert, 40, plugin.MenuItem{Command: insertPageBreakCommand, Title: "Page Break"})
	exported := func() bool { return plugin.LastExport(h) != "" }
	h.AddCommand(plugin.Command{
		ID: "export.open-last", Title: "Open Last Export", Category: "File",
		Enabled: exported, Run: func() { plugin.OpenExported(h, plugin.LastExport(h)) },
	})
	h.AddCommand(plugin.Command{
		ID: "export.open-folder", Title: "Open Exports Folder", Category: "File", Keywords: []string{"exports folder", "handouts"},
		Run: p.openExportsFolder,
	})
	h.AddCommand(plugin.Command{
		ID: "export.copy-last-path", Title: "Copy Path of Last Export", Category: "File",
		Enabled: exported, Run: func() { plugin.CopyExportedPath(h, plugin.LastExport(h)) },
	})
	h.AddDecorator(p.decoratePageBreak)
}

const (
	insertPageBreakCommand = "export.insert-page-break"
	pageBreakMarker        = "<!-- pagebreak -->"
)

func (p *Plugin) insertPageBreak() {
	doc := p.h.ActiveDocument()
	if doc == nil {
		return
	}
	b := doc.Buffer()
	b.BreakUndo()
	defer b.BreakUndo()
	at := b.Cursor()
	line := b.Line(at.Line)
	switch {
	case strings.TrimSpace(line) == "" && at.Line > 0 && isHeading(b.Line(at.Line-1)) && contentAbove(b, at.Line-1):
		b.MoveTo(buffer.Pos{Line: at.Line - 1}, false)
		text := pageBreakMarker + "\n\n"
		if at.Line > 1 && strings.TrimSpace(b.Line(at.Line-2)) != "" {
			text = "\n" + text
		}
		b.InsertText(text)
		b.MoveTo(buffer.Pos{Line: at.Line + strings.Count(text, "\n")}, false)
	case strings.TrimSpace(line) == "":
		b.MoveLineEnd(false)
		b.InsertText(pageBreakMarker + "\n\n")
	case at.Col == 0 || isHeading(line) && contentAbove(b, at.Line):
		b.MoveTo(buffer.Pos{Line: at.Line}, false)
		text := pageBreakMarker + "\n\n"
		if at.Line > 0 && strings.TrimSpace(b.Line(at.Line-1)) != "" {
			text = "\n" + text
		}
		b.InsertText(text)
	default:
		b.MoveLineEnd(false)
		b.InsertText("\n\n" + pageBreakMarker + "\n\n")
	}
}

func (p *Plugin) decoratePageBreak(d plugin.Document, line int) plugin.LineDecorations {
	b := d.Buffer()
	text := b.Line(line)
	if b.Cursor().Line == line || strings.TrimSpace(text) != pageBreakMarker {
		return plugin.LineDecorations{}
	}
	hidden := p.h.Style(theme.EditorBG)
	hidden.FG = hidden.BG
	hidden.Attr |= draw.Conceal
	return plugin.LineDecorations{
		Inline: []plugin.InlineText{{Col: 0, Text: "── page break ──", Role: theme.TextMuted}},
		Spans:  []plugin.SpanDecoration{{Start: 0, End: len(text), Style: &hidden, Priority: plugin.LayerSearchActive + 1}},
	}
}

func (p *Plugin) hasDocument() bool { return p.h.ActiveDocument() != nil }

func (p *Plugin) available(f format) bool {
	if !p.hasDocument() {
		return false
	}
	return f.kind != formatPDF || p.browser() != ""
}

func (p *Plugin) browser() string { return p.h.Printer().Browser(p.stringOption("browser", "")) }

func (p *Plugin) stringOption(key, fallback string) string {
	return p.h.Options().String(key, fallback)
}

func (p *Plugin) boolOption(key string, fallback bool) bool {
	return p.h.Options().Bool(key, fallback)
}

func (p *Plugin) intOption(key string, fallback, lo, hi int) int {
	v, ok := p.h.Options().Value(key)
	if !ok {
		return fallback
	}
	n := fallback
	switch value := v.(type) {
	case int64:
		n = int(value)
	case int:
		n = value
	case float64:
		n = int(value)
	}
	return min(hi, max(lo, n))
}

func (p *Plugin) keepBreaks() bool { return p.boolOption("line_breaks", false) }

func (p *Plugin) wrapWidth() int { return p.intOption("wrap", 80, minWrapWidth, 400) }

func (p *Plugin) linkExtension() string {
	if strings.TrimPrefix(strings.ToLower(p.stringOption("link_extension", "html")), ".") == "md" {
		return "md"
	}
	return "html"
}

func (p *Plugin) openExportsFolder() {
	folder := plugin.ChosenExportFolder(p.h)
	if folder == "" {
		folder = p.exportsDir()
		if err := p.h.FS().MkdirAll(folder); err != nil {
			p.h.Toast(plugin.ToastError, p.failure(err, folder))
			return
		}
	}
	plugin.OpenExported(p.h, folder)
}

func isHeading(line string) bool {
	trimmed := strings.TrimLeft(line, "#")
	level := len(line) - len(trimmed)
	return level >= 1 && level <= 6 && (trimmed == "" || trimmed[0] == ' ' || trimmed[0] == '\t')
}

func contentAbove(b *buffer.Buffer, heading int) bool {
	start := 0
	if heading > 0 && strings.TrimSpace(b.Line(0)) == "---" {
		for i := 1; i < heading; i++ {
			if strings.TrimSpace(b.Line(i)) == "---" {
				start = i + 1
				break
			}
		}
	}
	for i := start; i < heading; i++ {
		if strings.TrimSpace(b.Line(i)) != "" {
			return true
		}
	}
	return false
}
