package links

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	backlinksPanelID = ID + ".backlinks"
	linkButtonLabel  = " Link "
)

type backRowKind int

const (
	backSection backRowKind = iota
	backGroup
	backEntry
	backNote
	backGap
)

type backRow struct {
	kind     backRowKind
	label    string
	count    int
	source   string
	line     int
	match    textRange
	context  string
	unlinked bool
}

func (r backRow) selectable() bool { return r.kind == backGroup || r.kind == backEntry }

func (r backRow) sameTarget(o backRow) bool {
	return r.kind == o.kind && r.source == o.source && r.line == o.line && r.match == o.match && r.unlinked == o.unlinked
}

type backlinksPanel struct {
	p        *Plugin
	target   string
	title    string
	rows     []backRow
	selected int
	offset   int
	height   int
	reveal   bool
	onButton bool
	stale    bool
	scanning bool
	seq      int
	linked   []vault.Backlink
	mentions []vault.Mention
	queue    []func(done func())
}

func (p *Plugin) registerBacklinks() {
	b := &backlinksPanel{p: p, stale: true, selected: -1}
	p.backlinks = b
	p.h.AddPanel(plugin.Panel{ID: backlinksPanelID, Title: "Backlinks", Icon: icons.Link, Dock: plugin.DockRight, Order: 20, Component: b})
	p.h.AddCommand(plugin.Command{
		ID: ID + ".backlinks", Title: "Backlinks", Category: "Links", Keys: []string{"alt+b"},
		Checked: func() bool { return p.h.PanelVisible(backlinksPanelID) },
		Run:     p.toggleBacklinks,
	})
	p.onIndexChange(func() { b.stale = true })
	p.h.AddDocumentListener(func(e plugin.DocumentEvent) {
		if e.Kind != plugin.DocumentChanged {
			b.stale = true
		}
	})
}

func (p *Plugin) toggleBacklinks() {
	if p.h.PanelVisible(backlinksPanelID) {
		p.h.HidePanel(backlinksPanelID)
		p.h.FocusEditor()
		return
	}
	p.backlinks.stale = true
	p.h.FocusPanel(backlinksPanelID)
}

func (b *backlinksPanel) refresh() {
	b.stale = false
	target, title := "", ""
	if d, ok := b.p.activeNote(); ok {
		target, title = d.Path(), b.p.noteTitle(d.Path())
	}
	if target != b.target {
		b.mentions, b.offset, b.selected, b.onButton = nil, 0, -1, false
	}
	b.target, b.title = target, title
	b.seq++
	if target == "" {
		b.linked, b.mentions, b.scanning = nil, nil, false
		b.rebuild()
		return
	}
	v := b.p.h.Vault()
	b.linked = v.Backlinks(target)
	b.scanning = true
	seq := b.seq
	plugin.Async(b.p.h, func() ([]vault.Mention, error) { return v.UnlinkedMentions(target), nil }, func(found []vault.Mention, _ error) {
		if seq != b.seq {
			return
		}
		b.mentions, b.scanning = found, false
		b.rebuild()
	})
	b.rebuild()
}

func (b *backlinksPanel) rebuild() {
	var previous backRow
	hadSelection := b.selected >= 0 && b.selected < len(b.rows)
	ordinal := -1
	if hadSelection {
		previous = b.rows[b.selected]
		ordinal = ordinalOf(b.rows, b.selected)
	}
	b.rows = b.buildRows()
	b.selected = -1
	if hadSelection {
		for i, row := range b.rows {
			if row.sameTarget(previous) {
				b.selected = i
				break
			}
		}
		if b.selected < 0 {
			b.selected = rowAtOrdinal(b.rows, previous, ordinal)
			b.onButton = b.onButton && b.selected >= 0 && b.rows[b.selected].unlinked && b.rows[b.selected].kind == backEntry
			b.reveal = b.selected >= 0
		}
	}
	if b.selected < 0 {
		b.onButton = false
		b.selected = b.nextSelectable(-1, 1)
	}
}

