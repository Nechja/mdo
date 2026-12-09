package export

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type job struct {
	format  format
	lines   []string
	name    string
	docPath string
	baseDir string
	look    Look
	opts    Options
	wrap    int
	browser string
	printer ports.Printer
	remote  bool
	notes   *pictureNotes
}

type pictureNotes struct {
	refused map[string]bool
	web     bool
}

const maxPictureBytes = 64 << 20

type outcome struct {
	data []byte
	err  error
}

func (p *Plugin) start(f format) {
	doc := p.h.ActiveDocument()
	if doc == nil {
		return
	}
	p.startFrom(p.documentSource(doc), f)
}

func (p *Plugin) startFrom(src source, f format) {
	j := p.snapshot(src, f)
	if f.copies() {
		p.copy(j)
		return
	}
	if f.kind == formatPDF && j.browser == "" {
		p.h.Toast(plugin.ToastWarn, "PDF export needs Chrome or Chromium on your PATH")
		return
	}
	p.askPath(j, p.defaultTarget(src, f))
}

func (p *Plugin) snapshot(src source, f format) job {
	lines := src.lines
	if !src.expanded {
		lines = p.expandEmbeds(src.path, src.dir, lines)
	}
	j := job{
		format: f, lines: lines, name: src.name,
		docPath: src.path, baseDir: src.dir, wrap: p.wrapWidth(), browser: p.browser(), printer: p.h.Printer(),
		remote: p.boolOption("remote_images", false), notes: &pictureNotes{refused: map[string]bool{}},
		look: Look{Theme: p.lightTheme(), PrintFriendly: true},
	}
	switch f.kind {
	case formatThemeHTML:
		j.look = Look{Theme: p.h.Theme()}
	case formatNeutralHTML:
		j.look = Look{Theme: p.lightTheme(), Neutral: true}
	case formatPDF:
		j.look = pdfLook(p.lightTheme(), p.stringOption(optionPDFStyle, pdfNeutral))
	}
	j.look.Paper = p.paperSize()
	linkExt := p.linkExtension()
	j.opts = Options{
		Name: j.name, Title: src.title, LinkExt: linkExt, PixelScale: p.intOption("pixel_scale", 8, 1, 64), KeepBreaks: p.keepBreaks(),
		Resolve: p.resolver(src, linkExt), TOC: p.boolOption("toc", false), Missing: p.missing(src), Picture: p.pictureCheck(src, j.notes), Locate: p.locator(src), WebPicture: func() { j.notes.web = true },
	}
	if src.members != nil {
		j.opts.Within = p.within(src.members)
		j.opts.WithinFile = withinFolder(src.dir, src.members)
		j.opts.PlainLinks = p.stringOption(optionOutsideLinks, outsideText) == outsideText
		j.opts.TOC, j.opts.TitlePage = src.toc, src.titlePage
	}
	return j
}

func (p *Plugin) lightTheme() *theme.Theme {
	current := p.h.Theme()
	if !current.Dark {
		return current
	}
	if light, ok := p.h.Themes().Counterpart(current.ID); ok {
		return light
	}
	if light, ok := p.h.Themes().Get("rainbow-light"); ok {
		return light
	}
	return current
}

func (p *Plugin) resolver(src source, linkExt string) Resolver {
	v := p.h.Vault()
	root := p.h.VaultRoot()
	from, dir := src.path, src.dir
	return func(target, heading string) (string, bool) {
		if v == nil {
			return "", false
		}
		query := target
		if heading != "" {
			query += "#" + heading
		}
		resolved, ok := v.Resolve(from, query)
		if !ok || resolved == "" {
			return "", false
		}
		if !path.IsAbs(resolved) {
			resolved = path.Join(filepath.ToSlash(root), resolved)
		}
		rel, err := filepath.Rel(dir, resolved)
		if err != nil {
			return "", false
		}
		rel = filepath.ToSlash(rel)
		if vault.IsNote(resolved) && linkExt == "html" {
			rel = strings.TrimSuffix(rel, path.Ext(rel)) + ".html"
		}
		href := escapePath(rel)
		if heading != "" {
			href += "#" + slug(heading)
		}
		return href, true
	}
}

