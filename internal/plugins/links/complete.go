package links

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	completionLimit = 40
	wikiOpen        = "[["
	wikiClose       = "]]"
	formatTable     = "mdedit.table-format"
)

type completionState struct {
	dismissedDoc  int
	dismissedAt   buffer.Pos
	hasDismissed  bool
	lastEmpty     bool
	localHeadings []mdlink.Heading
	closed        *closedLink
}

type closedLink struct {
	docID  int
	line   int
	before string
	after  string
}

type noteChoice struct {
	path  string
	alias string
}

type headingChoice struct {
	text string
}

type blockChoice struct {
	id string
}

func (p *Plugin) registerCompletion() {
	p.h.AddTextInputObserver(p.completeWhileTyping)
	p.h.AddCursorListener(p.forgetClosedLink)
}

func (p *Plugin) rememberClosedLink(d plugin.Document) {
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	p.complete.closed = nil
	if strings.HasSuffix(line[:cur.Col], wikiClose) {
		p.complete.closed = &closedLink{docID: d.ID(), line: cur.Line, before: line[:cur.Col], after: line[cur.Col:]}
	}
}

func (p *Plugin) forgetClosedLink(d plugin.Document) {
	c := p.complete.closed
	if c == nil || c.docID != d.ID() {
		return
	}
	cur := d.Buffer().Cursor()
	if cur.Line != c.line || cur.Col < len(c.before) || cur.Col > len(c.before)+1 {
		p.complete.closed = nil
	}
}

func (p *Plugin) continueClosedLink(d plugin.Document, text string) bool {
	c := p.complete.closed
	p.complete.closed = nil
	if c == nil || c.docID != d.ID() || (text != "#" && text != "|" && text != "^") || text == "|" && p.h.CommandEnabled(formatTable) {
		return false
	}
	b := d.Buffer()
	cur := b.Cursor()
	if b.HasSelection() || cur.Line != c.line || cur.Col != len(c.before)+len(text) || b.Line(cur.Line) != c.before+text+c.after {
		return false
	}
	inside := len(c.before) - len(wikiClose)
	b.BreakUndo()
	edit := buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: inside}, End: cur}, Text: text + wikiClose}
	if err := d.Apply([]buffer.Edit{edit}); err != nil {
		return false
	}
	b.MoveTo(buffer.Pos{Line: cur.Line, Col: inside + len(text)}, false)
	b.BreakUndo()
	return true
}

func (p *Plugin) completeWhileTyping(d plugin.Document, text string) {
	if p.continueClosedLink(d, text) && text == "|" {
		return
	}
	b := d.Buffer()
	cur := b.Cursor()
	if b.HasSelection() || !proseLine(d, cur.Line) {
		return
	}
	line := b.Line(cur.Line)
	if c, ok := mdlink.CompletionAt(line, cur.Col); ok {
		p.startLinkCompletion(d, buffer.Pos{Line: cur.Line, Col: linkOpenCol(c, line)}, text)
		return
	}
	if start, ok := tagStart(line, cur.Col); ok && !p.h.CompletionVisible() {
		p.startTagCompletion(d, buffer.Pos{Line: cur.Line, Col: start})
	}
}

func linkOpenCol(c mdlink.Completion, line string) int {
	return strings.LastIndex(line[:c.Start], wikiOpen) + len(wikiOpen)
}

func (p *Plugin) startLinkCompletion(d plugin.Document, start buffer.Pos, typed string) {
	state := &p.complete
	freshlyOpened := typed == "["
	if p.h.CompletionVisible() && !freshlyOpened {
		return
	}
	if state.hasDismissed && state.dismissedDoc == d.ID() && state.dismissedAt == start && !freshlyOpened {
		return
	}
	state.hasDismissed = false
	state.localHeadings = nil
	p.h.ShowCompletion(plugin.Completion{
		Doc: d, Start: start,
		Items: func(string) []plugin.CompletionItem {
			items := p.linkItems(d)
			state.lastEmpty = len(items) == 0
			return items
		},
		Accept: func(item plugin.CompletionItem, _ string) { p.acceptLink(d, item) },
		Cancel: func() {
			if !state.lastEmpty {
				state.hasDismissed, state.dismissedDoc, state.dismissedAt = true, d.ID(), start
			}
		},
	})
}

