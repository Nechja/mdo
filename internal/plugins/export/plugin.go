package export

import (
	"strings"

	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const ID = "export"

type Plugin struct {
	h plugin.Host
}

func New() *Plugin { return &Plugin{} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Export", Description: "Export documents to HTML, plain text and PDF"}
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
	kind    formatKind
	command string
	title   string
	label   string
	ext     string
	icon    icons.Name
}

func (f format) asksForPath() bool { return f.kind != formatCopyHTML && f.kind != formatCopyText }

func (f format) commandTitle() string {
	if f.asksForPath() {
		return f.title + "…"
	}
	return f.title
}

var formats = []format{
	{formatHTML, "export.html", "Export as HTML", "HTML, print-friendly light", ".html", icons.Write},
	{formatThemeHTML, "export.html-theme", "Export as HTML in App Theme", "HTML in app theme", ".html", icons.Code},
	{formatNeutralHTML, "export.html-neutral", "Export as Neutral HTML", "HTML, neutral black on white", ".html", icons.Text},
	{formatText, "export.text", "Export as Plain Text", "Plain text", ".txt", icons.Text},
	{formatPDF, "export.pdf", "Export as PDF (via Browser)", "PDF (via browser)", ".pdf", icons.File},
	{formatCopyHTML, "export.copy-html", "Copy as HTML", "Copy as HTML", "", icons.Code},
	{formatCopyText, "export.copy-text", "Copy as Plain Text", "Copy as plain text", "", icons.Text},
}

func (f format) copies() bool { return f.kind == formatCopyHTML || f.kind == formatCopyText }

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.declareOptions()
	h.AddCommand(plugin.Command{
		ID: "export.open", Title: "Export…", Category: "File",
		Enabled: p.hasDocument, Run: p.openChooser,
	})
	direct := make([]plugin.MenuItem, 0, len(formats))
	for _, f := range formats {
		h.AddCommand(plugin.Command{
			ID: f.command, Title: f.commandTitle(), Category: "File",
			Enabled: func() bool { return p.available(f) },
			Run:     func() { p.start(f) },
		})
		if f.kind == formatCopyHTML {
			direct = append(direct, plugin.Separator())
		}
		direct = append(direct, plugin.CommandItem(f.command))
	}
	direct = append(direct, plugin.Separator(), plugin.CommandItem(compileCommand))
	h.AddCommand(plugin.Command{
		ID: compileCommand, Title: compileTitle + "…", Category: "File",
		Run: p.compileFolder,
	})
	h.AddMenuItems(plugin.MenuFile, 30, plugin.CommandItem("export.open"), plugin.Submenu("Export As", direct...))
	h.AddCommand(plugin.Command{
		ID: insertPageBreakCommand, Title: "Insert Page Break", Category: "Insert",
		Enabled: p.hasDocument, Run: p.insertPageBreak,
	})
	h.AddMenuItems(plugin.MenuInsert, 40, plugin.CommandItem(insertPageBreakCommand))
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
	b.MoveLineEnd(false)
	text := "\n\n" + pageBreakMarker + "\n\n"
	if strings.TrimSpace(b.Line(b.Cursor().Line)) == "" {
		text = pageBreakMarker + "\n\n"
	}
	b.InsertText(text)
	b.BreakUndo()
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