func (p *Plugin) pictureCheck(src source, notes *pictureNotes) func(href string) bool {
	dir, fsys := src.dir, p.h.FS()
	root := p.h.VaultRoot()
	if src.path != "" {
		root = p.h.VaultFiles().Root(root, src.path)
	}
	return func(href string) bool {
		file := href
		if cut := strings.IndexAny(file, "?#"); cut >= 0 {
			file = file[:cut]
		}
		if decoded, err := url.PathUnescape(file); err == nil {
			file = decoded
		}
		if file == "" {
			return true
		}
		target := filepath.FromSlash(file)
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.FromSlash(dir), target)
		}
		if _, err := fsys.Stat(target); errors.Is(err, fs.ErrNotExist) {
			return true
		}
		if _, _, err := p.h.VaultFiles().Picture(root, target, maxPictureBytes); err != nil {
			notes.refused[target] = true
			return false
		}
		return true
	}
}

func (p *Plugin) locator(src source) func(href string, wiki bool) string {
	dir, root, fsys := filepath.FromSlash(src.dir), p.h.VaultRoot(), p.h.FS()
	return func(href string, wiki bool) string {
		if urlScheme(href) != "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "//") {
			return href
		}
		cut := strings.IndexAny(href, "?#")
		if cut < 0 {
			cut = len(href)
		}
		file, suffix := href[:cut], href[cut:]
		if decoded, err := url.PathUnescape(file); err == nil {
			file = decoded
		}
		if file == "" {
			return href
		}
		for i, candidate := range mdlink.PictureCandidates(dir, root, filepath.FromSlash(file), wiki) {
			if _, err := fsys.Stat(candidate); err != nil {
				continue
			}
			rel, err := filepath.Rel(dir, candidate)
			if i == 0 || err != nil {
				return href
			}
			return escapePath(filepath.ToSlash(rel)) + suffix
		}
		return href
	}
}

func (p *Plugin) missing(src source) func(file string) bool {
	fsys := p.h.FS()
	dir := src.dir
	return func(file string) bool {
		if decoded, err := url.PathUnescape(file); err == nil {
			file = decoded
		}
		target := filepath.ToSlash(file)
		if !path.IsAbs(target) {
			target = path.Join(dir, target)
		}
		_, err := fsys.Stat(target)
		return errors.Is(err, fs.ErrNotExist)
	}
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.ToSlash(filepath.Clean(home))
}

func (p *Plugin) display(target string) string {
	shown := p.h.RelPath(target)
	home := homeDir()
	if home == "" || home == "/" || !path.IsAbs(filepath.ToSlash(shown)) {
		return shown
	}
	if rest, ok := strings.CutPrefix(filepath.ToSlash(shown), home+"/"); ok {
		return "~/" + rest
	}
	return shown
}

func fullDisplay(target string) string {
	shown := filepath.ToSlash(target)
	if home := homeDir(); home != "" && home != "/" {
		if rest, ok := strings.CutPrefix(shown, home+"/"); ok {
			return "~/" + rest
		}
	}
	return shown
}

func (p *Plugin) failure(err error, target string) string {
	if errors.Is(err, fs.ErrPermission) {
		return "Export failed: no permission to write to " + p.display(target)
	}
	return "Export failed: " + err.Error()
}