func (p *Plugin) linkItems(d plugin.Document) []plugin.CompletionItem {
	cur := d.Buffer().Cursor()
	c, ok := mdlink.CompletionAt(d.Buffer().Line(cur.Line), cur.Col)
	if !ok {
		return nil
	}
	switch c.Kind {
	case mdlink.CompleteNote:
		return p.noteItems(c.Query)
	case mdlink.CompleteHeading:
		return p.headingItems(d, c)
	case mdlink.CompleteBlock:
		return p.blockItems(d, c)
	}
	return nil
}

func (p *Plugin) blocksFor(d plugin.Document, note string) []mdlink.Block {
	if note == "" {
		return mdlink.Blocks(d.Buffer().Text())
	}
	file, ok := p.h.Vault().Resolve(p.sourcePath(d), note)
	if !ok {
		return nil
	}
	for _, open := range p.h.Documents() {
		if open.Path() == file {
			return mdlink.Blocks(open.Buffer().Text())
		}
	}
	return p.h.Vault().Blocks(file)
}

func (p *Plugin) blockItems(d plugin.Document, c mdlink.Completion) []plugin.CompletionItem {
	blocks := p.blocksFor(d, c.Note)
	ranked := fuzzy.RankFunc(strings.TrimSpace(c.Query), len(blocks), func(i int) string { return blocks[i].ID }, completionLimit)
	var items []plugin.CompletionItem
	for _, r := range ranked {
		block := blocks[r.Index]
		items = append(items, plugin.CompletionItem{
			Label: "^" + block.ID, Detail: block.Text, Icon: icons.Link, HasIcon: true,
			Positions: shiftPositions(r.Positions, 1, len(block.ID)+1), Data: blockChoice{id: block.ID},
		})
	}
	return items
}

func (p *Plugin) noteItems(query string) []plugin.CompletionItem {
	var items []plugin.CompletionItem
	for _, m := range p.h.Vault().FindNotes(strings.TrimSpace(query), completionLimit) {
		item := plugin.CompletionItem{
			Label: m.Title, Detail: p.relNoExt(m.Path), Icon: icons.Markdown, HasIcon: true,
			Data: noteChoice{path: m.Path},
		}
		if item.Detail == item.Label {
			item.Detail = ""
		}
		switch m.Field {
		case vault.MatchTitle:
			item.Positions = m.Positions
		case vault.MatchAlias:
			item.Label, item.Positions = m.Text, m.Positions
			item.Detail = "alias of " + m.Title
			item.Data = noteChoice{path: m.Path, alias: m.Text}
		case vault.MatchPath:
			if m.Title == strings.TrimSuffix(m.Text[strings.LastIndexByte(m.Text, '/')+1:], ".md") {
				item.Positions = shiftPositions(m.Positions, -(strings.LastIndexByte(m.Text, '/') + 1), len(m.Title))
			}
		}
		items = append(items, item)
	}
	return items
}

func shiftPositions(positions []int, by, limit int) []int {
	var out []int
	for _, pos := range positions {
		if shifted := pos + by; shifted >= 0 && shifted < limit {
			out = append(out, shifted)
		}
	}
	return out
}

func (p *Plugin) headingsFor(d plugin.Document, note string) []mdlink.Heading {
	if note == "" {
		if p.complete.localHeadings == nil {
			p.complete.localHeadings = mdlink.Parse(d.Buffer().Text()).Headings
		}
		return p.complete.localHeadings
	}
	file, ok := p.h.Vault().Resolve(p.sourcePath(d), note)
	if !ok {
		return nil
	}
	return p.h.Vault().Headings(file)
}

func (p *Plugin) headingItems(d plugin.Document, c mdlink.Completion) []plugin.CompletionItem {
	headings := p.headingsFor(d, c.Note)
	ranked := fuzzy.RankFunc(strings.TrimSpace(c.Query), len(headings), func(i int) string { return headings[i].Text }, completionLimit)
	var items []plugin.CompletionItem
	for _, r := range ranked {
		h := headings[r.Index]
		items = append(items, plugin.CompletionItem{
			Label: h.Text, Detail: "H" + itoa(h.Level), Icon: icons.Outline, HasIcon: true,
			Positions: r.Positions, Data: headingChoice{text: h.Text},
		})
	}
	return items
}

