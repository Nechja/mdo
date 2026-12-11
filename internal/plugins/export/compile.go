package export

import (
	"cmp"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	compileWidth       = 66
	compileFooterLines = 5
	optionCompileTOC   = "compile_toc"
	optionCompileCover = "compile_title_page"
	optionCompileNotes = "compile_chapter_notes"
	optionCompileTitle = "title"
	optionOutsideLinks = "outside_links"
	optionLeftOut      = "compile_left_out"
	optionSeen         = "compile_seen"
	optionCompileOrder = "compile_order"
)

type compileEntry struct {
	file   string
	folder bool
	deck   bool
	depth  int
	kind   string
}

type compilation struct {
	p       *Plugin
	folder  string
	entries []compileEntry
	skip    map[string]bool
	list    *widget.List
	handle  plugin.OverlayHandle
	warning string
}

func (p *Plugin) compileFolder() {
	initial := "."
	if doc := p.h.ActiveDocument(); doc != nil && doc.Path() != "" {
		if rel, ok := p.vaultRelative(path.Dir(filepath.ToSlash(doc.Path()))); ok {
			initial = rel
		}
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:    compileTitle,
		Label:    "Folder to compile (inside the notes folder)",
		Initial:  initial,
		Validate: p.folderProblem,
		OnAccept: func(value string) { p.pickChapters(p.absolute(value)) },
		OnCancel: func() { p.h.SetStatusMessage("Compile cancelled") },
	})
}

func (p *Plugin) folderProblem(value string) string {
	folder := p.absolute(value)
	if info, err := p.h.FS().Stat(folder); err != nil || !info.IsDir() {
		return "No such folder"
	}
	if len(p.folderNotes(folder)) == 0 {
		return "That folder has no notes"
	}
	return ""
}

func (p *Plugin) folderName(folder string) string {
	return path.Base(filepath.ToSlash(folder))
}

func (p *Plugin) folderNotes(folder string) []string {
	var notes []string
	for _, e := range p.folderEntries(folder, 0, false, nil) {
		if !e.folder {
			notes = append(notes, e.file)
		}
	}
	return notes
}

func (p *Plugin) folderEntries(folder string, depth int, decks bool, order map[string]int) []compileEntry {
	entries, err := p.h.ListDir(folder)
	if err != nil {
		return nil
	}
	var files, slides, folders, references [][]compileEntry
	for _, e := range entries {
		file := filepath.ToSlash(filepath.Clean(e.Path))
		switch {
		case e.IsDir && file != p.exportsDir():
			inside := p.folderEntries(file, depth+1, decks, order)
			if len(inside) > 0 {
				folders = append(folders, append([]compileEntry{{file: file, folder: true, depth: depth}}, inside...))
			}
		case !e.IsDir && vault.IsNote(file) && decks && p.isDeck(file):
			slides = append(slides, []compileEntry{{file: file, deck: true, depth: depth}})
		case !e.IsDir && vault.IsNote(file):
			entry := compileEntry{file: file, depth: depth}
			if decks {
				entry.kind = p.noteKind(file)
			}
			if entry.kind == kindReferences {
				references = append(references, []compileEntry{entry})
			} else {
				files = append(files, []compileEntry{entry})
			}
		}
	}
	byStem := func(a, b []compileEntry) int { return naturalCompare(noteStem(a[0].file), noteStem(b[0].file)) }
	slices.SortStableFunc(files, byStem)
	slices.SortStableFunc(slides, byStem)
	slices.SortStableFunc(references, byStem)
	groups := slices.Concat(files, slides, folders, references)
	if len(order) > 0 {
		rank := func(g []compileEntry) int {
			if at, ok := order[g[0].file]; ok {
				return at
			}
			return len(order)
		}
		slices.SortStableFunc(groups, func(a, b []compileEntry) int { return cmp.Compare(rank(a), rank(b)) })
	}
	return slices.Concat(groups...)
}