func escapePath(rel string) string {
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func (p *Plugin) exportsDir() string {
	return filepath.ToSlash(filepath.Join(p.h.VaultRoot(), exportsFolder))
}

func (p *Plugin) inExports(target string) bool {
	rel, err := filepath.Rel(p.exportsDir(), target)
	return err == nil && rel != "." && !strings.HasPrefix(filepath.ToSlash(rel), "../") && rel != ".."
}

func (p *Plugin) vaultRelative(file string) (string, bool) {
	rel, err := filepath.Rel(p.h.VaultRoot(), file)
	if err != nil || rel == ".." || strings.HasPrefix(filepath.ToSlash(rel), "../") {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func (p *Plugin) defaultTarget(src source, f format) string {
	stem := "Untitled"
	switch {
	case src.folder != "":
		stem = src.name
		if rel, ok := p.vaultRelative(src.folder); ok && rel != "." {
			stem = rel
		}
	case src.path != "":
		rel, ok := p.vaultRelative(src.path)
		if !ok {
			return p.h.RelPath(strings.TrimSuffix(src.path, filepath.Ext(src.path)) + f.ext)
		}
		stem = strings.TrimSuffix(rel, path.Ext(rel))
	}
	return p.h.RelPath(path.Join(p.exportsDir(), stem+f.ext))
}

func (p *Plugin) notesBeside(j job, target string) bool {
	if j.docPath == "" || !p.inExports(target) {
		return false
	}
	rel, ok := p.vaultRelative(j.baseDir)
	if !ok {
		return false
	}
	return path.Join(p.exportsDir(), rel) == path.Dir(filepath.ToSlash(target))
}

func (p *Plugin) absolute(value string) string {
	value = strings.TrimSpace(value)
	if home := homeDir(); home != "" && (value == "~" || strings.HasPrefix(value, "~/")) {
		value = filepath.Join(home, strings.TrimPrefix(value[1:], "/"))
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(p.h.VaultRoot(), value)
	}
	return filepath.ToSlash(filepath.Clean(value))
}

func (p *Plugin) target(value string, f format) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	target := p.absolute(value)
	if base := filepath.Base(target); filepath.Ext(strings.TrimLeft(base, ".")) == "" {
		target += f.ext
	}
	return target
}

func (p *Plugin) problem(value string, j job) string {
	if strings.TrimSpace(value) == "" {
		return "Enter a file name"
	}
	if strings.HasSuffix(strings.TrimSpace(value), "/") {
		return "That is a folder; add a file name"
	}
	if info, err := p.h.FS().Stat(p.absolute(value)); err == nil && info.IsDir() {
		return "That is a folder; add a file name"
	}
	target := p.target(value, j.format)
	if j.docPath != "" && target == filepath.ToSlash(filepath.Clean(j.docPath)) {
		return "That would overwrite the document itself"
	}
	if info, err := p.h.FS().Stat(target); err == nil && info.IsDir() {
		return "That is a folder; add a file name"
	}
	if p.h.VaultFiles().IsLink(target) || p.h.VaultFiles().Lexical(p.h.VaultRoot(), target) && p.h.CheckDerivedWrite(target) != nil {
		return "That file is a link to somewhere else; pick another name"
	}
	if info, err := p.h.FS().Stat(filepath.Dir(target)); (err != nil || !info.IsDir()) && !(err != nil && p.inExports(target)) {
		return "The folder " + p.h.RelPath(filepath.ToSlash(filepath.Dir(target))) + " does not exist"
	}
	return ""
}

func (p *Plugin) askPath(j job, initial string) {
	p.h.Prompt(plugin.PromptOptions{
		Title:    j.format.title,
		Label:    "Save to (vault-relative or absolute path)",
		Initial:  initial,
		Validate: func(value string) string { return p.problem(value, j) },
		OnAccept: func(value string) { p.confirmTarget(j, p.target(value, j.format)) },
		OnCancel: func() { p.h.SetStatusMessage("Export cancelled") },
	})
}

const replaceConfirm = 0

func (p *Plugin) confirmTarget(j job, target string) {
	if _, err := p.h.FS().Stat(target); err != nil {
		p.write(j, target)
		return
	}
	ours := p.inExports(target)
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Replace File?",
		Message: p.display(target) + " already exists. Replace it with the new export?",
		Buttons: []plugin.Button{{Label: "Replace", Danger: true, Default: ours}, {Label: "Cancel", Default: !ours}},
		OnChoice: func(index int) {
			if index != replaceConfirm {
				p.h.SetStatusMessage("Export cancelled")
				return
			}
			p.write(j, target)
		},
	})
}

func (j job) render() ([]byte, error) {
	doc := Parse(j.lines, j.opts)
	switch j.format.kind {
	case formatText, formatCopyText:
		return []byte(RenderText(doc, j.wrap)), nil
	case formatCopyHTML:
		return []byte(RenderFragment(doc)), nil
	case formatPDF:
		return j.printer.PDF(j.browser, RenderHTML(doc, j.look), j.remote)
	}
	return []byte(RenderHTML(doc, j.look)), nil
}

func (p *Plugin) run(j job, label string, finish func(data []byte)) {
	done := p.h.Busy(label)
	p.h.Go(func() any {
		data, err := j.render()
		return outcome{data, err}
	}, func(result any) {
		done()
		out := result.(outcome)
		if out.err != nil {
			p.h.Toast(plugin.ToastError, "Export failed: "+out.err.Error())
			return
		}
		finish(out.data)
	})
}

func (j job) placedAt(target string) job {
	j.opts.Rebase = rebaser(j.baseDir, path.Dir(filepath.ToSlash(target)), j.format.kind == formatPDF)
	return j
}

