package links

import (
	"path"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/widget"
)

type finderMode int

const (
	modeText finderMode = iota
	modeNotes
	modeTags
	modeHeadings
	modeCount
)

type modeSpec struct {
	title       string
	prefix      string
	placeholder string
	syntax      string
}

var finderModes = [modeCount]modeSpec{
	modeText:     {"Text", "", "Search inside every note", "words · \"exact phrase\" · tag:#name · path:folder · task:open"},
	modeNotes:    {"Notes", "@", "Jump to a note by name or alias", "Type a name. A new name offers to create the note."},
	modeTags:     {"Tags", "#", "Find a tag", "Pick a tag to list the notes that carry it."},
	modeHeadings: {"Headings", ">", "Find a heading in any note", "Jump straight to a section of any note."},
}

const (
	finderDebounce   = 90 * time.Millisecond
	finderNoteLimit  = 60
	finderHitsLimit  = 4
	finderRowLimit   = 100
	finderRecentRows = 12
)

type finderRowKind int

const (
	findSection finderRowKind = iota
	findNote
	findHit
	findTag
	findHeading
	findCreate
	findMore
	findNotice
)

type finderRow struct {
	kind   finderRowKind
	label  string
	detail string
	hint   string
	ranges []textRange
	path   string
	line   int
	tag    string
}

func (r finderRow) selectable() bool {
	return r.kind != findSection && r.kind != findMore && r.kind != findNotice
}

type finderResults struct {
	seq     int
	rows    []finderRow
	summary string
}

type finderRequest struct {
	seq    int
	mode   finderMode
	query  string
	recent []string
	root   string
	folder string
}

type finder struct {
	p                         *Plugin
	tagged                    taggedCache
	deferred, deferredClosing bool
	handle                    plugin.OverlayHandle
	input                     *widget.Input
	mode                      finderMode
	rows                      []finderRow
	summary                   string
	answered                  string
	answeredMode              finderMode
	selected                  int
	offset                    int
	listH                     int
	reveal                    bool
	seq                       int
	running                   bool
	pending                   bool
	loaded                    bool
	adopting                  bool
	schedule                  func()
	preview                   finderPreview
}

func (p *Plugin) registerFinder() {
	p.onIndexChange(func() {
		if f := p.finder; f != nil && f.handle != nil && f.handle.Open() {
			f.schedule()
		}
	})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".search", Title: "Search Notes…", Category: "Links", Keys: []string{"ctrl+t", "ctrl+shift+f"},
		Keywords: []string{"search", "vault", "find in notes", "full text", "find in files", "search in files", "grep"}, Run: func() { p.openFinder(modeText, "") },
	})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".open-tasks", Title: "Open Tasks Mentioning This Note", Category: "Links",
		Keywords: []string{"todo", "task:open", "assigned", "person", "waiting for"},
		Enabled:  func() bool { d := p.h.ActiveDocument(); return d != nil && p.inVault(d.Path()) },
		Run:      p.openTasksMentioningActive,
	})
	p.command("notes", "Find Note…", func() { p.openFinder(modeNotes, "") }, "alt+n")
	p.command("tags", "Search Tags…", func() { p.openFinder(modeTags, "") }, "alt+shift+t")
	p.command("headings", "Search Headings…", func() { p.openFinder(modeHeadings, "") }, "alt+shift+h")
}

func (p *Plugin) openTasksMentioningActive() {
	if d := p.h.ActiveDocument(); d != nil {
		name := strings.TrimSuffix(path.Base(d.Path()), path.Ext(d.Path()))
		p.openFinder(modeText, "task:open \""+name+"\" ")
	}
}

func (p *Plugin) openFinder(mode finderMode, query string) {
	if f := p.finder; f != nil && f.handle != nil && f.handle.Open() {
		f.setMode(mode, query)
		return
	}
	f := &finder{p: p, input: widget.NewInput(), selected: -1}
	f.input.OnChange = func(string) { f.queryChanged() }
	f.schedule = p.h.Debounce(finderDebounce, f.run)
	p.finder = f
	f.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: f, Title: "Find Anything", Modal: true, DismissOutside: true, Measure: finderSize,
		OnClose: func() { f.seq++ },
	})
	f.setMode(mode, query)
}

func finderSize(maxW, maxH int) (w, h int) {
	return min(maxW, max(56, min(132, maxW*92/100))), min(maxH, max(10, maxH*90/100))
}