func noteStem(file string) string {
	name := path.Base(file)
	return strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
}

func naturalCompare(a, b string) int {
	for a != "" && b != "" {
		if isDigit(a[0]) && isDigit(b[0]) {
			an, bn := digitRun(a), digitRun(b)
			x, y := strings.TrimLeft(a[:an], "0"), strings.TrimLeft(b[:bn], "0")
			if c := cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(x, y)); c != 0 {
				return c
			}
			a, b = a[an:], b[bn:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func digitRun(s string) int {
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	return n
}

func (p *Plugin) isDeck(file string) bool {
	text, err := p.noteText(file)
	if err != nil {
		return false
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	return markdown.ClearlyDeck(lines, markdown.Slides(markdown.Lines(lines)), false)
}

func (p *Plugin) folderKey(folder string) string {
	if rel, ok := p.vaultRelative(folder); ok {
		return rel
	}
	return filepath.ToSlash(folder)
}

func (p *Plugin) folderTable(key string) map[string]any {
	value, _ := p.h.Options().Value(key)
	table, _ := value.(map[string]any)
	return table
}

func (p *Plugin) rememberedFiles(key, folder string) map[string]bool {
	files := map[string]bool{}
	add := func(rel string) { files[path.Join(folder, rel)] = true }
	switch list := p.folderTable(key)[p.folderKey(folder)].(type) {
	case []string:
		for _, rel := range list {
			add(rel)
		}
	case []any:
		for _, item := range list {
			if rel, ok := item.(string); ok {
				add(rel)
			}
		}
	}
	return files
}

func (c *compilation) remember() {
	left, seen := []string{}, []string{}
	for _, e := range c.entries {
		rel := strings.TrimPrefix(e.file, c.folder+"/")
		seen = append(seen, rel)
		if c.skip[e.file] {
			left = append(left, rel)
		}
	}
	c.p.rememberFiles(optionLeftOut, c.folder, left)
	c.p.rememberFiles(optionSeen, c.folder, seen)
	c.p.rememberFiles(optionCompileOrder, c.folder, seen)
}

func (p *Plugin) rememberFiles(key, folder string, files []string) {
	table := map[string]any{}
	for k, v := range p.folderTable(key) {
		table[k] = v
	}
	table[p.folderKey(folder)] = files
	if err := p.h.SetOption(key, table); err != nil {
		p.h.Logf("export: saving %s: %v", key, err)
	}
}

func (p *Plugin) pickChapters(folder string) {
	folder = filepath.ToSlash(folder)
	c := &compilation{p: p, folder: folder, entries: p.folderEntries(folder, 0, true, p.rememberedOrder(folder)), list: widget.NewList()}
	c.skip = p.rememberedFiles(optionLeftOut, folder)
	seen := p.rememberedFiles(optionSeen, folder)
	daily := p.dailyFolder()
	for _, e := range c.entries {
		if seen[e.file] {
			continue
		}
		switch {
		case e.deck, e.kind == kindTable, e.kind == kindDraft:
			c.skip[e.file] = true
		case e.kind == kindDaily && folder != daily && !strings.HasPrefix(folder, daily+"/"):
			c.skip[e.file] = true
		}
	}
	c.list.OnAccept = func(int) { c.proceed() }
	c.list.SetRows(c.rows())
	c.list.SetSelected(0)
	c.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: c, Title: "Compile " + p.folderName(folder), Modal: true, Anchor: plugin.AnchorCenter,
		Measure: func(maxW, maxH int) (int, int) {
			return min(maxW, compileWidth), min(maxH, len(c.entries)+compileFooterLines)
		},
	})
}

func (c *compilation) included(e compileEntry) bool {
	if c.skip[e.file] {
		return false
	}
	for dir := path.Dir(e.file); len(dir) > len(c.folder); dir = path.Dir(dir) {
		if c.skip[dir] {
			return false
		}
	}
	return true
}

func (c *compilation) chosen() []string {
	var out []string
	for _, e := range c.entries {
		if !e.folder && c.included(e) {
			out = append(out, e.file)
		}
	}
	return out
}

func (c *compilation) rows() []widget.Row {
	check := c.p.h.Icons().Glyph(icons.Check)
	rows := make([]widget.Row, len(c.entries))
	for i, e := range c.entries {
		box := "[ ] "
		if c.included(e) {
			box = "[" + check + "] "
		}
		name := path.Base(e.file)
		if e.folder {
			name += "/"
		} else {
			name = strings.TrimSuffix(name, path.Ext(name))
		}
		rows[i] = widget.Row{Label: strings.Repeat("  ", e.depth) + box + name, Data: e}
		if e.folder {
			rows[i].Hint = "folder"
		}
		if e.deck {
			rows[i].Hint = "slides"
		}
		if e.kind != "" {
			rows[i].Hint = e.kind
		}
	}
	return rows
}

func (c *compilation) toggle() {
	row, ok := c.list.SelectedRow()
	if !ok {
		return
	}
	e := row.Data.(compileEntry)
	c.skip[e.file] = !c.skip[e.file]
	if !c.skip[e.file] {
		for dir := path.Dir(e.file); len(dir) > len(c.folder); dir = path.Dir(dir) {
			delete(c.skip, dir)
		}
	}
	c.warning = ""
	selected := c.list.Selected()
	c.list.SetRows(c.rows())
	c.list.SetSelected(selected)
}

func (c *compilation) proceed() {
	notes := c.chosen()
	if len(notes) == 0 {
		c.warning = "Tick at least one note to compile."
		return
	}
	c.handle.Close()
	c.remember()
	p := c.p
	p.choose("Compile "+p.folderName(c.folder), func(f format) { p.startFrom(p.folderSource(c.folder, notes), f) }, noFormat)
}

func (c *compilation) setting(key string) bool { return c.p.boolOption(key, false) }

func (c *compilation) flip(key string) {
	if err := c.p.h.SetOption(key, !c.setting(key)); err != nil {
		c.p.h.Toast(plugin.ToastError, "Could not save the compile choice: "+err.Error())
	}
}

func (c *compilation) Draw(cv draw.Canvas, focused bool) {
	w, h := cv.Size()
	surface := cv.Style(theme.Dialog)
	cv.Fill(cv.Bounds(), surface)
	listH := max(1, min(len(c.entries), h-compileFooterLines))
	c.list.Draw(cv.Sub(draw.Rect{W: w, H: listH}), focused)
	muted := cv.StyleOn(theme.TextMuted, theme.Dialog)
	warn := surface.WithFG(cv.Style(theme.GutterWarning).FG)
	notes := "at end"
	if c.setting(optionCompileNotes) {
		notes = "per chapter"
	}
	lines := []string{
		"t  Title page: " + onOff(c.setting(optionCompileCover)) + "   c  Contents: " + onOff(c.setting(optionCompileTOC)) + "   n  Notes: " + notes,
		"Space tick · Alt+↑↓ move · Enter choose format · Esc cancel",
	}
	if c.warning != "" {
		cv.TextTruncated(1, h-4, w-2, c.warning, warn)
	} else if h >= listH+compileFooterLines {
		n := len(c.chosen())
		cv.TextTruncated(1, h-4, w-2, fmt.Sprintf("%d %s in this order", n, plural(n, "note")), muted)
	}
	if c.setting(optionCompileCover) && c.title() == "" && h-3 >= listH {
		cv.TextTruncated(1, h-3, w-2, "Title page: no title found · s  Set Title…", warn)
	}
	for i, line := range lines {
		if y := h - 2 + i; y >= listH {
			cv.TextTruncated(1, y, w-2, cv.Icons().Label(line), muted)
		}
	}
}

func (c *compilation) HandleKey(e plugin.KeyEvent) bool {
	switch {
	case e.Key == "space" || e.Text == " ":
		c.toggle()
	case e.Key == "alt+up":
		c.move(-1)
	case e.Key == "alt+down":
		c.move(1)
	case e.Text == "t":
		c.flip(optionCompileCover)
	case e.Text == "c":
		c.flip(optionCompileTOC)
	case e.Text == "n":
		c.flip(optionCompileNotes)
	case e.Text == "s":
		c.askTitle()
	default:
		return c.list.HandleKey(e)
	}
	return true
}

func (c *compilation) HandleMouse(plugin.MouseEvent) bool { return false }

func (p *Plugin) folderSource(folder string, notes []string) source {
	name := p.folderName(folder)
	src := source{
		name: name, title: name, dir: filepath.ToSlash(folder), folder: folder, expanded: true, members: map[string]bool{},
		toc: p.boolOption(optionCompileTOC, false), titlePage: p.boolOption(optionCompileCover, false),
	}
	e := p.expansion("", src.dir)
	src.titles = map[string]string{}
	for _, note := range notes {
		body, err := p.noteBody(note)
		if err != nil {
			continue
		}
		title, author := p.noteHeading(note, body)
		src.titles[note] = title
		if src.path == "" {
			src.path = note
			if fm, ok := p.frontMatter(note); ok {
				if named := strings.TrimSpace(fm.Title); named != "" {
					src.title = named
					src.subtitle = named
				}
				if date := fm.Fields["date"]; len(date) > 0 {
					src.date = date[0]
				}
				src.lang = frontMatterLanguage(fm)
			}
			src.author = author
		} else {
			src.lines = append(src.lines, "", pageBreak)
		}
		e.Chain = map[string]bool{note: true}
		e.notes = append(e.notes, note)
		src.lines = append(src.lines, "", sourceLine(note), "")
		src.lines = append(src.lines, e.Expand(note, note, body, 0)...)
	}
	for _, note := range e.notes {
		src.members[note] = true
	}
	if title := strings.TrimSpace(p.stringOption(optionCompileTitle, "")); title != "" {
		src.title, src.subtitle = title, title
	}
	src.chapterNotes = p.boolOption(optionCompileNotes, false)
	return src
}

func withinFolder(dir string, members map[string]bool) func(file string) (string, bool) {
	return func(file string) (string, bool) {
		note := path.Clean(path.Join(dir, filepath.ToSlash(file)))
		return note, members[note]
	}
}

func (p *Plugin) within(members map[string]bool) func(from, target string) (string, bool) {
	v, root := p.h.Vault(), p.h.VaultRoot()
	return func(from, target string) (string, bool) {
		if v == nil {
			return "", false
		}
		resolved, ok := v.Resolve(from, target)
		if !ok || resolved == "" {
			return "", false
		}
		if !path.IsAbs(filepath.ToSlash(resolved)) {
			resolved = filepath.Join(root, resolved)
		}
		resolved = filepath.ToSlash(filepath.Clean(resolved))
		return resolved, members[resolved]
	}
}

func (p *Plugin) frontMatter(note string) (mdlink.FrontMatter, bool) {
	text, err := p.noteText(note)
	if err != nil {
		return mdlink.FrontMatter{}, false
	}
	fm, ok := mdlink.ParseFrontMatter(text)
	return fm, ok && fm.Present
}

func (p *Plugin) noteHeading(note string, body []string) (title, author string) {
	if fm, ok := p.frontMatter(note); ok {
		title = strings.TrimSpace(fm.Title)
		author = strings.Join(fm.Fields["author"], ", ")
		if author == "" {
			author = strings.Join(fm.Fields["authors"], ", ")
		}
	}
	if title != "" {
		return title, author
	}
	for _, line := range body {
		if heading, ok := strings.CutPrefix(line, "# "); ok {
			return strings.TrimSpace(heading), author
		}
	}
	return "", author
}