func (p *Plugin) acceptLink(d plugin.Document, item plugin.CompletionItem) {
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	c, ok := mdlink.CompletionAt(line, cur.Col)
	if !ok {
		return
	}
	var insert string
	switch choice := item.Data.(type) {
	case noteChoice:
		insert = p.linkTextFor(choice.path)
		if choice.alias != "" && !strings.EqualFold(choice.alias, insert) {
			insert += p.aliasBar() + choice.alias
		}
	case headingChoice:
		insert = choice.text
	case blockChoice:
		insert = choice.id
	default:
		return
	}
	edit, cursorCol := closeLink(line, c, insert)
	edit.Range.Start.Line, edit.Range.End.Line = cur.Line, cur.Line
	if err := d.Apply([]buffer.Edit{edit}); err != nil {
		p.h.Toast(plugin.ToastError, "Could not insert the link: "+err.Error())
		return
	}
	b.MoveTo(buffer.Pos{Line: cur.Line, Col: cursorCol}, false)
	if p.h.CommandEnabled(formatTable) {
		p.h.RunCommand(formatTable)
	}
	if _, note := item.Data.(noteChoice); note {
		p.rememberClosedLink(d)
	}
}

func (p *Plugin) aliasBar() string {
	if p.h.CommandEnabled(formatTable) {
		return `\|`
	}
	return "|"
}

func closeLink(line string, c mdlink.Completion, insert string) (edit buffer.Edit, cursorCol int) {
	end := c.End
	rest := line[end:]
	switch {
	case strings.HasPrefix(rest, wikiClose):
		end += len(wikiClose)
		insert += wikiClose
		cursorCol = c.Start + len(insert)
	case c.Closed:
		cursorCol = c.Start + len(insert)
	default:
		if strings.HasPrefix(rest, "]") {
			end++
		}
		insert += wikiClose
		cursorCol = c.Start + len(insert)
	}
	edit = buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Col: c.Start}, End: buffer.Pos{Col: end}}, Text: insert}
	return edit, cursorCol
}

func (p *Plugin) linkTextFor(target string) string {
	rel := p.relNoExt(target)
	v := p.h.Vault()
	var others []string
	for _, n := range v.Notes() {
		if n.Path != target {
			others = append(others, strings.ToLower(p.relNoExt(n.Path)))
		}
	}
	parts := strings.Split(rel, "/")
	for i := len(parts) - 1; i > 0; i-- {
		candidate := strings.Join(parts[i:], "/")
		if suffixUnique(strings.ToLower(candidate), others) {
			if got, ok := v.Resolve(target, candidate); ok && got == target {
				return candidate
			}
		}
	}
	return rel
}

func suffixUnique(candidate string, others []string) bool {
	for _, other := range others {
		if other == candidate || strings.HasSuffix(other, "/"+candidate) {
			return false
		}
	}
	return true
}

func isTagRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '/'
}

func tagStart(line string, col int) (start int, ok bool) {
	i := col
	for i > 0 {
		r, size := utf8.DecodeLastRuneInString(line[:i])
		if !isTagRune(r) {
			break
		}
		i -= size
	}
	if i == 0 || line[i-1] != '#' {
		return 0, false
	}
	hash := i - 1
	if hash > 0 {
		if r, _ := utf8.DecodeLastRuneInString(line[:hash]); !unicode.IsSpace(r) {
			return 0, false
		}
	}
	if strings.TrimSpace(line[:hash]) == "" && i == col {
		return 0, false
	}
	if strings.Count(line[:hash], "`")%2 == 1 {
		return 0, false
	}
	return i, true
}

func (p *Plugin) startTagCompletion(d plugin.Document, start buffer.Pos) {
	p.h.ShowCompletion(plugin.Completion{
		Doc: d, Start: start,
		Items: func(query string) []plugin.CompletionItem { return p.tagItems(query) },
	})
}

func (p *Plugin) tagItems(query string) []plugin.CompletionItem {
	for _, r := range query {
		if !isTagRune(r) {
			return nil
		}
	}
	tags := p.h.Vault().Tags()
	ranked := fuzzy.RankFunc(query, len(tags), func(i int) string { return tags[i].Tag }, completionLimit)
	var items []plugin.CompletionItem
	for _, r := range ranked {
		tag := tags[r.Index]
		if tag.Tag == query {
			continue
		}
		items = append(items, plugin.CompletionItem{
			Label: tag.Tag, Detail: plural(tag.Count, "note"), Insert: tag.Tag,
			Icon: icons.Tag, HasIcon: true, Positions: r.Positions,
		})
	}
	return items
}
