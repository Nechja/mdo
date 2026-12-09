package deck

import (
	"encoding/base64"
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
	if st.meta.Look == lookZerocool {
		th = zerocool()
	}
	name := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
	target := exportPath(d.Path(), ext)
	fs := p.h.FS()
	done := p.h.Busy("Exporting slides to " + format)
	embed := p.embedder(st.dir)
	plugin.Async(p.h, func() (int, error) {
		deck := slide.Parse(lines)
		data, err := encode(slide.ExportHTML(deck, th, name, embed))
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

var embedTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".svg": "image/svg+xml", ".webp": "image/webp"}

func (p *Plugin) embedder(dir string) func(string) (string, bool) {
	fs := p.h.FS()
	if dir == "" {
		dir = p.h.VaultRoot()
	}
	return func(src string) (string, bool) {
		if remote(src) {
			return "", false
		}
		target := p.picturePath(dir, src)
		kind, ok := embedTypes[strings.ToLower(filepath.Ext(target))]
		if !ok {
			return "", false
		}
		info, err := fs.Stat(target)
		if err != nil || info.IsDir() || info.Size() > maxPictureBytes {
			return "", false
		}
		data, err := fs.ReadFile(target)
		if err != nil {
			return "", false
		}
		return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(data), true
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return itoa(n) + " " + noun + "s"
}