func (f *finder) setMode(mode finderMode, query string) {
	f.mode = mode
	f.adopting = true
	f.input.SetValue(query)
	f.input.SetCursor(len(query))
	f.adopting = false
	f.input.Placeholder = finderModes[mode].placeholder
	f.run()
}

func (f *finder) queryChanged() {
	if f.adopting {
		return
	}
	f.deferred = false
	value := f.input.Value()
	for mode, spec := range finderModes {
		if spec.prefix != "" && strings.HasPrefix(value, spec.prefix) {
			f.setMode(finderMode(mode), strings.TrimLeft(value[len(spec.prefix):], " "))
			return
		}
	}
	f.schedule()
}

func (f *finder) run() {
	if f.handle == nil || !f.handle.Open() {
		return
	}
	if f.running {
		f.pending = true
		return
	}
	f.seq++
	s := f.p.h.Settings()
	req := finderRequest{
		seq: f.seq, mode: f.mode, query: f.input.Value(),
		recent: f.p.h.RecentFiles(), root: f.p.h.VaultRoot(), folder: s.Notes.Folder,
	}
	f.running = true
	v := f.p.h.Vault()
	plugin.Async(f.p.h, func() (finderResults, error) { return req.answer(v), nil }, func(res finderResults, _ error) {
		f.running = false
		if res.seq == f.seq {
			f.adopt(res, req.mode, req.query)
		}
		if f.pending {
			f.pending = false
			f.run()
			return
		}
		if f.deferred {
			f.deferred = false
			if f.input.Value() == f.answered {
				f.accept(f.deferredClosing)
			}
		}
	})
}

func (f *finder) adopt(res finderResults, mode finderMode, query string) {
	previous, hadPrevious := f.selectedRow()
	refresh := f.loaded && mode == f.answeredMode && query == f.answered
	f.rows, f.summary, f.answered, f.answeredMode, f.loaded = res.rows, res.summary, query, mode, true
	if refresh && hadPrevious {
		if same := slices.IndexFunc(f.rows, func(r finderRow) bool { return r.sameTarget(previous) }); same >= 0 {
			f.selected, f.reveal = same, true
			return
		}
	}
	f.offset, f.selected = 0, -1
	f.selected = f.nextSelectable(-1, 1)
	if first := slices.IndexFunc(f.rows, func(r finderRow) bool { return r.kind == findHit }); first >= 0 {
		f.selected = first
	}
	f.reveal = true
	f.preview.scroll = 0
}

func (r finderRow) sameTarget(o finderRow) bool {
	return r.kind == o.kind && r.path == o.path && r.line == o.line && r.tag == o.tag && r.label == o.label
}

func (r finderRequest) rel(file string) string {
	rel := strings.TrimPrefix(file, r.root+"/")
	if vault.IsNote(rel) {
		rel = rel[:len(rel)-3]
	}
	return rel
}

func (r finderRequest) answer(v *vault.Vault) finderResults {
	res := finderResults{seq: r.seq}
	query := strings.TrimSpace(r.query)
	switch r.mode {
	case modeText:
		if query == "" {
			res.rows = r.recentNotes(v)
		} else {
			res.rows, res.summary = r.textResults(v, query)
		}
	case modeNotes:
		if query == "" {
			res.rows = r.recentNotes(v)
		} else {
			res.rows, res.summary = r.noteResults(v, query)
		}
	case modeTags:
		res.rows, res.summary = r.tagResults(v, query)
	case modeHeadings:
		res.rows, res.summary = r.headingResults(v, query)
	}
	return res
}

func (r finderRequest) noteRow(info vault.NoteInfo) finderRow {
	return finderRow{kind: findNote, label: info.Title, detail: r.where(info.Path, info.Title), path: info.Path}
}

func (r finderRequest) where(file, title string) string {
	if rel := r.rel(file); rel != title {
		return rel
	}
	return ""
}

func (r finderRequest) recentNotes(v *vault.Vault) []finderRow {
	rows := []finderRow{{kind: findSection, label: "Recent notes"}}
	seen := map[string]bool{}
	add := func(info vault.NoteInfo) {
		if !seen[info.Path] && len(rows) <= finderRecentRows {
			seen[info.Path] = true
			rows = append(rows, r.noteRow(info))
		}
	}
	for _, file := range r.recent {
		if info, ok := v.Note(file); ok {
			add(info)
		}
	}
	for _, m := range v.FindNotes("", finderRecentRows) {
		add(m.NoteInfo)
	}
	if len(rows) == 1 {
		return nil
	}
	return rows
}