func sameSlot(a, b backRow) bool { return a.kind == b.kind && a.unlinked == b.unlinked }

func ordinalOf(rows []backRow, index int) int {
	n := 0
	for i := 0; i < index; i++ {
		if sameSlot(rows[i], rows[index]) {
			n++
		}
	}
	return n
}

func rowAtOrdinal(rows []backRow, like backRow, ordinal int) int {
	last := -1
	for i, row := range rows {
		if !sameSlot(row, like) {
			continue
		}
		if ordinal == 0 {
			return i
		}
		ordinal--
		last = i
	}
	return last
}

func (b *backlinksPanel) buildRows() []backRow {
	if b.target == "" {
		return nil
	}
	rows := []backRow{{kind: backSection, label: "Linked mentions", count: len(b.linked)}}
	if len(b.linked) == 0 {
		rows = append(rows, backRow{kind: backNote, label: "No other note links here yet"})
	}
	for i, link := range b.linked {
		if i == 0 || b.linked[i-1].Source != link.Source {
			rows = append(rows, backRow{kind: backGroup, label: link.SourceTitle, source: link.Source, count: countFrom(b.linked[i:], link.Source)})
		}
		rows = append(rows, backRow{kind: backEntry, source: link.Source, line: link.Line, match: textRange{link.Start, link.End}, context: link.Context})
	}
	rows = append(rows, backRow{kind: backGap}, backRow{kind: backSection, label: "Unlinked mentions", count: len(b.mentions)})
	switch {
	case len(b.mentions) == 0 && b.scanning:
		rows = append(rows, backRow{kind: backNote, label: b.p.h.Icons().Label("Searching your notes…")})
	case len(b.mentions) == 0:
		rows = append(rows, backRow{kind: backNote, label: "No unlinked mentions"})
	}
	for i, m := range b.mentions {
		if i == 0 || b.mentions[i-1].Source != m.Source {
			rows = append(rows, backRow{kind: backGroup, label: m.SourceTitle, source: m.Source, count: mentionsFrom(b.mentions[i:], m.Source), unlinked: true})
		}
		rows = append(rows, backRow{kind: backEntry, source: m.Source, line: m.Line, match: textRange{m.Start, m.End}, context: m.Context, unlinked: true})
	}
	return rows
}

func countFrom(links []vault.Backlink, source string) int {
	n := 0
	for n < len(links) && links[n].Source == source {
		n++
	}
	return n
}

func mentionsFrom(mentions []vault.Mention, source string) int {
	n := 0
	for n < len(mentions) && mentions[n].Source == source {
		n++
	}
	return n
}

func (b *backlinksPanel) nextSelectable(from, step int) int {
	for i := from + step; i >= 0 && i < len(b.rows); i += step {
		if b.rows[i].selectable() {
			return i
		}
	}
	return -1
}

func (b *backlinksPanel) move(step, count int) {
	for ; count > 0; count-- {
		next := b.nextSelectable(b.selected, step)
		if next < 0 {
			break
		}
		b.selected = next
	}
	b.onButton = false
	b.reveal = true
}

func (b *backlinksPanel) selectedRow() (backRow, bool) {
	if b.selected < 0 || b.selected >= len(b.rows) {
		return backRow{}, false
	}
	return b.rows[b.selected], true
}

func (b *backlinksPanel) HandleKey(e plugin.KeyEvent) bool {
	row, ok := b.selectedRow()
	page := max(1, b.height-2)
	switch e.Key {
	case "up":
		b.move(-1, 1)
	case "down":
		b.move(1, 1)
	case "pgup":
		b.move(-1, page)
	case "pgdown":
		b.move(1, page)
	case "home":
		b.selected = -1
		b.move(1, 1)
	case "end":
		b.selected = len(b.rows)
		b.move(-1, 1)
	case "right":
		if !ok || row.kind != backEntry || !row.unlinked {
			return false
		}
		b.onButton = true
	case "left":
		if !b.onButton {
			return false
		}
		b.onButton = false
	case "enter":
		if !ok {
			return false
		}
		b.activate(row, b.onButton)
	default:
		return false
	}
	return true
}

