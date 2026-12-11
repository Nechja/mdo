package mdedit

import (
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	tocOpen  = "<!-- toc -->"
	tocClose = "<!-- /toc -->"
)

func (p *Plugin) registerInsertCommands() {
	p.command("mdedit.insert-table", "Insert Table…", "Insert", p.promptTable)
	p.command("mdedit.insert-link", "Insert Link…", "Insert", p.promptLink)
	p.command("mdedit.insert-image", "Insert Image…", "Insert", p.promptImage)
	p.command("edit.insert-code-block", "Insert Code Block…", "Insert", p.pickCodeLanguage)
	p.command("mdedit.insert-callout", "Insert Callout…", "Insert", p.pickCallout)
	p.command("mdedit.insert-footnote", "Insert Footnote", "Insert", p.insertFootnote)
	p.command(insertCitationCommand, "Insert Citation…", "Insert", p.pickCitation)
	p.command("mdedit.insert-equation", "Insert Equation", "Insert", p.insertEquation)
	p.command("mdedit.insert-toc", "Insert Table of Contents", "Insert", p.insertTOC)
	p.commandWhen("mdedit.update-toc", "Update Table of Contents", "Insert", hasTOC, p.updateTOC)
	p.command("mdedit.insert-front-matter", "Insert Note Details (Title, Date, Tags)", "Insert", p.insertFrontMatter)
}

func (p *Plugin) promptTable(d plugin.Document) {
	p.h.Prompt(plugin.PromptOptions{
		Title: "Insert Table", Label: "Columns × rows, for example 3x2, plus a header row on top", Initial: "3x2",
		Validate: func(value string) string {
			if _, _, ok := parseTableSize(value); !ok {
				return "Enter columns x rows, such as 3x2 (up to 26 x 200)"
			}
			return ""
		},
		OnAccept: func(value string) {
			columns, rows, _ := parseTableSize(value)
			lines := tableSkeleton(columns, rows)
			at := p.insertBlock(d, lines, func(at int) buffer.Selection {
				return buffer.Selection{Anchor: buffer.Pos{Line: at, Col: 2}, Head: buffer.Pos{Line: at, Col: 2 + len("Column 1")}}
			})
			p.openSheetGrid(d, at)
		},
	})
}

const sheetGridView = "mathlines.grid"

func (p *Plugin) openSheetGrid(d plugin.Document, line int) {
	for _, view := range p.h.Views() {
		if view.ID == sheetGridView && (view.Available == nil || view.Available(d, line)) {
			if err := p.h.OpenView(d, sheetGridView, line); err != nil {
				p.h.Logf("insert table: %v", err)
			}
			return
		}
	}
}

func (p *Plugin) promptLink(d plugin.Document) {
	b := d.Buffer()
	r := trimmedSelection(b).Range()
	if r.Start.Line != r.End.Line {
		p.h.Toast(plugin.ToastWarn, "A link cannot span several lines")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Insert Link", Label: "URL or path the link points to", Initial: p.clipboardURL(), Placeholder: "https://",
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Enter where the link should go"
			}
			return ""
		},
		OnAccept: func(value string) {
			p.makeLink(d, r, linkTarget(value))
			p.startFillIn(d, r.Start.Line)
		},
	})
}

func linkTarget(value string) string {
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, " ()") && !strings.HasPrefix(value, "<") {
		return "<" + value + ">"
	}
	return value
}

var imageExtensions = []string{".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".bmp", ".avif"}

func isImage(file string) bool {
	ext := strings.ToLower(path.Ext(file))
	for _, known := range imageExtensions {
		if ext == known {
			return true
		}
	}
	return false
}

func (p *Plugin) imageCandidates(value string) []string {
	var out []string
	needle := strings.ToLower(value)
	for _, file := range p.h.Files() {
		rel := p.h.RelPath(file)
		if isImage(rel) && strings.Contains(strings.ToLower(rel), needle) {
			out = append(out, rel)
		}
	}
	return out
}

func (p *Plugin) promptImage(d plugin.Document) {
	b := d.Buffer()
	r := trimmedSelection(b).Range()
	if r.Start.Line != r.End.Line {
		p.h.Toast(plugin.ToastWarn, "An image cannot span several lines")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Insert Image", Label: "Image path or URL (Tab completes pictures in this folder)", Initial: p.clipboardURL(), Placeholder: "assets/picture.png",
		Complete: p.imageCandidates,
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Enter the image path or URL"
			}
			return p.missingPictureProblem(d, value)
		},
		OnAccept: func(value string) {
			if !p.pictureExists(d, value) {
				p.h.Toast(plugin.ToastWarn, "No picture at "+strings.TrimSpace(value)+" yet · the image shows once the file is there")
			}
			alt := b.TextRange(r)
			if alt == "" {
				alt = strings.TrimSuffix(path.Base(strings.TrimSpace(value)), path.Ext(value))
			}
			image := "![" + alt + "](" + linkTarget(value) + ")"
			start := buffer.Pos{Line: r.Start.Line, Col: r.Start.Col + 2}
			if p.apply(d, []buffer.Edit{{Range: r, Text: image}}, buffer.Selection{
				Anchor: start, Head: buffer.Pos{Line: start.Line, Col: start.Col + len(alt)},
			}) {
				p.startFillIn(d, start.Line)
			}
		},
	})
}