func spanRanges(spans []vault.Span) []textRange {
	out := make([]textRange, len(spans))
	for i, s := range spans {
		out[i] = textRange{s.Start, s.End}
	}
	return out
}

func (r finderRequest) textResults(v *vault.Vault, query string) ([]finderRow, string) {
	results := v.Search(query, vault.SearchOptions{Limit: finderNoteLimit, MaxHitsPerNote: finderHitsLimit})
	var rows []finderRow
	hits := 0
	for _, res := range results {
		hits += res.TotalHits
		note := finderRow{kind: findNote, label: res.Title, ranges: spanRanges(res.TitleRanges), detail: r.where(res.Path, res.Title), path: res.Path}
		if res.TotalHits > 0 {
			note.hint = itoa(res.TotalHits)
			note.line = res.Hits[0].Line
		}
		rows = append(rows, note)
		for _, hit := range inLineOrder(res.Hits) {
			rows = append(rows, finderRow{kind: findHit, label: hit.Text, ranges: spanRanges(hit.Ranges), path: res.Path, line: hit.Line})
		}
		if more := res.TotalHits - len(res.Hits); more > 0 {
			rows = append(rows, finderRow{kind: findMore, label: "+" + plural(more, "more line"), path: res.Path})
		}
	}
	if len(results) == 0 {
		return nil, ""
	}
	notes := plural(len(results), "note")
	if len(results) == finderNoteLimit {
		notes = itoa(len(results)) + "+ notes"
	}
	if hits == 0 {
		return rows, notes
	}
	return rows, plural(hits, "line") + " in " + notes
}

func (r finderRequest) createPath(name string) string {
	name = strings.Trim(path.Clean(strings.TrimSpace(name)), "/")
	if name == "" || name == "." || strings.HasPrefix(name, "..") {
		return ""
	}
	if !vault.IsNote(name) {
		name += ".md"
	}
	return path.Join(r.root, r.folder, name)
}

func (r finderRequest) noteResults(v *vault.Vault, query string) ([]finderRow, string) {
	var rows []finderRow
	matches := v.FindNotes(query, finderNoteLimit)
	for _, m := range matches {
		row := r.noteRow(m.NoteInfo)
		switch m.Field {
		case vault.MatchTitle:
			row.ranges = positionRanges(m.Text, m.Positions)
		case vault.MatchAlias:
			row.hint = "alias " + m.Text
		case vault.MatchPath:
			if base := m.Text[strings.LastIndexByte(m.Text, '/')+1:]; strings.TrimSuffix(base, ".md") == m.Title {
				row.ranges = positionRanges(m.Title, shiftPositions(m.Positions, len(base)-len(m.Text), len(m.Title)))
			}
		}
		rows = append(rows, row)
	}
	summary := plural(len(matches), "note")
	if _, exists := v.Resolve(path.Join(r.root, "_.md"), query); !exists {
		if problem := newNoteNameProblem(query); problem != "" {
			rows = append(rows, finderRow{kind: findNotice, label: "Cannot create “" + query + "”"}, finderRow{kind: findNotice, label: problem})
		} else if file := r.createPath(query); file != "" {
			if _, taken := v.Note(file); !taken {
				rows = append(rows, finderRow{kind: findCreate, label: "Create note “" + query + "”", detail: r.rel(file) + ".md", path: file})
			}
		}
	}
	return rows, summary
}

func (r finderRequest) tagResults(v *vault.Vault, query string) ([]finderRow, string) {
	tags := v.Tags()
	query = strings.TrimPrefix(query, "#")
	ranked := fuzzy.RankFunc(query, len(tags), func(i int) string { return tags[i].Tag }, finderRowLimit)
	var rows []finderRow
	for _, m := range ranked {
		tag := tags[m.Index]
		rows = append(rows, finderRow{
			kind: findTag, label: tag.Tag, tag: tag.Tag, hint: plural(tag.Count, "note"),
			ranges: positionRanges(tag.Tag, m.Positions),
		})
	}
	return rows, plural(len(tags), "tag")
}

type headingRef struct {
	path  string
	title string
	text  string
	level int
	line  int
}