func (b *backlinksPanel) activate(row backRow, button bool) {
	switch {
	case row.kind == backEntry && row.unlinked && button:
		b.linkMention(row)
	case row.kind == backEntry:
		b.open(row.source, buffer.Pos{Line: row.line, Col: row.match.start})
	case row.kind == backGroup:
		b.open(row.source, buffer.Pos{})
	}
}

func (b *backlinksPanel) open(file string, pos buffer.Pos) {
	if _, err := b.p.navigate(file, pos); err != nil {
		b.p.h.Toast(plugin.ToastError, "Could not open "+b.p.h.RelPath(file)+": "+plugin.ErrorReason(err))
	}
}

func (b *backlinksPanel) HandleMouse(e plugin.MouseEvent) bool {
	if e.Action != draw.MouseWheel {
		return false
	}
	b.offset = max(0, min(b.offset+3*e.WheelY, len(b.rows)-b.height))
	return true
}

func (b *backlinksPanel) clampScroll(height int) {
	if height != b.height {
		b.height, b.reveal = height, true
	}
	if b.reveal && b.selected >= 0 {
		if b.selected < b.offset {
			b.offset = b.selected
			for b.offset > 0 && !b.rows[b.offset-1].selectable() && b.rows[b.offset-1].kind != backGap {
				b.offset--
			}
		}
		if b.selected >= b.offset+height {
			b.offset = b.selected - height + 1
		}
	}
	b.reveal = false
	b.offset = max(0, min(b.offset, len(b.rows)-height))
}