func webAddress(value string) bool {
	return strings.Contains(value, "://") || strings.HasPrefix(strings.ToLower(value), "data:")
}

func (p *Plugin) pictureExists(d plugin.Document, value string) bool {
	value = strings.TrimSpace(value)
	if webAddress(value) {
		return true
	}
	root := p.h.VaultRoot()
	dir := root
	if !d.Untitled() && d.Path() != "" {
		dir = filepath.Dir(d.Path())
	}
	for _, candidate := range mdlink.PictureCandidates(dir, root, filepath.FromSlash(value), false) {
		if info, err := p.h.FS().Stat(candidate); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func (p *Plugin) missingPictureProblem(d plugin.Document, value string) string {
	value = strings.TrimSpace(value)
	if isImage(value) || p.pictureExists(d, value) {
		return ""
	}
	for _, file := range p.h.Files() {
		if name := path.Base(filepath.ToSlash(file)); strings.EqualFold(strings.TrimSuffix(name, path.Ext(name)), value) && strings.EqualFold(path.Ext(name), ".md") {
			return value + " is a note · Insert Image from File… makes it a PNG"
		}
	}
	return "No picture called " + value + " here · Tab lists the pictures"
}

var codeLanguages = []string{
	"bash", "c", "cpp", "css", "diff", "go", "html", "java", "javascript", "json", "lua", "markdown",
	"python", "ruby", "rust", "sql", "toml", "typescript", "xml", "yaml",
}

const plainCode = "Plain text"

func languageItems(query string) []plugin.PickItem {
	items := []plugin.PickItem{{Label: plainCode, Detail: "no language", Icon: icons.Code, HasIcon: true, Data: ""}}
	custom := strings.TrimSpace(query)
	known := false
	for _, language := range codeLanguages {
		items = append(items, plugin.PickItem{Label: language, Icon: icons.Code, HasIcon: true, Data: language})
		known = known || strings.HasPrefix(language, strings.ToLower(custom))
	}
	if custom != "" && !known && !strings.ContainsAny(custom, " `") {
		items = append(items, plugin.PickItem{Label: custom, Detail: "use this language", Icon: icons.Code, HasIcon: true, Data: custom})
	}
	return items
}

func (p *Plugin) pickCodeLanguage(d plugin.Document) {
	p.h.Pick(plugin.PickOptions{
		Title: "Insert Code Block", Placeholder: "Language (type any name)", Items: languageItems(""),
		OnQuery: func(query string, picker plugin.Picker) { picker.SetItems(languageItems(query)) },
		OnAccept: func(item plugin.PickItem) {
			first, last := selectedLines(d.Buffer())
			p.fenceLines(d, first, last, item.Data.(string))
		},
	})
}

var calloutTypes = []struct{ name, detail string }{
	{"note", "general remark"},
	{"tip", "helpful advice"},
	{"info", "background information"},
	{"important", "must not be missed"},
	{"warning", "needs care"},
	{"caution", "risk of harm"},
	{"success", "it worked"},
	{"question", "open point"},
	{"example", "illustration"},
	{"quote", "citation"},
	{"bug", "known defect"},
	{"todo", "still to do"},
}

func (p *Plugin) pickCallout(d plugin.Document) {
	items := make([]plugin.PickItem, len(calloutTypes))
	for i, c := range calloutTypes {
		items[i] = plugin.PickItem{Label: c.name, Detail: c.detail, Icon: icons.Info, HasIcon: true, Data: c.name}
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Insert Callout", Placeholder: "Callout type", Items: items,
		OnAccept: func(item plugin.PickItem) { p.insertCallout(d, item.Data.(string)) },
	})
}

func (p *Plugin) insertCallout(d plugin.Document, kind string) {
	b := d.Buffer()
	head := "> [!" + kind + "] "
	title := strings.ToUpper(kind[:1]) + kind[1:]
	if b.HasSelection() || strings.TrimSpace(b.Line(b.Cursor().Line)) != "" {
		first, last := selectedLines(b)
		dr := newDraft(b)
		for i := first; i <= last; i++ {
			quoted := "> " + dr.Line(i)
			dr.set(i, strings.TrimRight(quoted, " "))
		}
		dr.insert(first, head+title)
		p.commit(d, dr, buffer.Selection{
			Anchor: buffer.Pos{Line: first, Col: len(head)}, Head: buffer.Pos{Line: first, Col: len(head) + len(title)},
		})
		return
	}
	p.insertBlock(d, []string{head + title, "> "}, func(at int) buffer.Selection {
		return caret(buffer.Pos{Line: at + 1, Col: 2})
	})
}

var footnoteMark = regexp.MustCompile(`\[\^(\d+)\]`)

func nextFootnote(src markdown.Source) int {
	highest := 0
	for i := 0; i < src.Len(); i++ {
		line := src.Line(i)
		if !strings.Contains(line, "[^") {
			continue
		}
		for _, m := range footnoteMark.FindAllStringSubmatch(line, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n > highest {
				highest = n
			}
		}
	}
	return highest + 1
}

var footnoteDefinition = regexp.MustCompile(`^\[\^[^\]]+\]:`)

func appendFootnote(dr *draft, at buffer.Pos, number int) buffer.Pos {
	return appendNote(dr, at, strconv.Itoa(number), "")
}

func appendNote(dr *draft, at buffer.Pos, label, text string) buffer.Pos {
	mark := "[^" + label + "]"
	line := dr.Line(at.Line)
	dr.set(at.Line, line[:at.Col]+mark+line[at.Col:])
	last := dr.Len() - 1
	for last > at.Line && strings.TrimSpace(dr.Line(last)) == "" {
		last--
	}
	if last < dr.Len()-1 {
		dr.remove(last+1, dr.Len()-1)
	}
	definition := mark + ": " + text
	block := []string{"", definition}
	if footnoteDefinition.MatchString(dr.Line(last)) {
		block = block[1:]
	}
	dr.insert(last+1, block...)
	return buffer.Pos{Line: last + len(block), Col: len(definition)}
}

var commandKeywords = map[string][]string{
	"mdedit.insert-citation":       {"cite", "citation", "reference", "references", "bibliography", "source"},
	"mdedit.insert-equation":       {"equation", "math", "formula", "latex"},
	"mdedit.insert-front-matter":   {"front matter", "properties", "metadata", "yaml"},
	"mdedit.toggle-task":           {"todo", "checkbox", "done"},
	"mdedit.task-list":             {"checklist"},
	"mdedit.table-row-below":       {"new row", "add row", "append row"},
	"mdedit.table-row-above":       {"add row"},
	"mdedit.table-column-right":    {"add column", "new column"},
	"mdedit.table-column-left":     {"add column"},
	"mdedit.table-sort-ascending":  {"prioritise", "prioritize", "rank", "order"},
	"mdedit.table-sort-descending": {"prioritise", "prioritize", "rank", "order"},
	"mdedit.insert-toc":            {"toc", "contents"},
}

func (p *Plugin) insertEquation(d plugin.Document) {
	b := d.Buffer()
	r := trimmedSelection(b).Range()
	if !r.Empty() && r.Start.Line == r.End.Line {
		math := "$" + b.TextRange(r) + "$"
		p.apply(d, []buffer.Edit{{Range: r, Text: math}}, caret(buffer.Pos{Line: r.Start.Line, Col: r.Start.Col + len(math)}))
		return
	}
	p.insertBlock(d, []string{"$$", "", "$$"}, func(at int) buffer.Selection { return caret(buffer.Pos{Line: at + 1}) })
}

func (p *Plugin) insertFootnote(d plugin.Document) {
	b := d.Buffer()
	number := nextFootnote(bufferLines{b})
	dr := newDraft(b)
	target := appendFootnote(dr, b.Selection().Range().End, number)
	if p.commit(d, dr, caret(target)) {
		p.h.SetStatusMessage("Footnote " + strconv.Itoa(number) + " added: type the note")
	}
}

type tocHeading struct {
	level int
	title string
}

func slugify(title string) string {
	var sb strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			sb.WriteRune(r)
		case r == ' ':
			sb.WriteByte('-')
		}
	}
	return sb.String()
}