func (r finderRequest) headingResults(v *vault.Vault, query string) ([]finderRow, string) {
	var all []headingRef
	for _, note := range v.Notes() {
		for _, h := range v.Headings(note.Path) {
			if h.Text != "" {
				all = append(all, headingRef{path: note.Path, title: note.Title, text: h.Text, level: h.Level, line: h.Line})
			}
		}
	}
	ranked := fuzzy.RankFunc(query, len(all), func(i int) string { return all[i].text }, finderRowLimit)
	var rows []finderRow
	for _, m := range ranked {
		h := all[m.Index]
		detail := h.title
		if detail == h.text {
			detail = ""
		}
		rows = append(rows, finderRow{
			kind: findHeading, label: h.text, ranges: positionRanges(h.text, m.Positions),
			detail: detail, hint: "H" + itoa(h.level), path: h.path, line: h.line,
		})
	}
	return rows, plural(len(all), "heading")
}

func (f *finder) nextSelectable(from, step int) int {
	for i := from + step; i >= 0 && i < len(f.rows); i += step {
		if f.rows[i].selectable() {
			return i
		}
	}
	return -1
}

func (f *finder) move(step, count int) {
	for ; count > 0; count-- {
		next := f.nextSelectable(f.selected, step)
		if next < 0 {
			break
		}
		f.selected = next
	}
	f.reveal = true
	f.preview.scroll = 0
}

func (f *finder) selectedRow() (finderRow, bool) {
	if f.selected < 0 || f.selected >= len(f.rows) {
		return finderRow{}, false
	}
	return f.rows[f.selected], true
}

func (f *finder) HandleKey(e plugin.KeyEvent) bool {
	page := max(1, f.listH-1)
	switch e.Key {
	case "esc":
		return false
	case "up":
		f.move(-1, 1)
	case "down":
		f.move(1, 1)
	case "pgup":
		f.move(-1, page)
	case "pgdown":
		f.move(1, page)
	case "ctrl+home":
		f.selected = -1
		f.move(1, 1)
	case "ctrl+end":
		f.selected = len(f.rows)
		f.move(-1, 1)
	case "alt+up":
		f.preview.scroll -= 3
	case "alt+down":
		f.preview.scroll += 3
	case "enter":
		f.accept(true)
	case "alt+enter", "ctrl+enter":
		f.accept(false)
	case "ctrl+r", "ctrl+h":
		if f.mode == modeText {
			query := f.input.Value()
			f.handle.Close()
			f.p.promptVaultReplace(query)
		}
	case "tab":
		f.setMode((f.mode+1)%modeCount, f.input.Value())
	case "shift+tab":
		f.setMode((f.mode+modeCount-1)%modeCount, f.input.Value())
	case "backspace":
		if f.input.Value() == "" && f.mode != modeText {
			f.setMode(modeText, "")
			return true
		}
		f.input.HandleKey(e)
	default:
		f.input.HandleKey(e)
	}
	return true
}

func (f *finder) HandleMouse(plugin.MouseEvent) bool { return false }

func (f *finder) HandlePaste(text string) bool { return f.input.HandlePaste(text) }

func (f *finder) accept(closing bool) {
	if !f.loaded || f.input.Value() != f.answered {
		f.deferred, f.deferredClosing = true, closing
		f.run()
		return
	}
	row, ok := f.selectedRow()
	if !ok {
		return
	}
	p := f.p
	switch row.kind {
	case findTag:
		f.setMode(modeText, tagQuery(row.tag))
	case findCreate:
		f.handle.Close()
		p.createAndOpen(row.path)
	case findNote, findHit, findHeading:
		if closing {
			f.handle.Close()
		}
		f.openRow(row)
	}
}

func (f *finder) openRow(row finderRow) {
	p := f.p
	pos := buffer.Pos{Line: row.line}
	if row.kind == findHit && len(row.ranges) > 0 {
		pos.Col = row.ranges[0].start
	}
	d, err := p.navigate(row.path, pos)
	if err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+p.h.RelPath(row.path)+": "+plugin.ErrorReason(err))
		return
	}
	if row.kind == findHit && len(row.ranges) > 0 {
		p.h.RevealRange(d, buffer.Range{Start: pos, End: buffer.Pos{Line: row.line, Col: row.ranges[0].end}})
		p.trackActive()
	}
}

func inLineOrder(hits []vault.Hit) []vault.Hit {
	ordered := slices.Clone(hits)
	slices.SortStableFunc(ordered, func(a, b vault.Hit) int { return a.Line - b.Line })
	return ordered
}
