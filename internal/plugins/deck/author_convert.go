package deck

import (
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/doclang"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

const cmdFromDocument = ID + ".new-presentation-from-document"

func fenceMarker(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

func withoutFrontMatter(lines []string) []string {
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return lines
	}
	for i := 1; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); t == "---" || t == "..." {
			return lines[i+1:]
		}
	}
	return lines
}

func trimBlankEnd(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func slidesFromNote(lines []string, name string) (string, int) {
	lines = withoutFrontMatter(lines)
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	var out []string
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "# ") {
		out = append(out, "# "+name, "")
	}
	slides := 1
	fenced := false
	for i, line := range lines {
		if fenceMarker(line) {
			fenced = !fenced
		}
		switch {
		case fenced:
		case dashes(line) && (i == 0 || strings.TrimSpace(lines[i-1]) == ""):
			continue
		case strings.HasPrefix(line, "## ") && len(trimBlankEnd(out)) > 0:
			out = append(trimBlankEnd(out), "", "---", "")
			slides++
		}
		if said, ok := sayLine(line); ok && !fenced {
			line = "<!-- notes: " + said + " -->"
		}
		out = append(out, line)
	}
	return strings.Join(trimBlankEnd(out), "\n") + "\n", slides
}

func sayLine(line string) (string, bool) {
	said, ok := slide.SpokenLine(line)
	return strings.ReplaceAll(said, "-->", "->"), ok
}

func (p *Plugin) newFromDocument(d plugin.Document) {
	p.withDecks(d, func(found deckScan) {
		if len(found.decks) == 0 {
			p.promptNewFromDocument(d, found)
			return
		}
		initial := p.slidesFileFor(d, found)
		p.h.Pick(plugin.PickOptions{
			Title: "New Presentation from " + d.Name(), Placeholder: "Start a new deck, or add the slides to one you have",
			Items: []plugin.PickItem{
				{Label: "New Presentation…", Detail: initial, Icon: icons.Deck, HasIcon: true, Data: false},
				{Label: "Add to Existing Deck…", Detail: plural(len(found.decks), "deck") + " in this folder", Icon: icons.Deck, HasIcon: true, Data: true},
			},
			OnAccept: func(item plugin.PickItem) {
				if item.Data.(bool) {
					p.pickDeckFor(d, found)
					return
				}
				p.promptNewFromDocument(d, found)
			},
		})
	})
}

func (p *Plugin) withDecks(d plugin.Document, then func(deckScan)) {
	src, root, files, skip := p.h.FS(), p.h.VaultRoot(), p.h.Files(), d.Path()
	plugin.Async(p.h, func() (deckScan, error) { return scanDecks(src, root, files, skip), nil }, func(found deckScan, _ error) { then(found) })
}

func (p *Plugin) pickDeckFor(d plugin.Document, found deckScan) {
	items := make([]plugin.PickItem, len(found.decks))
	for i, file := range found.decks {
		items[i] = plugin.PickItem{Label: strings.TrimSuffix(path.Base(file), path.Ext(file)), Detail: p.h.RelPath(file), Icon: icons.Deck, HasIcon: true, Data: file}
	}
	lines := snapshot(d.Buffer())
	p.h.Pick(plugin.PickOptions{
		Title: "Add " + d.Name() + " to a Deck", Placeholder: "The slides go after the deck's last slide",
		Items:    items,
		OnAccept: func(item plugin.PickItem) { p.appendSlides(d, lines, item.Data.(string)) },
	})
}

func (p *Plugin) appendSlides(from plugin.Document, lines []string, target string) {
	deck, err := p.h.OpenDocument(target)
	if err != nil {
		p.report("Add to Existing Deck", err)
		return
	}
	stem := strings.TrimSuffix(from.Name(), path.Ext(from.Name()))
	content, count := slidesFromNote(lines, stem)
	if rest, ok := strings.CutPrefix(content, "# "); ok {
		content = "## " + rest
	}
	b := deck.Buffer()
	last := b.LineCount() - 1
	end := buffer.Pos{Line: last, Col: len(b.Line(last))}
	lead := "\n\n---\n\n"
	if strings.TrimSpace(b.Line(last)) == "" {
		lead = "\n---\n\n"
	}
	if err := deck.Apply([]buffer.Edit{{Range: buffer.Range{Start: end, End: end}, Text: lead + strings.TrimRight(content, "\n") + "\n"}}); err != nil {
		p.report("Add to Existing Deck", err)
		return
	}
	p.decks[deck.ID()] = true
	if err := p.h.SaveDocument(deck); err != nil {
		p.report("Add to Existing Deck", err)
		return
	}
	first := buffer.Pos{Line: min(last+len(strings.Split(lead, "\n"))-1, b.LineCount()-1)}
	b.MoveTo(first, false)
	p.h.RevealPosition(deck, first)
	p.h.FocusEditor()
	p.h.Toast(plugin.ToastSuccess, "Added "+plural(count, "slide")+" from "+from.Name()+" to "+deck.Name()+" · F5 presents")
}

func (p *Plugin) promptNewFromDocument(d plugin.Document, found deckScan) {
	stem := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
	initial := p.slidesFileFor(d, found)
	lines := snapshot(d.Buffer())
	p.h.Prompt(plugin.PromptOptions{
		Title: "New Presentation from " + d.Name(), Label: "File name for the slides; each ## heading starts a slide, Say: or Notes: lines become speaker notes", Initial: initial,
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Type a file name"
			}
			if p.h.VaultFiles().Exists(p.vaultPath(value)) {
				return "That file already exists"
			}
			return ""
		},
		OnAccept: func(value string) {
			content, count := slidesFromNote(lines, stem)
			deck := p.h.NewDocument(content)
			p.decks[deck.ID()] = true
			if err := p.h.SaveDocumentAs(deck, p.vaultPath(value)); err != nil {
				p.report("New Presentation", err)
				return
			}
			p.h.RevealPosition(deck, buffer.Pos{})
			p.h.FocusEditor()
			p.h.Toast(plugin.ToastSuccess, "Made "+plural(count, "slide")+" from "+d.Name()+" · F5 presents")
		},
	})
}

func (p *Plugin) slidesFileFor(d plugin.Document, found deckScan) string {
	stem := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
	lang := doclang.Resolve(doclang.OfText(strings.Join(snapshot(d.Buffer()), "\n")), p.exportLanguage(), p.h.Getenv)
	name := stem + " " + doclang.Pick(slidesWords, lang) + ".md"
	switch {
	case found.folder != "":
		return p.h.RelPath(filepath.Join(found.folder, name))
	case !d.Untitled() && d.Path() != "":
		return p.h.RelPath(filepath.Join(filepath.Dir(d.Path()), name))
	}
	return name
}

func (p *Plugin) exportLanguage() string {
	lang, _ := p.exportOption("language").(string)
	return lang
}

func (p *Plugin) vaultPath(value string) string {
	value = strings.TrimSpace(value)
	if path.Ext(value) == "" {
		value += ".md"
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(p.h.VaultRoot(), value)
	}
	return filepath.Clean(value)
}