func tocLines(headings []tocHeading) []string {
	if len(headings) == 0 {
		return nil
	}
	seen := map[string]int{}
	lines := make([]string, 0, len(headings))
	var open []int
	for _, h := range headings {
		for len(open) > 0 && open[len(open)-1] >= h.level {
			open = open[:len(open)-1]
		}
		slug := slugify(h.title)
		anchor := slug
		if n := seen[slug]; n > 0 {
			anchor = slug + "-" + strconv.Itoa(n)
		}
		seen[slug]++
		lines = append(lines, strings.Repeat("  ", len(open))+"- ["+escapeLinkText(h.title)+"](#"+anchor+")")
		open = append(open, h.level)
	}
	return lines
}

func escapeLinkText(title string) string {
	return strings.NewReplacer("[", `\[`, "]", `\]`).Replace(title)
}

func tocBlock(d plugin.Document) (first, last int, ok bool) {
	b := d.Buffer()
	first = -1
	for i := 0; i < b.LineCount(); i++ {
		switch strings.TrimSpace(b.Line(i)) {
		case tocOpen:
			if first < 0 && d.Markdown().Info(i).Block != markdown.BlockCode {
				first = i
			}
		case tocClose:
			if first >= 0 {
				return first, i, true
			}
		}
	}
	return 0, 0, false
}