func (b *backlinksPanel) Draw(c draw.Canvas, focused bool) {
	if b.stale {
		b.refresh()
	}
	w, h := c.Size()
	if w < 6 || h < 2 {
		return
	}
	surface := c.Style(theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	if b.target == "" {
		c.TextTruncated(1, 1, w-2, "Open a note in this folder", muted)
		c.TextTruncated(1, 2, w-2, "to see what links to it.", muted)
		return
	}
	c.TextTruncated(1, 0, w-2, b.title, c.StyleOn(theme.SidebarItem, theme.Sidebar).With(draw.Bold))
	listH := h - 1
	hint := ""
	if row, ok := b.selectedRow(); ok && focused && h > 6 {
		hint = b.hintFor(row)
		listH--
	}
	b.clampScroll(listH)
	bar := draw.Scrollbar{Total: len(b.rows), Visible: listH, Offset: b.offset}
	rowW := w
	if bar.Needed() {
		rowW--
	}
	list := c.Sub(draw.Rect{Y: 1, W: rowW, H: listH})
	for y := 0; y < listH && b.offset+y < len(b.rows); y++ {
		b.drawRow(list, y, b.offset+y, surface, focused)
	}
	if bar.Needed() {
		bar.Draw(c, draw.Rect{X: rowW, Y: 1, W: 1, H: listH}, func(offset int) { b.offset = offset })
	}
	if hint != "" {
		c.TextTruncated(1, h-1, w-2, hint, muted)
	}
}

func (b *backlinksPanel) hintFor(row backRow) string {
	arrow := b.p.h.Icons().Glyph(chevron)
	switch {
	case row.kind == backEntry && row.unlinked && b.onButton:
		return "Enter links this mention"
	case row.kind == backEntry && row.unlinked:
		return b.p.h.Icons().Label("Enter opens · ") + arrow + " Link"
	}
	return "Enter opens the note"
}

func (b *backlinksPanel) drawRow(c draw.Canvas, y, index int, surface draw.Style, focused bool) {
	row, w := b.rows[index], c.Width()
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	st := c.StyleOn(theme.SidebarItem, theme.Sidebar)
	selected := index == b.selected
	if selected && row.selectable() {
		st = c.Style(theme.SidebarItemSelected)
		if !focused {
			st = st.Without(draw.Bold)
		}
		c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
		muted = st
	}
	switch row.kind {
	case backSection:
		count := itoa(row.count)
		c.TextTruncated(1, y, w-3-len(count), strings.ToUpper(row.label), muted.With(draw.Bold))
		c.TextRight(w-1, y, count, muted)
	case backNote:
		c.TextTruncated(2, y, w-3, row.label, muted)
	case backGroup:
		count := itoa(row.count)
		icon := c.Icon(icons.Markdown) + " "
		x := 1 + c.Text(1, y, icon, st)
		c.TextTruncated(x, y, w-x-2-len(count), row.label, st.With(draw.Bold))
		c.TextRight(w-1, y, count, muted)
		c.OnMouse(draw.Rect{Y: y, W: w, H: 1}, b.clickRow(index, false))
	case backEntry:
		b.drawEntry(c, y, index, row, st, selected)
	}
}

func (b *backlinksPanel) drawEntry(c draw.Canvas, y, index int, row backRow, st draw.Style, selected bool) {
	w := c.Width()
	textW := w - 4
	c.OnMouse(draw.Rect{Y: y, W: w, H: 1}, b.clickRow(index, false))
	if row.unlinked {
		buttonW := draw.TextWidth(linkButtonLabel)
		button := c.Style(theme.Button)
		if selected && b.onButton {
			button = c.Style(theme.ButtonFocused)
		}
		zone := draw.Rect{X: w - 1 - buttonW, Y: y, W: buttonW, H: 1}
		c.Text(zone.X, y, linkButtonLabel, button)
		c.OnMouse(zone, b.clickRow(index, true))
		textW -= buttonW + 1
	}
	text, ranges := excerpt(row.context, []textRange{row.match}, textW, c.Icon(ellipsis))
	match := c.Style(theme.PickerMatch).Over(st).With(draw.Bold)
	drawRanges(c, 3, y, textW, text, ranges, st, match)
}

func (b *backlinksPanel) clickRow(index int, button bool) draw.MouseHandler {
	return func(e draw.MouseEvent) {
		if e.Action != draw.MousePress || e.Button != draw.ButtonLeft || index >= len(b.rows) {
			return
		}
		b.selected, b.onButton = index, button
		b.activate(b.rows[index], button)
	}
}

func wikilinkFor(name, mention string) string {
	if strings.EqualFold(name, mention) {
		return wikiOpen + mention + wikiClose
	}
	return wikiOpen + name + "|" + mention + wikiClose
}

var errMentionMoved = errors.New("the note changed since the mention was found")

func rewriteMention(text string, line int, match textRange, want, name string) (string, error) {
	start := 0
	for i := 0; i < line; i++ {
		next := strings.IndexByte(text[start:], '\n')
		if next < 0 {
			return "", errMentionMoved
		}
		start += next + 1
	}
	end := len(text)
	if next := strings.IndexByte(text[start:], '\n'); next >= 0 {
		end = start + next
	}
	found, ok := relocateMention(strings.TrimSuffix(text[start:end], "\r"), match, want)
	if !ok {
		return "", errMentionMoved
	}
	from, to := start+found.start, start+found.end
	return text[:from] + wikilinkFor(name, text[from:to]) + text[to:], nil
}

func relocateMention(line string, at textRange, want string) (textRange, bool) {
	if at.start >= 0 && at.end <= len(line) && at.start < at.end && strings.EqualFold(line[at.start:at.end], want) {
		return at, true
	}
	links := mdlink.Parse(line).LinksOnLine(0)
	lower, needle := strings.ToLower(line), strings.ToLower(want)
	best, found := textRange{}, false
	for from := 0; needle != "" && len(lower) == len(line); {
		i := strings.Index(lower[from:], needle)
		if i < 0 {
			break
		}
		r := textRange{from + i, from + i + len(needle)}
		from = r.end
		if !standaloneMention(line, r, links) {
			continue
		}
		if !found || abs(r.start-at.start) < abs(best.start-at.start) {
			best, found = r, true
		}
	}
	return best, found
}

func standaloneMention(line string, r textRange, links []mdlink.Link) bool {
	if before, _ := utf8.DecodeLastRuneInString(line[:r.start]); r.start > 0 && wordRune(before) {
		return false
	}
	if after, _ := utf8.DecodeRuneInString(line[r.end:]); r.end < len(line) && wordRune(after) {
		return false
	}
	for _, l := range links {
		if r.start < l.End && l.Start < r.end {
			return false
		}
	}
	return !mdlink.InertAt(line, r.start)
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

func (b *backlinksPanel) linkMention(row backRow) {
	p := b.p
	name := p.linkTextFor(b.target)
	want := row.context[row.match.start:row.match.end]
	title := p.noteTitle(row.source)
	for _, d := range p.h.Documents() {
		if d.Path() == row.source {
			if b.linkInDocument(d, row, want, name, title) {
				b.consume(row, wikilinkFor(name, want))
			}
			return
		}
	}
	b.consume(row, wikilinkFor(name, want))
	v, files := p.h.Vault(), p.h.FS()
	b.enqueue(func(done func()) {
		plugin.Async(p.h, func() (struct{}, error) {
			data, err := files.ReadFile(row.source)
			if err != nil {
				return struct{}{}, err
			}
			rewritten, err := rewriteMention(string(data), row.line, row.match, want, name)
			if err != nil {
				return struct{}{}, err
			}
			if err := files.WriteFile(row.source, []byte(rewritten)); err != nil {
				return struct{}{}, err
			}
			v.Update(row.source, rewritten)
			return struct{}{}, nil
		}, func(_ struct{}, err error) {
			b.reportLinked(title, err)
			if err != nil {
				b.stale = true
			}
			p.indexChanged()
			done()
		})
	})
}

func (b *backlinksPanel) enqueue(job func(done func())) {
	b.queue = append(b.queue, job)
	if len(b.queue) == 1 {
		b.runNext()
	}
}

func (b *backlinksPanel) runNext() {
	if len(b.queue) == 0 {
		return
	}
	b.queue[0](func() {
		b.queue = b.queue[1:]
		b.runNext()
	})
}

func (b *backlinksPanel) consume(row backRow, link string) {
	kept := b.mentions[:0]
	delta := len(link) - (row.match.end - row.match.start)
	for _, m := range b.mentions {
		switch {
		case m.Source != row.source || m.Line != row.line:
		case m.Start == row.match.start:
			continue
		default:
			m.Context = m.Context[:row.match.start] + link + m.Context[row.match.end:]
			if m.Start > row.match.start {
				m.Start, m.End = m.Start+delta, m.End+delta
			}
		}
		kept = append(kept, m)
	}
	b.mentions = kept
	b.rebuild()
}

func (b *backlinksPanel) linkInDocument(d plugin.Document, row backRow, want, name, title string) bool {
	buf := d.Buffer()
	var at textRange
	ok := row.line < buf.LineCount()
	if ok {
		at, ok = relocateMention(buf.Line(row.line), row.match, want)
	}
	if !ok {
		b.reportLinked(title, errMentionMoved)
		b.stale = true
		return false
	}
	found := buf.Line(row.line)[at.start:at.end]
	err := d.Apply([]buffer.Edit{{
		Range: buffer.Range{Start: buffer.Pos{Line: row.line, Col: at.start}, End: buffer.Pos{Line: row.line, Col: at.end}},
		Text:  wikilinkFor(name, found),
	}})
	b.reportLinked(title, err)
	return err == nil && at == row.match
}

func (b *backlinksPanel) reportLinked(title string, err error) {
	if err != nil {
		b.p.h.Toast(plugin.ToastWarn, "Could not link the mention in "+title+": "+err.Error())
		return
	}
	b.p.h.Toast(plugin.ToastSuccess, "Linked the mention in "+title)
}
