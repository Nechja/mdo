package deck

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/printpage"
	"mdoffice/internal/core/safeurl"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

const exportsFolder = "exports"

func exportPath(vaultRoot, documentPath, ext string) string {
	slashed := filepath.ToSlash(documentPath)
	stem := strings.TrimSuffix(slashed, path.Ext(slashed))
	rel, err := filepath.Rel(vaultRoot, documentPath)
	if vaultRoot == "" || err != nil || rel == ".." || strings.HasPrefix(filepath.ToSlash(rel), "../") {
		return stem + ext
	}
	rel = filepath.ToSlash(rel)
	return path.Join(filepath.ToSlash(vaultRoot), exportsFolder, strings.TrimSuffix(rel, path.Ext(rel))+ext)
}

func (p *Plugin) exportHTML(d plugin.Document) {
	p.exportSlides(d, slideExport{ext: ".html", format: "HTML", encode: func(page string) ([]byte, error) { return []byte(page), nil }})
}

func (p *Plugin) exportPDF(d plugin.Document) {
	browser := p.h.Printer().Browser(p.exportBrowser())
	if browser == "" {
		p.h.Toast(plugin.ToastWarn, "PDF export needs Chrome or Chromium on your PATH")
		return
	}
	dir := filepath.Dir(d.Path())
	remote, _ := p.exportOption("remote_images").(bool)
	p.exportSlides(d, slideExport{ext: ".pdf", format: "PDF", offline: !remote, encode: func(page string) ([]byte, error) {
		return p.h.Printer().PDF(browser, printpage.WithBase(slide.Printing(page), dir), remote)
	}})
}

func (p *Plugin) exportOption(key string) any {
	value, _ := p.h.OptionsOf("export").Value(key)
	return value
}

func (p *Plugin) exportBrowser() string {
	chosen, _ := p.exportOption("browser").(string)
	return chosen
}

type slideExport struct {
	ext, format string
	offline     bool
	encode      func(page string) ([]byte, error)
}

type pictureNotes struct {
	refused map[string]bool
	web     bool
}

func (p *Plugin) exportSlides(d plugin.Document, e slideExport) {
	format := e.format
	if d.Untitled() || d.Path() == "" {
		p.h.Toast(plugin.ToastWarn, "Save the presentation first, then export it to "+format)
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
	target := exportPath(p.h.VaultRoot(), d.Path(), e.ext)
	root := p.h.VaultFiles().Root(p.h.VaultRoot(), d.Path())
	if err := p.checkWrite(target); err != nil {
		p.h.Toast(plugin.ToastWarn, "Not exporting to "+p.h.RelPath(target)+": "+reason(err))
		return
	}
	write := func() { p.writeSlides(lines, th, name, target, root, st.dir, e) }
	if p.h.VaultFiles().Exists(target) && !p.ownExport(target) {
		p.h.Confirm(plugin.ConfirmOptions{
			Title: "Replace File?", Message: p.h.RelPath(target) + " already exists and was not exported from this presentation.",
			Buttons: []plugin.Button{{Label: "Replace", Danger: true}, {Label: "Cancel", Default: true}},
			OnChoice: func(i int) {
				if i != 0 {
					p.h.SetStatusMessage("Export cancelled")
					return
				}
				write()
			},
		})
		return
	}
	write()
}

func (p *Plugin) checkWrite(target string) error {
	return p.h.VaultFiles().CheckTarget(p.h.CheckDerivedWrite, p.h.VaultRoot(), target)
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

func (p *Plugin) writeSlides(lines []string, th *theme.Theme, name, target, root, dir string, e slideExport) {
	fs := p.h.FS()
	format := e.format
	done := p.h.Busy("Exporting slides to " + format)
	notes := &pictureNotes{refused: map[string]bool{}}
	embed := p.embedder(root, dir, notes)
	plugin.Async(p.h, func() (int, error) {
		if err := fs.MkdirAll(path.Dir(target)); err != nil {
			return 0, err
		}
		if err := p.checkWrite(target); err != nil {
			return 0, err
		}
		deck := slide.Parse(lines)
		data, err := e.encode(slide.ExportHTML(deck, th, name, embed))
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
		var warnings []string
		if n := len(notes.refused); n > 0 {
			warnings = append(warnings, plural(n, "picture")+" left out: outside the vault or not a picture")
		}
		if e.offline && notes.web {
			warnings = append(warnings, "web pictures not loaded")
		}
		message, level := "Exported "+plural(count, "slide")+" to "+p.h.RelPath(target), plugin.ToastSuccess
		if len(warnings) > 0 {
			joined := strings.Join(warnings, "; ")
			message, level = strings.ToUpper(joined[:1])+joined[1:]+". "+message, plugin.ToastWarn
		}
		p.h.ToastWithAction(level, message, plugin.ToastAction{Label: "Copy Path", Run: func() { p.h.CopyText(filepath.FromSlash(target)) }})
	})
}

const missingPicture = `<svg xmlns="http://www.w3.org/2000/svg" width="320" height="180" viewBox="0 0 320 180"><rect x="4" y="4" width="312" height="172" rx="10" fill="none" stroke="#888" stroke-width="3" stroke-dasharray="10 8"/><text x="160" y="96" font-family="sans-serif" font-size="18" fill="#888" text-anchor="middle">picture left out</text></svg>`

var missingPictureURI = "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(missingPicture))

func (p *Plugin) embedder(root, dir string, notes *pictureNotes) func(string) (string, bool) {
	if dir == "" {
		dir = root
	}
	return func(src string) (string, bool) {
		if remote(src) {
			notes.web = notes.web || safeurl.Remote(src)
			return "", false
		}
		target := p.picturePath(dir, src)
		if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
			return "", false
		}
		data, mime, err := p.h.VaultFiles().Picture(root, target, maxPictureBytes)
		if err != nil {
			notes.refused[target] = true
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

var documentExports = []string{"export.html", "export.html-theme", "export.html-neutral", "export.text", "export.pdf", "export.copy-html", "export.copy-text"}

func (p *Plugin) pickExport(d plugin.Document) {
	items := []plugin.PickItem{
		{Label: "Slides (PDF)", Detail: "one landscape page per slide", Section: "Slides", Icon: icons.Deck, HasIcon: true, Data: cmdExportPDF},
		{Label: "Slides (HTML)", Detail: "the presentation in a browser, F for full screen", Section: "Slides", Icon: icons.Deck, HasIcon: true, Data: cmdExportHTML},
	}
	titles := map[string]string{}
	for _, c := range p.h.Commands() {
		titles[c.ID] = c.Title
	}
	for _, id := range documentExports {
		if title, ok := titles[id]; ok && p.h.CommandEnabled(id) {
			items = append(items, plugin.PickItem{Label: strings.TrimSuffix(title, "…"), Detail: "as a document", Section: "Document", Icon: icons.File, HasIcon: true, Data: id})
		}
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Export " + d.Name(), Placeholder: "Slides or document format", Items: items,
		OnAccept: func(item plugin.PickItem) { p.h.RunCommand(item.Data.(string)) },
	})
}
