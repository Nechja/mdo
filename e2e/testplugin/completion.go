package testplugin

import (
	"path"
	"sort"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	linkTrigger     = "[["
	headingTrigger  = "[[#"
	mentionTrigger  = "@"
	linkClosing     = "]]"
	mentionLoadTime = 250 * time.Millisecond
)

type mentionState struct {
	people  []string
	loaded  bool
	loading bool
}

func (p *Plugin) registerCompletion() {
	p.h.AddTextInputObserver(p.completeAfterTrigger)
}

func (p *Plugin) completeAfterTrigger(d plugin.Document, text string) {
	b := d.Buffer()
	cur := b.Cursor()
	before := b.Line(cur.Line)[:cur.Col]
	switch {
	case strings.HasSuffix(before, headingTrigger):
		p.completeHeadings(d, cur)
	case strings.HasSuffix(before, linkTrigger):
		p.completeNotes(d, cur)
	case text == mentionTrigger:
		p.completeMentions(d, cur)
	}
}

func rankedItems(query string, labels []string, item func(label string) plugin.CompletionItem) []plugin.CompletionItem {
	var items []plugin.CompletionItem
	for _, r := range fuzzy.Rank(query, labels) {
		it := item(labels[r.Index])
		it.Positions = r.Positions
		items = append(items, it)
	}
	return items
}

func (p *Plugin) noteNames() []string {
	var names []string
	for _, file := range p.h.Files() {
		if path.Ext(file) == ".md" {
			names = append(names, strings.TrimSuffix(path.Base(file), ".md"))
		}
	}
	sort.Strings(names)
	return names
}

func (p *Plugin) completeNotes(d plugin.Document, start buffer.Pos) {
	names := p.noteNames()
	p.h.ShowCompletion(plugin.Completion{
		Doc: d, Start: start,
		Items: func(query string) []plugin.CompletionItem {
			return rankedItems(query, names, func(name string) plugin.CompletionItem {
				return plugin.CompletionItem{Label: name, Detail: "note", Insert: name + linkClosing, Icon: icons.Markdown, HasIcon: true}
			})
		},
		Cancel: func() { p.events.add("link completion cancelled") },
	})
}

func headingTitles(d plugin.Document) []string {
	var titles []string
	b := d.Buffer()
	for i := 0; i < b.LineCount(); i++ {
		if d.Markdown().HeadingLevel(i) > 0 {
			titles = append(titles, strings.TrimSpace(strings.TrimLeft(b.Line(i), "#")))
		}
	}
	return titles
}

func (p *Plugin) completeHeadings(d plugin.Document, start buffer.Pos) {
	titles := headingTitles(d)
	p.h.ShowCompletion(plugin.Completion{
		Doc: d, Start: start,
		Items: func(query string) []plugin.CompletionItem {
			return rankedItems(query, titles, func(title string) plugin.CompletionItem {
				return plugin.CompletionItem{Label: title, Detail: "heading", Insert: title + linkClosing}
			})
		},
	})
}

func (p *Plugin) completeMentions(d plugin.Document, start buffer.Pos) {
	p.h.ShowCompletion(plugin.Completion{
		Doc: d, Start: start,
		Items:  p.mentionItems,
		Accept: func(item plugin.CompletionItem, query string) { p.acceptMention(d, start, item, query) },
	})
	p.loadPeople()
}

func (p *Plugin) mentionItems(query string) []plugin.CompletionItem {
	if !p.mentions.loaded {
		return []plugin.CompletionItem{{Label: "Loading people…"}}
	}
	return rankedItems(query, p.mentions.people, func(name string) plugin.CompletionItem {
		return plugin.CompletionItem{Label: name, Detail: "person", Data: name}
	})
}

func (p *Plugin) loadPeople() {
	if p.mentions.loaded || p.mentions.loading {
		return
	}
	p.mentions.loading = true
	plugin.Async(p.h, func() ([]string, error) {
		time.Sleep(mentionLoadTime)
		return []string{"ada", "alan", "grace"}, nil
	}, func(people []string, _ error) {
		p.mentions = mentionState{people: people, loaded: true}
		p.h.RefreshCompletion()
	})
}

func (p *Plugin) acceptMention(d plugin.Document, start buffer.Pos, item plugin.CompletionItem, query string) {
	name, ok := item.Data.(string)
	if !ok {
		return
	}
	end := buffer.Pos{Line: start.Line, Col: start.Col + len(query)}
	inserted := name + " "
	p.report("Mention", d.Apply([]buffer.Edit{{Range: buffer.Range{Start: start, End: end}, Text: inserted}}))
	d.Buffer().MoveTo(buffer.Pos{Line: start.Line, Col: start.Col + len(inserted)}, false)
	p.events.add("mention %s accepted for query %q", name, query)
}
