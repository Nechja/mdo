package images

import (
	"bytes"
	"errors"
	"image/color"
	"io/fs"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	assetsFolder      = "assets"
	previewCols       = 36
	previewRows       = 14
	previewMaxSize    = 8 << 20
	maxPickerPictures = 5000
)

type typedPath string

func typedLikePath(query string) bool {
	q := strings.TrimSpace(query)
	for _, prefix := range []string{"~/", "/", "./", "../", "file://"} {
		if strings.HasPrefix(q, prefix) {
			return true
		}
	}
	return false
}

func (p *Plugin) insertImage() {
	d := p.writable()
	if d == nil {
		return
	}
	var vault []plugin.PickItem
	items := func(query string) []plugin.PickItem {
		if !typedLikePath(query) {
			return vault
		}
		typed := plugin.PickItem{
			Label: "Insert " + strings.TrimSpace(query), Detail: "a picture from this path, copied into " + assetsFolder + "/",
			FilterText: query, Icon: icons.Folder, HasIcon: true, Data: typedPath(query),
		}
		return append([]plugin.PickItem{typed}, vault...)
	}
	title := "Insert Image"
	if p.figure != nil {
		title = "Insert Figure"
	}
	picker := p.h.Pick(plugin.PickOptions{
		Title: title, Placeholder: "Search pictures in this folder, or type a path like ~/Pictures/",
		EmptyText: "No pictures in this folder yet",
		Actions: []plugin.PickAction{{
			Label: "Image from Outside This Folder…", Detail: "copies it into " + assetsFolder + "/ next to the note",
			Icon: icons.Folder, HasIcon: true, Run: func() { p.promptOutside(d, "") },
		}},
		OnQuery:  func(query string, picker plugin.Picker) { picker.SetItems(items(query)) },
		Preview:  p.pickItemPreview,
		OnAccept: func(item plugin.PickItem) { p.acceptPicked(d, item) },
		OnCancel: func() { p.figure = nil },
	})
	picker.SetBusy(true)
	root, src := p.h.VaultRoot(), p.h.FS()
	plugin.Async(p.h, func() ([]plugin.PickItem, error) { return p.vaultPictures(src, root), nil }, func(found []plugin.PickItem, _ error) {
		vault = found
		picker.SetBusy(false)
		picker.SetItems(items(picker.Query()))
	})
}

func (p *Plugin) pickItemPreview(item plugin.PickItem) []string {
	if typed, ok := item.Data.(typedPath); ok {
		if path, ok := p.existingPicture(string(typed)); ok {
			return p.pickPreview(path)
		}
		return []string{"Enter opens the path prompt, Tab completes there"}
	}
	if note, ok := item.Data.(pixelPicture); ok {
		return pixelPreview(p.h.FS(), string(note))
	}
	return p.pickPreview(item.Data.(string))
}

func (p *Plugin) acceptPicked(d plugin.Document, item plugin.PickItem) {
	if note, ok := item.Data.(pixelPicture); ok {
		p.figure = nil
		p.insertPixelPicture(d, string(note))
		return
	}
	typed, ok := item.Data.(typedPath)
	if !ok {
		p.insertPicture(d, item.Data.(string))
		return
	}
	if path, ok := p.existingPicture(string(typed)); ok {
		p.insertPicture(d, path)
		return
	}
	p.promptOutside(d, strings.TrimSpace(string(typed)))
}

func (p *Plugin) existingPicture(value string) (string, bool) {
	path, ok := p.parsePath(value)
	if !ok || !isImagePath(path) {
		return "", false
	}
	info, err := p.h.FS().Stat(path)
	return path, err == nil && !info.IsDir()
}

