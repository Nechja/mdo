package daily

import (
	"cmp"
	"path"
	"slices"
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type personTask struct {
	person string
	file   string
	line   int
	text   string
}

func (p *Plugin) tasksByPerson() {
	var found []personTask
	for _, file := range p.h.Files() {
		if !strings.EqualFold(path.Ext(file), ".md") {
			continue
		}
		c, err := p.read(file)
		if err != nil {
			continue
		}
		for _, t := range c.tasks {
			text := strings.TrimSpace(c.lines[t.line][min(len(c.lines[t.line]), t.col+3):])
			for _, person := range mentions(text) {
				found = append(found, personTask{person: person, file: file, line: t.line, text: text})
			}
		}
	}
	if len(found) == 0 {
		p.h.SetStatusMessage("No open tasks mention anyone; write [[Name]] or @Name in a task")
		return
	}
	names := map[string]string{}
	for _, f := range found {
		if _, ok := names[strings.ToLower(f.person)]; !ok {
			names[strings.ToLower(f.person)] = f.person
		}
	}
	slices.SortStableFunc(found, func(a, b personTask) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.person), strings.ToLower(b.person)), strings.Compare(a.file, b.file), a.line-b.line)
	})
	items := make([]plugin.PickItem, len(found))
	for i, f := range found {
		person := names[strings.ToLower(f.person)]
		items[i] = plugin.PickItem{Label: f.text, Hint: p.h.RelPath(f.file), Section: person, FilterText: person + " " + f.text, Data: f}
	}
	p.h.Pick(plugin.PickOptions{
		Title:       "Open Tasks by Person",
		Placeholder: "Type a name",
		Items:       items,
		OnAccept: func(item plugin.PickItem) {
			f := item.Data.(personTask)
			d, err := p.h.OpenDocument(f.file)
			if err != nil {
				p.fail("Could not open "+p.h.RelPath(f.file), err)
				return
			}
			p.h.RevealPosition(d, buffer.Pos{Line: f.line, Col: len(d.Buffer().Line(f.line))})
		},
	})
}

func mentions(text string) []string {
	var out []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name != "" && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, name) }) {
			out = append(out, name)
		}
	}
	for rest := text; ; {
		start := strings.Index(rest, "[[")
		if start < 0 {
			break
		}
		end := strings.Index(rest[start:], "]]")
		if end < 0 {
			break
		}
		target, _, _ := strings.Cut(rest[start+2:start+end], "|")
		target, _, _ = strings.Cut(target, "#")
		add(path.Base(target))
		rest = rest[start+end+2:]
	}
	for i, r := range text {
		if r != '@' || i > 0 && !unicode.IsSpace(rune(text[i-1])) && !strings.ContainsRune("([", rune(text[i-1])) {
			continue
		}
		end := strings.IndexFunc(text[i+1:], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' })
		if end < 0 {
			end = len(text) - i - 1
		}
		if end > 0 && unicode.IsLetter([]rune(text[i+1:])[0]) {
			add(text[i+1 : i+1+end])
		}
	}
	return out
}