func hasTOC(d plugin.Document) bool {
	_, _, ok := tocBlock(d)
	return ok
}

func documentHeadings(d plugin.Document, skipFirst, skipLast int) []tocHeading {
	b := d.Buffer()
	md := d.Markdown()
	var out []tocHeading
	for i := 0; i < b.LineCount(); i++ {
		if i >= skipFirst && i <= skipLast {
			continue
		}
		if level := md.HeadingLevel(i); level > 0 {
			title := strings.TrimSpace(markdown.PlainText(b.Line(i), md.Line(i)))
			if title != "" {
				out = append(out, tocHeading{level: level, title: title})
			}
		}
	}
	return out
}

func (p *Plugin) insertTOC(d plugin.Document) {
	if first, last, ok := tocBlock(d); ok {
		p.replaceTOC(d, first, last)
		p.h.SetStatusMessage("Table of contents updated")
		return
	}
	entries := tocLines(documentHeadings(d, -1, -1))
	if len(entries) == 0 {
		p.h.Toast(plugin.ToastWarn, "This document has no headings to list")
		return
	}
	block := append(append([]string{tocOpen}, entries...), tocClose)
	p.insertBlock(d, block, func(at int) buffer.Selection { return caret(buffer.Pos{Line: at + 1, Col: len(block[1])}) })
}

func (p *Plugin) updateTOC(d plugin.Document) {
	first, last, ok := tocBlock(d)
	if !ok {
		p.h.Toast(plugin.ToastWarn, "There is no table of contents to update")
		return
	}
	p.replaceTOC(d, first, last)
	p.h.SetStatusMessage("Table of contents updated")
}

func (p *Plugin) replaceTOC(d plugin.Document, first, last int) {
	b := d.Buffer()
	block := append(append([]string{tocOpen}, tocLines(documentHeadings(d, first, last))...), tocClose)
	dr := newDraft(b)
	dr.replace(markdown.Edit{First: first, Last: last, Lines: block})
	sel := b.Selection()
	shift := len(block) - (last - first + 1)
	move := func(pos buffer.Pos) buffer.Pos {
		switch {
		case pos.Line > last:
			pos.Line += shift
		case pos.Line >= first:
			pos = buffer.Pos{Line: first}
		}
		return pos
	}
	p.commit(d, dr, buffer.Selection{Anchor: move(sel.Anchor), Head: move(sel.Head)})
}

func (p *Plugin) insertFrontMatter(d plugin.Document) {
	b := d.Buffer()
	if d.Markdown().Info(0).Block == markdown.BlockFrontMatter {
		p.h.RevealPosition(d, buffer.Pos{Line: min(1, b.LineCount()-1)})
		p.h.Toast(plugin.ToastInfo, "This note already has its details at the top")
		return
	}
	title := strings.TrimSuffix(d.Name(), path.Ext(d.Name()))
	block := []string{"---", "title: " + title, "date: " + time.Now().Format("2006-01-02"), "tags: []", "---"}
	dr := newDraft(b)
	if strings.TrimSpace(b.Line(0)) != "" {
		block = append(block, "")
	}
	dr.insert(0, block...)
	p.commit(d, dr, buffer.Selection{
		Anchor: buffer.Pos{Line: 1, Col: len("title: ")}, Head: buffer.Pos{Line: 1, Col: len(block[1])},
	})
}