func rebaser(fromDir, toDir string, absoluteImages bool) func(string, bool) string {
	fromDir, toDir = path.Clean(fromDir), path.Clean(toDir)
	relDir := fromDir
	if rel, err := filepath.Rel(filepath.FromSlash(toDir), filepath.FromSlash(fromDir)); err == nil {
		relDir = filepath.ToSlash(rel)
	}
	return func(href string, image bool) string {
		cut := strings.IndexAny(href, "?#")
		if cut < 0 {
			cut = len(href)
		}
		file, suffix := href[:cut], href[cut:]
		base := relDir
		switch {
		case file == "":
			return href
		case image && absoluteImages:
			base = fromDir
		case relDir == ".":
			return href
		}
		joined := path.Join(escapePath(base), file)
		if strings.HasSuffix(file, "/") {
			joined += "/"
		}
		return joined + suffix
	}
}

func (p *Plugin) write(j job, target string) {
	if p.h.VaultFiles().IsLink(target) || p.h.VaultFiles().Lexical(p.h.VaultRoot(), target) && p.h.CheckDerivedWrite(target) != nil {
		p.h.Toast(plugin.ToastWarn, "Not exporting to "+p.display(target)+": that path leads outside the vault")
		return
	}
	j = j.placedAt(target)
	j.opts.NotesBeside = p.notesBeside(j, target)
	fsys := p.h.FS()
	done := p.h.Busy("Exporting " + filepath.Base(target))
	p.h.Go(func() any {
		data, err := j.render()
		if err == nil {
			err = fsys.MkdirAll(path.Dir(target))
		}
		if err == nil {
			err = fsys.WriteFile(target, data)
		}
		return outcome{data, err}
	}, func(result any) {
		done()
		if err := result.(outcome).err; err != nil {
			p.h.Toast(plugin.ToastError, p.failure(err, target))
			return
		}
		var warnings []string
		if n := len(j.notes.refused); n > 0 {
			warnings = append(warnings, fmt.Sprintf("%d %s left out: outside the vault or not a picture", n, plural(n, "picture")))
		}
		if j.format.kind == formatPDF && !j.remote && j.notes.web {
			offline := "printed offline, web pictures not loaded"
			if len(warnings) == 0 {
				offline = "Printed offline, web pictures not loaded"
			}
			warnings = append(warnings, offline)
		}
		message, level := "Exported to "+fullDisplay(target), plugin.ToastSuccess
		if len(warnings) > 0 {
			message, level = strings.Join(warnings, "; ")+". "+message, plugin.ToastWarn
		}
		p.h.ToastWithAction(level, message, plugin.ToastAction{Label: "Open or Copy Path", Run: func() { p.afterExport(target) }})
	})
}

func (p *Plugin) afterExport(target string) {
	items := []plugin.PickItem{
		{Label: "Open", Detail: "in the program your system uses for " + path.Ext(target) + " files", Icon: icons.File, HasIcon: true, Data: target},
		{Label: "Show in Folder", Detail: fullDisplay(path.Dir(target)), Icon: icons.Folder, HasIcon: true, Data: path.Dir(target)},
		{Label: "Copy Path", Detail: fullDisplay(target), Icon: icons.Link, HasIcon: true},
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Exported " + path.Base(target), Placeholder: "Open or copy the path", Items: items,
		OnAccept: func(item plugin.PickItem) {
			opened, ok := item.Data.(string)
			if !ok {
				p.h.CopyText(filepath.FromSlash(target))
				p.h.SetStatusMessage("Copied the path of " + path.Base(target))
				return
			}
			p.openExternal(filepath.FromSlash(opened))
		},
	})
}

func (p *Plugin) openExternal(target string) {
	open := p.h.Opener().Open
	plugin.Async(p.h, func() (struct{}, error) { return struct{}{}, open(target) }, func(_ struct{}, err error) {
		if err != nil {
			p.h.Toast(plugin.ToastError, "Could not open "+fullDisplay(filepath.ToSlash(target))+": "+plugin.ErrorReason(err))
			return
		}
		p.h.SetStatusMessage("Opened " + filepath.Base(target))
	})
}

func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}

func (p *Plugin) copy(j job) {
	p.run(j, "Copying", func(data []byte) {
		if len(data) == 0 {
			p.h.Toast(plugin.ToastInfo, "The document is empty; nothing was copied")
			return
		}
		p.h.CopyText(string(data))
		what := "HTML"
		if j.format.kind == formatCopyText {
			what = "plain text"
		}
		p.h.Toast(plugin.ToastSuccess, fmt.Sprintf("Copied %s as %s", j.name, what))
	})
}
