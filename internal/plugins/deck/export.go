package deck

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/plugins/export/printer"
	"mdoffice/internal/plugins/export/vaultfile"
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
	remote, _ := p.exportOption("remote_images").(bool)
	p.exportSlides(d, ".pdf", "PDF", func(page string) ([]byte, error) {
		return printer.Print(browser, printer.WithBase(slide.Printing(page), dir), remote)
	})
}

func (p *Plugin) exportOption(key string) any {
	reader, ok := p.h.(plugin.OptionReader)
	if !ok {
		return nil
	}
	value, _ := reader.PluginOption("export", key)
	return value
}

func (p *Plugin) exportBrowser() string {
	chosen, _ := p.exportOption("browser").(string)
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
	root := vaultfile.Root(p.h.VaultRoot(), d.Path())
	if err := p.checkWrite(target); err != nil {
		p.h.Toast(plugin.ToastWarn, "Not exporting to "+p.h.RelPath(target)+": "+reason(err))
		return
	}
	write := func() { p.writeSlides(lines, th, name, target, root, st.dir, format, encode) }
	if vaultfile.Exists(target) && !p.ownExport(target) {
		p.h.Confirm(plugin.ConfirmOptions{
			Title: "Replace File?", Message: p.h.RelPath(target) + " already exists and was not exported from this presentation.",
			Buttons: []plugin.Button{{Label: "Replace", Default: true}, {Label: "Cancel"}},
			OnChoice: func(i int) {
				if i == 0 {
					write()
				}
			},
		})
		return
	}
	write()
}

func (p *Plugin) checkWrite(target string) error {
	return vaultfile.Check(p.h.CheckDerivedWrite, p.h.VaultRoot(), target)
}

func reason(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	return err.Error()
}

func (p *Plugin) ownExport(target string) bool {
	if p.exported[target] {
		return true
	}
	if !strings.EqualFold(filepath.Ext(target), ".html") {
		return false
	}
	data, err := p.h.FS().ReadFile(target)
	return err == nil && strings.Contains(string(data[:min(len(data), 1024)]), `<meta name="generator" content="MDO Deck">`)
}

func (p *Plugin) writeSlides(lines []string, th *theme.Theme, name, target, root, dir, format string, encode func(page string) ([]byte, error)) {
	fs := p.h.FS()
	done := p.h.Busy("Exporting slides to " + format)
	refused := 0
	embed := p.embedder(root, dir, &refused)
	plugin.Async(p.h, func() (int, error) {
		if err := p.checkWrite(target); err != nil {
			return 0, err
		}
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
		p.exported[target] = true
		message := "Exported " + plural(count, "slide") + " to " + p.h.RelPath(target)
		if refused > 0 {
			p.h.Toast(plugin.ToastWarn, message+", "+plural(refused, "picture")+" left out: outside the vault or not a picture")
			return
		}
		p.h.Toast(plugin.ToastSuccess, message)
	})
}

const missingPicture = `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180" viewBox="0 0 320 180"><rect x="4" y="4" width="312" height="172" rx="10" fill="none" stroke="#888" stroke-width="3" stroke-dasharray="10 8"/><text x="160" y="96" font-family="sans-serif" font-size="18" fill="#888" text-anchor="middle">picture left out</text></svg>`

var missingPictureURI = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(missingPicture))

func (p *Plugin) embedder(root, dir string, refused *int) func(string) (string, bool) {
	if dir == "" {
		dir = root
	}
	return func(src string) (string, bool) {
		if remote(src) {
			return "", false
		}
		target := p.picturePath(dir, src)
		if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
			return "", false
		}
		data, mime, err := vaultfile.Picture(root, target, maxPictureBytes)
		if err != nil {
			*refused++
			return missingPictureURI, true
		}
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data), true
	}
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return itoa(n) + " " + noun + "s"
}
