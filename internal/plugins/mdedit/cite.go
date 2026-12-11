package mdedit

import (
	"cmp"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/doclang"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/refnote"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	insertCitationCommand = "mdedit.insert-citation"
	newReferencesCommand  = "mdedit.new-references"
	maxReferencesNote     = 1 << 20
)

var (
	referenceItem = regexp.MustCompile(`^ {0,3}(?:[-*+]|\d{1,9}[.)])\s+(.*\S)`)
	referenceYear = regexp.MustCompile(`\b(1[5-9]\d\d|20\d\d)\b`)
)

type reference struct {
	text string
	note string
}

func (p *Plugin) registerCitations() {
	p.h.AddCommand(plugin.Command{
		ID: newReferencesCommand, Title: "New References Note", Category: "File",
		Keywords: []string{"bibliography", "sources", "citations", "literatur", "literaturverzeichnis", "quellen", "bibliografía", "références"},
		Run:      p.newReferencesNote,
	})
}

func referenceTitle(line string) (int, bool) {
	level := markdown.LineHeadingLevel(line)
	return level, level > 0 && refnote.IsTitle(line)
}

func referenceEntries(lines []string, whole bool) []string {
	var out []string
	inside, level := whole, 0
	blocks := markdown.Blocks(lines)
	for i, line := range lines {
		switch blocks[i].Block {
		case markdown.BlockFence, markdown.BlockCode, markdown.BlockFrontMatter:
			continue
		}
		if heading := markdown.LineHeadingLevel(line); heading > 0 {
			if l, ok := referenceTitle(line); ok {
				inside, level = true, l
			} else if !whole && inside && heading <= level {
				inside = false
			}
			continue
		}
		if m := referenceItem.FindStringSubmatch(line); inside && m != nil {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	return out
}

func collectReferences(src ports.FS, files []string, open map[string]string) []reference {
	var out []reference
	seen := map[string]bool{}
	for _, file := range files {
		if !vault.IsNote(file) {
			continue
		}
		text, ok := open[file]
		if !ok {
			if info, err := src.Stat(file); err != nil || info.Size() > maxReferencesNote {
				continue
			}
			data, err := src.ReadFile(file)
			if err != nil {
				continue
			}
			text = string(data)
		}
		lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
		whole := refnote.IsNote(file, lines)
		if !whole && !strings.Contains(text, "#") {
			continue
		}
		for _, entry := range referenceEntries(lines, whole) {
			if !seen[entry] {
				seen[entry] = true
				out = append(out, reference{text: entry, note: file})
			}
		}
	}
	return out
}

func (p *Plugin) pickCitation(d plugin.Document) {
	open := map[string]string{}
	for _, doc := range p.h.Documents() {
		if doc.Path() != "" {
			open[doc.Path()] = strings.Join(snapshotLines(doc.Buffer()), "\n")
		}
	}
	picker := p.h.Pick(plugin.PickOptions{
		Title: "Insert Citation", Placeholder: "Search the references in this folder",
		EmptyText: "No references yet · a References note or a ## References list holds them",
		Actions: []plugin.PickAction{
			{Label: "New References Note", Detail: "starts " + p.referencesNoteName() + " with one entry to fill in", Icon: icons.File, HasIcon: true, Run: p.newReferencesNote},
			{Label: "Plain Footnote Instead", Detail: "a numbered note to type yourself", Icon: icons.Info, HasIcon: true, Run: func() { p.insertFootnote(d) }},
		},
		OnAccept: func(item plugin.PickItem) { p.cite(d, item.Data.(reference).text) },
	})
	picker.SetBusy(true)
	src, files := p.h.FS(), p.h.Files()
	plugin.Async(p.h, func() ([]reference, error) { return collectReferences(src, files, open), nil }, func(found []reference, _ error) {
		items := make([]plugin.PickItem, len(found))
		for i, r := range found {
			items[i] = plugin.PickItem{Label: r.text, Detail: p.h.RelPath(r.note), Icon: icons.Text, HasIcon: true, Data: r}
		}
		picker.SetBusy(false)
		picker.SetItems(items)
	})
}

func snapshotLines(b *buffer.Buffer) []string {
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func citeKey(entry string) string {
	var word strings.Builder
	for _, r := range entry {
		if unicode.IsLetter(r) {
			word.WriteRune(unicode.ToLower(r))
		} else if word.Len() > 0 {
			break
		}
	}
	key := word.String() + referenceYear.FindString(entry)
	if key == "" {
		return "ref"
	}
	return key
}

func definitionOf(b *buffer.Buffer, label string) (string, bool) {
	prefix := "[^" + label + "]:"
	for i := 0; i < b.LineCount(); i++ {
		if rest, ok := strings.CutPrefix(b.Line(i), prefix); ok {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}

func (p *Plugin) cite(d plugin.Document, entry string) {
	b := d.Buffer()
	key := citeKey(entry)
	label, defined := key, false
	for n := 2; ; n++ {
		text, ok := definitionOf(b, label)
		if !ok || text == entry {
			defined = ok
			break
		}
		label = key + "-" + strconv.Itoa(n)
	}
	mark := "[^" + label + "]"
	at := b.Selection().Range().End
	after := caret(buffer.Pos{Line: at.Line, Col: at.Col + len(mark)})
	if defined {
		p.apply(d, []buffer.Edit{{Range: buffer.Range{Start: at, End: at}, Text: mark}}, after)
	} else {
		dr := newDraft(b)
		appendNote(dr, at, label, entry)
		p.commit(d, dr, after)
	}
	p.h.SetStatusMessage("Cited " + label + " · exports list it in the numbered notes")
}

func (p *Plugin) referencesLanguage() string {
	document := ""
	if d := p.h.ActiveDocument(); d != nil {
		document = doclang.OfText(strings.Join(snapshotLines(d.Buffer()), "\n"))
	}
	folder, _ := p.h.OptionsOf("export").Value("language")
	text, _ := folder.(string)
	return doclang.Base(doclang.Resolve(document, text, p.h.Getenv))
}

func (p *Plugin) referencesNoteName() string {
	if existing := p.existingReferencesNote(); existing != "" {
		return path.Base(filepath.ToSlash(existing))
	}
	name, _ := refnote.Starter(p.referencesLanguage())
	return name + ".md"
}

func (p *Plugin) existingReferencesNote() string {
	var found []string
	for _, file := range p.h.Files() {
		if vault.IsNote(file) && refnote.IsNoteName(file) {
			found = append(found, file)
		}
	}
	slices.SortFunc(found, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(a, "/"), strings.Count(b, "/")), strings.Compare(a, b))
	})
	if len(found) == 0 {
		return ""
	}
	if !filepath.IsAbs(found[0]) {
		return filepath.Join(p.h.VaultRoot(), found[0])
	}
	return found[0]
}

func (p *Plugin) newReferencesNote() {
	root := p.h.VaultRoot()
	if root == "" {
		p.h.Toast(plugin.ToastWarn, "Open a notes folder first")
		return
	}
	if existing := p.existingReferencesNote(); existing != "" {
		_, err := p.h.OpenDocument(existing)
		p.report("New References Note", err)
		return
	}
	name, starter := refnote.Starter(p.referencesLanguage())
	target := filepath.Join(root, name+".md")
	if p.h.VaultFiles().Exists(target) {
		_, err := p.h.OpenDocument(target)
		p.report("New References Note", err)
		return
	}
	d := p.h.NewDocument(starter)
	if err := p.h.SaveDocumentAs(d, target); err != nil {
		p.report("New References Note", err)
		return
	}
	entry := d.Buffer().Line(2)
	p.h.RevealRange(d, buffer.Range{Start: buffer.Pos{Line: 2, Col: len("- ")}, End: buffer.Pos{Line: 2, Col: len(entry)}})
	p.h.FocusEditor()
	p.h.SetStatusMessage("One entry per line; Insert Citation… picks from them")
}
