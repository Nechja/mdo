package deck

import (
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/plugins/export/printer"
)

func exportPath(documentPath, ext string) string {
	slashed := filepath.ToSlash(documentPath)
	return strings.TrimSuffix(slashed, path.Ext(slashed)) + ext
}

func (p *Plugin) exportHTML(d plugin.Document) {
	p.exportSlides(d, ".html", "HTML", func(page string) ([]byte, error) { return []byte(page), nil })
}

func (p *Plugin) exportPDF(d plugin.Document) {
	browser := printer.Find(p.exportBrowser())
	if browser == "" {
		p.h.Toast(plugin.ToastWarn, "PDF export needs Chrome or Chromium on your PATH")
		return
	}
	dir := filepath.Dir(d.Path())
	p.exportSlides(d, ".pdf", "PDF", func(page string) ([]byte, error) {
		return printer.PDF(browser, printer.WithBase(slide.Printing(page), dir))
	})
}

func (p *Plugin) exportBrowser() string {
	reader, ok := p.h.(plugin.OptionReader)
	if !ok {
		return ""
	}
	value, _ := reader.PluginOption("export", "browser")
	chosen, _ := value.(string)
	return chosen
}

func (p *Plugin) exportSlides(d plugin.Document, ext, format string, encode func(page string) ([]byte, error)) {
	if d.Untitled() || d.Path() == "" {
		p.h.Toast(plugin.ToastWarn, "Save the presentation first, the "+format+" file is written next to it")
		p.h.PromptSaveAs(d)
		return
	}
	st := p.fresh(d)
	lines := st.lines
	th := p.h.Theme()
	if t, ok := p.deckTheme(st.meta); ok {
		th = t
	}
	name := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
	target := exportPath(d.Path(), ext)
	fs := p.h.FS()
	done := p.h.Busy("Exporting slides to " + format)
	plugin.Async(p.h, func() (int, error) {
		deck := slide.Parse(lines)
		data, err := encode(slide.ExportHTML(deck, th, name))
		if err != nil {
			return 0, err
		}
		return len(deck.Slides), fs.WriteFile(target, data)
	}, func(count int, err error) {
		done()
		if err != nil {
			p.report("Export to "+format, err)
			return
		}
		p.h.Toast(plugin.ToastSuccess, "Exported "+plural(count, "slide")+" to "+p.h.RelPath(target))
	})
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return itoa(n) + " " + noun + "s"
}
