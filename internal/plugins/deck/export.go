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
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

func exportPath(vaultRoot, exportsFolder, documentPath, ext string) string {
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
	style, _ := p.exportOption("slides_pdf_style").(string)
	p.exportSlides(d, slideExport{ext: ".pdf", format: "PDF", offline: !remote, light: style != "theme", encode: func(page string) ([]byte, error) {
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
	light       bool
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
	if e.light {
		th = p.lightTheme(th)
	}
	name := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
	target := exportPath(p.h.VaultRoot(), p.h.Settings().Notes.ExportsDir(), d.Path(), e.ext)
	if folder := plugin.ChosenExportFolder(p.h); folder != "" {
		target = path.Join(folder, name+e.ext)
	}
	root := p.h.VaultFiles().Root(p.h.VaultRoot(), d.Path())
	if err := p.checkWrite(target); err != nil {
		p.h.Toast(plugin.ToastWarn, "Not exporting to "+p.h.RelPath(target)+": "+reason(err))
		return
	}
	expand := p.expandSlides(st.path, st.dir)
	write := func() { p.writeSlides(lines, expand, th, name, target, root, st.dir, e) }
	if p.h.VaultFiles().Exists(target) && !p.ownExport(target) {
		p.h.Confirm(plugin.ConfirmOptions{
			Title: "Replace File?", Message: path.Base(target) + " already exists and was not exported from this presentation.",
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

func (p *Plugin) writeSlides(lines []string, expand func([]string) []string, th *theme.Theme, name, target, root, dir string, e slideExport) {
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
		deck := slide.ParseExpanded(lines, p.numbers(), expand)
		data, err := e.encode(slide.ExportHTML(deck, th, name, embed))
		if err != nil {
			return 0, err
		}
		return len(deck.Slides), fs.WriteFile(target, data)
	}, func(_ int, err error) {
		done()
		if err != nil {
			p.report("Export to "+format, err)
			return
		}
		p.exported[target] = true
		var warnings []string
		if n := len(notes.refused); n > 0 {
			warnings = append(warnings, plural(n, "picture")+" left out: outside the notes folder or not a picture")
		}
		if e.offline && notes.web {
			warnings = append(warnings, "web pictures not loaded")
		}
		message, level := plugin.ExportedMessage(target, warnings)
		plugin.ToastExported(p.h, level, message, target)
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

func (p *Plugin) lightTheme(th *theme.Theme) *theme.Theme {
	if !th.Dark {
		return th
	}
	if light, ok := p.h.Themes().Counterpart(th.ID); ok {
		return light
	}
	if light, ok := p.h.Themes().Get("rainbow-light"); ok {
		return light
	}
	return th
}