func (p *Plugin) vaultPictures(src ports.FS, root string) []plugin.PickItem {
	var items []plugin.PickItem
	src.Walk(root, func(f string, info fs.FileInfo) error {
		if len(items) >= maxPickerPictures {
			return fs.SkipAll
		}
		if info.IsDir() || !isImagePath(f) && !mayHoldDrawing(f, info) {
			return nil
		}
		abs := p.absoluteIn(root, f)
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			rel = f
		}
		rel = filepath.ToSlash(rel)
		if !isImagePath(f) {
			if item, ok := pixelPictureItem(src, abs, rel); ok {
				items = append(items, item)
			}
			return nil
		}
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		items = append(items, plugin.PickItem{
			Label: path.Base(rel), Detail: dir, FilterText: rel,
			Icon: icons.Image, HasIcon: true, Data: abs,
		})
		return nil
	})
	return items
}

func (p *Plugin) absoluteIn(root, f string) string {
	if filepath.IsAbs(f) {
		return filepath.Clean(f)
	}
	return filepath.Join(root, f)
}

func (p *Plugin) pickPreview(path string) []string {
	info, err := p.h.FS().Stat(path)
	if err != nil {
		return []string{"Cannot read this file"}
	}
	if info.Size() > previewMaxSize {
		return []string{p.sizeText(info.Size())}
	}
	im, err := imagecell.Load(p.h.FS(), path)
	if err != nil {
		return []string{"Not a picture MDO can read: " + err.Error()}
	}
	sw, sh := im.SourceSize()
	out := []string{p.dimensions(picture{srcW: sw, srcH: sh, format: im.Format()}) + " " + p.dot() + " " + p.sizeText(info.Size()), ""}
	return append(out, shade(im, previewCols, previewRows, p.h.Theme().Dark)...)
}

func (p *Plugin) sizeText(n int64) string {
	switch {
	case n >= 1<<20:
		return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) + " MB"
	case n >= 1<<10:
		return strconv.FormatInt((n+512)>>10, 10) + " KB"
	}
	return strconv.FormatInt(n, 10) + " bytes"
}

const ramp = " .:-=+*#%@"

func shade(im *imagecell.Image, cols, rows int, dark bool) []string {
	bg := uint8(0)
	if !dark {
		bg = 255
	}
	cells := im.Cells(cols, rows, imagecell.ModeTrueColor, color.RGBA{R: bg, G: bg, B: bg, A: 255})
	out := make([]string, len(cells))
	for y, row := range cells {
		var b strings.Builder
		for _, c := range row {
			l := (int(c.FG.R)*2126 + int(c.FG.G)*7152 + int(c.FG.B)*722) / 10000
			l2 := (int(c.BG.R)*2126 + int(c.BG.G)*7152 + int(c.BG.B)*722) / 10000
			level := (l + l2) / 2
			if !dark {
				level = 255 - level
			}
			b.WriteByte(ramp[level*(len(ramp)-1)/255])
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}

func (p *Plugin) promptOutside(d plugin.Document, initial string) {
	if d.Untitled() {
		p.h.Toast(plugin.ToastWarn, "Save the note first, so the picture has a folder to go in")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Insert Image", Label: "Path to a png, jpeg or gif (Tab completes)", Placeholder: "~/Pictures/photo.png", Initial: initial,
		Complete: p.completePath,
		Validate: func(value string) string {
			path, ok := p.parsePath(value)
			if !ok {
				return "Enter the path to a picture"
			}
			if !isImagePath(path) {
				return "Only png, jpeg and gif pictures can be shown"
			}
			if info, err := p.h.FS().Stat(path); err != nil || info.IsDir() {
				return "There is no file at " + path
			}
			return ""
		},
		OnAccept: func(value string) {
			if path, ok := p.parsePath(value); ok {
				p.insertPicture(d, path)
			}
		},
		OnCancel: func() { p.figure = nil },
	})
}

type dirReader interface {
	ReadDir(dir string) ([]fs.FileInfo, error)
}

func (p *Plugin) completePath(value string) []string {
	reader, ok := p.h.FS().(dirReader)
	if !ok {
		return nil
	}
	typed := strings.TrimSpace(value)
	if typed == "" || typed == "~" {
		typed = "~/"
	}
	cut := strings.LastIndexAny(typed, "/\\") + 1
	shown, prefix := typed[:cut], typed[cut:]
	dir := p.h.VaultRoot()
	if shown != "" {
		dir = p.expand(shown)
	}
	entries, err := reader.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".") {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
			continue
		}
		switch {
		case e.IsDir():
			out = append(out, shown+name+"/")
		case isImagePath(name):
			out = append(out, shown+name)
		}
	}
	slices.Sort(out)
	return out
}

