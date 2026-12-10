package spell

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/proofing"
)

type source struct{ p *Plugin }

func (s source) Kind() proofing.Kind { return proofing.Spelling }

func (s source) Revision() uint64 { return s.p.revision + s.p.checker.Revision() }

func (s source) Problems(d plugin.Document) []proofing.Problem {
	p := s.p
	if !p.checks(d) {
		return nil
	}
	st := p.state(d)
	p.flushPending(d, st)
	b := d.Buffer()
	var out []proofing.Problem
	for line := range st.entries {
		e := &st.entries[line]
		if !e.checked || len(e.issues) == 0 || e.text != b.Line(line) {
			continue
		}
		for _, m := range e.issues {
			if !p.hiddenWhileTyping(d, line, m) {
				out = append(out, p.problem(misspelling{line: line, Misspelling: m}))
			}
		}
	}
	return out
}

func (s source) find(d plugin.Document, problem proofing.Problem) (misspelling, bool) {
	m, ok := s.p.misspellingAt(d, problem.Range.Start)
	return m, ok && m.textRange() == problem.Range
}

func (s source) Actions(d plugin.Document, problem proofing.Problem) []plugin.MenuItem {
	m, ok := s.find(d, problem)
	if !ok {
		return nil
	}
	return s.p.quickFixes(d, m)
}

func (s source) Fix(d plugin.Document, problem proofing.Problem) bool {
	m, ok := s.find(d, problem)
	if !ok {
		return false
	}
	suggestions := s.p.checker.Suggest(m.Word, 1)
	if len(suggestions) == 0 {
		return false
	}
	s.p.replace(d, m, suggestions[0])
	return true
}

func (s source) AddToDictionary(d plugin.Document, problem proofing.Problem) bool {
	return s.p.addWord(problem.Excerpt)
}

func (s source) Dismiss(d plugin.Document, problem proofing.Problem) { s.p.ignoreAll(problem.Excerpt) }

func (p *Plugin) quickFixes(d plugin.Document, m misspelling) []plugin.MenuItem {
	var items []plugin.MenuItem
	for _, suggestion := range p.checker.Suggest(m.Word, suggestionCount) {
		items = append(items, plugin.MenuItem{Title: suggestion, Primary: true, Run: func() { p.replace(d, m, suggestion) }})
	}
	if len(items) == 0 {
		items = append(items, plugin.MenuItem{Title: "No Suggestions", Primary: true, Enabled: func() bool { return false }})
	}
	return append(items,
		plugin.Separator(),
		plugin.ActionItem("Add to Dictionary", func() { p.addWord(m.Word) }),
		plugin.ActionItem("Ignore Once", func() { p.ignoreOnce(d, m) }),
		plugin.ActionItem("Ignore All", func() { p.ignoreAll(m.Word) }),
		plugin.Separator(),
		plugin.CommandItem(CheckCommand),
	)
}

func (p *Plugin) contextMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	if ctx.Doc == nil {
		return nil
	}
	m, ok := p.misspellingAt(ctx.Doc, ctx.Pos)
	if !ok {
		return nil
	}
	return p.quickFixes(ctx.Doc, m)
}

func (p *Plugin) stillThere(d plugin.Document, m misspelling) bool {
	b := d.Buffer()
	return m.line < b.LineCount() && m.End <= len(b.Line(m.line)) && b.Line(m.line)[m.Start:m.End] == m.Word
}

func (p *Plugin) replace(d plugin.Document, m misspelling, with string) bool {
	if !p.stillThere(d, m) {
		return false
	}
	p.typing.active = false
	if err := proofing.Replace(d, m.textRange(), with); err != nil {
		p.report(err)
		return false
	}
	return true
}

func (p *Plugin) addWord(word string) bool {
	if !p.checker.AddWord(word) {
		return false
	}
	store := p.h.Config()
	plugin.Async(p.h, func() (struct{}, error) { return struct{}{}, store.AddDictionaryWord(word) }, func(_ struct{}, err error) {
		if err != nil {
			p.h.Toast(plugin.ToastError, "Could not save the dictionary: "+err.Error())
		}
	})
	p.refreshFlagged()
	p.h.SetStatusMessage("Added “" + word + "” to the dictionary")
	return true
}

func (p *Plugin) removeWord(word string) {
	if !p.checker.RemoveWord(word) {
		return
	}
	store := p.h.Config()
	plugin.Async(p.h, func() (struct{}, error) { return struct{}{}, store.RemoveDictionaryWord(word) }, func(_ struct{}, err error) {
		if err != nil {
			p.h.Toast(plugin.ToastError, "Could not save the dictionary: "+err.Error())
		}
	})
	p.invalidateAll()
	p.h.SetStatusMessage("Removed “" + word + "” from the dictionary")
}

func (p *Plugin) ignoreOnce(d plugin.Document, m misspelling) {
	if !p.stillThere(d, m) {
		return
	}
	st := p.state(d)
	if !st.ignores(m.line, m.Misspelling) {
		st.ignored = append(st.ignored, ignoredOnce{line: m.line, start: m.Start, word: m.Word, text: d.Buffer().Line(m.line)})
	}
	p.checkLine(d, st, m.line)
	p.revision++
	p.h.SetStatusMessage("Ignoring this “" + m.Word + "”")
}

func (p *Plugin) ignoreAll(word string) {
	p.checker.Ignore(word)
	p.refreshFlagged()
	p.h.SetStatusMessage("Ignoring “" + word + "” until you quit")
}

func (p *Plugin) manageDictionary() {
	words := p.checker.Words()
	items := make([]plugin.PickItem, len(words))
	for i, w := range words {
		items[i] = plugin.PickItem{Label: w, Hint: "Enter removes", Data: w}
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Manage Dictionary", Placeholder: "Pick a word to remove it from your dictionary", Items: items,
		EmptyText: "No words — add them from a misspelling's quick-fix menu",
		OnAccept: func(item plugin.PickItem) {
			p.removeWord(item.Data.(string))
			if len(p.checker.Words()) > 0 {
				p.manageDictionary()
			}
		},
	})
}

func (p *Plugin) occurrences(d plugin.Document, word string) []buffer.Edit {
	st := p.state(d)
	var edits []buffer.Edit
	for line := range st.entries {
		for _, m := range p.ensureChecked(d, st, line) {
			if m.Word == word {
				edits = append(edits, buffer.Edit{Range: misspelling{line: line, Misspelling: m}.textRange()})
			}
		}
	}
	return edits
}

func (p *Plugin) replaceAll(d plugin.Document, word, with string) int {
	edits := p.occurrences(d, word)
	for i := range edits {
		edits[i].Text = with
	}
	if len(edits) == 0 {
		return 0
	}
	p.typing.active = false
	if err := d.Apply(edits); err != nil {
		p.report(err)
		return 0
	}
	return len(edits)
}