func (p *Plugin) expand(path string) string {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~\\") {
		home := p.getenv("HOME")
		if home == "" {
			home = p.getenv("USERPROFILE")
		}
		if home != "" {
			return filepath.Join(home, path[1:])
		}
	}
	if !filepath.IsAbs(path) && !strings.HasPrefix(path, "/") {
		return filepath.Join(p.h.VaultRoot(), path)
	}
	return path
}

func (p *Plugin) parsePath(value string) (string, bool) {
	s := strings.TrimSpace(value)
	if len(s) >= 2 && (s[0] == '\'' || s[0] == '"') && s[len(s)-1] == s[0] {
		s = s[1 : len(s)-1]
	}
	if strings.HasPrefix(s, "file://") {
		u, err := url.Parse(s)
		if err != nil || (u.Host != "" && u.Host != "localhost") {
			return "", false
		}
		s = u.Path
	} else if strings.Contains(s, `\ `) {
		s = strings.ReplaceAll(s, `\ `, " ")
	}
	if s == "" {
		return "", false
	}
	return filepath.Clean(p.expand(s)), true
}

func (p *Plugin) insideVault(path string) bool {
	rel, err := filepath.Rel(p.h.VaultRoot(), path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (p *Plugin) insertPicture(d plugin.Document, path string) {
	alt := altFor(path)
	if !p.insertFiles(d, []string{path}) {
		return
	}
	end := d.Buffer().Cursor()
	link := d.Buffer().Line(end.Line)[:end.Col]
	start := strings.LastIndex(link, "!["+alt+"](")
	if start < 0 {
		return
	}
	from := buffer.Pos{Line: end.Line, Col: start + 2}
	to := buffer.Pos{Line: end.Line, Col: from.Col + len(alt)}
	d.Buffer().SetSelection(buffer.Selection{Anchor: from, Head: to})
	p.h.RevealRange(d, buffer.Range{Start: from, End: to})
}

func (p *Plugin) insertFiles(d plugin.Document, paths []string) bool {
	var links []string
	copied := 0
	for _, path := range paths {
		original := path
		if !p.insideVault(path) {
			if d.Untitled() {
				p.h.Toast(plugin.ToastWarn, "Save the note first, so the picture has a folder to go in")
				return false
			}
			target, fresh, err := p.copyIntoAssets(d, path)
			if err != nil {
				p.h.Toast(plugin.ToastError, "Copy the picture: "+err.Error())
				return false
			}
			path = target
			if fresh {
				copied++
			}
		}
		links = append(links, p.linkTo(d, path, altFor(original)))
	}
	if copied > 0 {
		p.h.Toast(plugin.ToastSuccess, copiedText(copied))
		p.recheckAll()
	}
	b := d.Buffer()
	r := b.Selection().Range()
	text := strings.Join(links, "\n")
	if p.figure != nil {
		before, after := figureSpacing(b, r)
		text = before + text + after
		p.h.SetStatusMessage("Figure " + p.figure.label + " · Insert Cross-Reference… points at it")
		p.figure = nil
	}
	if err := d.Apply([]buffer.Edit{{Range: r, Text: text}}); err != nil {
		p.h.Toast(plugin.ToastError, "Insert the picture: "+err.Error())
		return false
	}
	end := endOf(r.Start, text)
	b.SetSelection(buffer.Selection{Anchor: end, Head: end})
	p.h.RevealPosition(d, end)
	return true
}

func copiedText(n int) string {
	if n == 1 {
		return "Copied the picture into " + assetsFolder + "/"
	}
	return "Copied " + strconv.Itoa(n) + " pictures into " + assetsFolder + "/"
}

func endOf(start buffer.Pos, text string) buffer.Pos {
	lines := strings.Split(text, "\n")
	if len(lines) == 1 {
		return buffer.Pos{Line: start.Line, Col: start.Col + len(text)}
	}
	return buffer.Pos{Line: start.Line + len(lines) - 1, Col: len(lines[len(lines)-1])}
}

func altFor(path string) string {
	name := filepath.Base(path)
	return strings.NewReplacer("[", "", "]", "").Replace(strings.TrimSuffix(name, filepath.Ext(name)))
}

func (p *Plugin) linkTo(d plugin.Document, path, alt string) string {
	rel, err := filepath.Rel(p.noteDir(d), path)
	if err != nil {
		rel = path
	}
	return p.figureLink(mdlink.EncodeDest(filepath.ToSlash(rel)), alt)
}

var (
	errNotPicture    = errors.New("not a picture MDO can read")
	errAssetsOutside = errors.New("the assets folder leads outside the notes folder")
)

func (p *Plugin) copyIntoAssets(d plugin.Document, from string) (target string, fresh bool, err error) {
	src := p.h.FS()
	info, err := src.Stat(from)
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return "", false, errNotPicture
	}
	if info.Size() > imagecell.MaxFileBytes {
		return "", false, imagecell.ErrTooLarge
	}
	data, err := src.ReadFile(from)
	if err != nil {
		return "", false, err
	}
	if _, _, _, err := imagecell.DecodeConfig(bytes.NewReader(data)); err != nil {
		return "", false, errNotPicture
	}
	return p.storeInAssets(d, filepath.Base(from), data)
}

func (p *Plugin) storeInAssets(d plugin.Document, name string, data []byte) (target string, fresh bool, err error) {
	src := p.h.FS()
	vault := p.h.VaultRoot()
	dir := filepath.Join(p.noteDir(d), assetsFolder)
	if err := p.h.VaultFiles().CheckTarget(p.h.CheckDerivedWrite, vault, filepath.Join(dir, name)); err != nil {
		return "", false, errAssetsOutside
	}
	if err := src.MkdirAll(dir); err != nil {
		return "", false, err
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 0; ; i++ {
		candidate := name
		if i > 0 {
			candidate = stem + "-" + strconv.Itoa(i) + ext
		}
		target = filepath.Join(dir, candidate)
		if err := p.h.VaultFiles().CheckTarget(p.h.CheckDerivedWrite, vault, target); err != nil {
			return "", false, errAssetsOutside
		}
		existing, err := src.ReadFile(target)
		switch {
		case err == nil && bytes.Equal(existing, data):
			return target, false, nil
		case err == nil:
			continue
		case !errors.Is(err, fs.ErrNotExist):
			return "", false, err
		}
		return target, true, src.WriteFile(target, data)
	}
}

func (p *Plugin) paste(d plugin.Document, text string) bool {
	if d == nil || p.h.ActiveViewID(d) != "" || d.Markdown() == nil || !d.Markdown().IsMarkdown() {
		return false
	}
	if line := d.Buffer().Cursor().Line; structural(d.Markdown(), line) {
		return false
	}
	paths := p.pastedImages(text)
	if len(paths) == 0 {
		return false
	}
	return p.insertFiles(d, paths)
}

func (p *Plugin) pastedImages(text string) []string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" || len(text) > 8192 {
		return nil
	}
	var out []string
	for _, raw := range strings.Split(text, "\n") {
		raw = strings.TrimSpace(raw)
		if !looksLikePath(raw) {
			return nil
		}
		path, ok := p.parsePath(raw)
		if !ok || !isImagePath(path) {
			return nil
		}
		info, err := p.h.FS().Stat(path)
		if err != nil || info.IsDir() {
			return nil
		}
		out = append(out, path)
	}
	return out
}

func looksLikePath(s string) bool {
	s = strings.Trim(s, `'"`)
	return strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, "file://")
}
