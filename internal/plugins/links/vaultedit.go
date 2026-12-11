package links

import (
	"bytes"
	"slices"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

type lineRewrite func(line string) (string, int)

type rewriteReport struct {
	replaced int
	notes    int
	unsaved  int
	failed   []string
	unkept   []string
	notSaved []string
	undo     []rewritten
}

type rewritten struct {
	file          string
	doc           plugin.Document
	before, after []byte
}

func (r rewriteReport) String() string { return r.replacedIn(matches(r.replaced)) }

func (r rewriteReport) replacedIn(what string) string {
	if r.notes == 0 && len(r.failed) == 0 && len(r.unkept) > 0 {
		return strings.Join(r.unkept, ", ") + " not updated: version not saved."
	}
	text := "Replaced " + what + " in " + plural(r.notes, "note")
	if r.unsaved > 0 {
		text += "; " + plural(r.unsaved, "open note") + " changed but not saved yet"
	}
	if len(r.failed) > 0 {
		text += "; could not change " + strings.Join(r.failed, ", ")
	}
	if len(r.unkept) > 0 {
		text += "; " + strings.Join(r.unkept, ", ") + " not updated: version not saved"
	}
	if len(r.notSaved) > 0 {
		text += "; no earlier version saved for " + strings.Join(r.notSaved, ", ")
	}
	return text
}

func (r rewriteReport) level() plugin.ToastLevel {
	if len(r.failed) > 0 || len(r.unkept) > 0 || len(r.notSaved) > 0 {
		return plugin.ToastWarn
	}
	return plugin.ToastSuccess
}

func (p *Plugin) openDocument(file string) plugin.Document {
	for _, d := range p.h.Documents() {
		if d.Path() == file {
			return d
		}
	}
	return nil
}

func rewriteLines(text string, rewrite lineRewrite) (string, int) {
	lines := strings.Split(text, "\n")
	total := 0
	for i, line := range lines {
		body := strings.TrimSuffix(line, "\r")
		changed, n := rewrite(body)
		if n > 0 {
			lines[i] = changed + line[len(body):]
			total += n
		}
	}
	return strings.Join(lines, "\n"), total
}

func (p *Plugin) rewriteDocument(d plugin.Document, rewrite lineRewrite, reason history.Reason) (int, plugin.Kept, error) {
	b := d.Buffer()
	var edits []buffer.Edit
	total := 0
	for i := 0; i < b.LineCount(); i++ {
		line := b.Line(i)
		changed, n := rewrite(line)
		if n == 0 {
			continue
		}
		total += n
		edits = append(edits, buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: i}, End: buffer.Pos{Line: i, Col: len(line)}},
			Text:  changed,
		})
	}
	if len(edits) == 0 {
		return 0, plugin.VersionKept, nil
	}
	kept := plugin.KeepBeforeReplacing(p.h, d, reason)
	if kept == plugin.ReplaceRefused {
		return 0, kept, nil
	}
	return total, kept, d.Apply(edits)
}

func (p *Plugin) rewriteNotes(files []string, rewrite lineRewrite, reason history.Reason, done func(rewriteReport)) {
	var report rewriteReport
	var closed []string
	for _, file := range files {
		d := p.openDocument(file)
		if d == nil {
			closed = append(closed, file)
			continue
		}
		before := d.Buffer().Bytes()
		n, kept, err := p.rewriteDocument(d, rewrite, reason)
		switch {
		case err != nil:
			report.failed = append(report.failed, p.noteTitle(file))
		case kept == plugin.ReplaceRefused:
			report.unkept = append(report.unkept, p.h.RelPath(file))
		case n > 0:
			if kept == plugin.VersionNotKept {
				report.notSaved = append(report.notSaved, p.h.RelPath(file))
			}
			report.replaced += n
			report.notes++
			report.undo = append(report.undo, rewritten{file: file, doc: d, before: before, after: d.Buffer().Bytes()})
		}
	}
	v, fsys, h := p.h.Vault(), p.h.FS(), p.h
	plugin.Async(p.h, func() (rewriteReport, error) {
		var disk rewriteReport
		for _, file := range closed {
			data, err := fsys.ReadFile(file)
			if err != nil {
				disk.failed = append(disk.failed, file)
				continue
			}
			text, n := rewriteLines(string(data), rewrite)
			if n == 0 {
				continue
			}
			if err := h.KeepVersion(file, data, reason); err != nil {
				disk.unkept = append(disk.unkept, file)
				continue
			}
			if err := ports.WriteFileIf(fsys, file, []byte(text), func(now []byte) bool { return bytes.Equal(now, data) }); err != nil {
				disk.failed = append(disk.failed, file)
				continue
			}
			v.Update(file, text)
			disk.replaced += n
			disk.notes++
			disk.undo = append(disk.undo, rewritten{file: file, before: data, after: []byte(text)})
		}
		return disk, nil
	}, func(disk rewriteReport, _ error) {
		report.replaced += disk.replaced
		report.notes += disk.notes
		report.undo = append(report.undo, disk.undo...)
		report.unsaved = p.unsaved(report.undo)
		for _, file := range disk.failed {
			report.failed = append(report.failed, p.h.RelPath(file))
		}
		for _, file := range disk.unkept {
			report.unkept = append(report.unkept, p.h.RelPath(file))
		}
		p.indexChanged()
		done(report)
	})
}

func replaceLiteral(find, with string, wholeWord bool) lineRewrite {
	return func(line string) (string, int) {
		if find == "" || !strings.Contains(line, find) {
			return line, 0
		}
		var out strings.Builder
		count, from := 0, 0
		for {
			i := strings.Index(line[from:], find)
			if i < 0 {
				break
			}
			start, end := from+i, from+i+len(find)
			if wholeWord && !wordBounded(line, start, end) {
				out.WriteString(line[from : start+1])
				from = start + 1
				continue
			}
			out.WriteString(line[from:start])
			out.WriteString(with)
			from = end
			count++
		}
		out.WriteString(line[from:])
		return out.String(), count
	}
}

func wordBounded(line string, start, end int) bool {
	if r, _ := utf8.DecodeLastRuneInString(line[:start]); start > 0 && wordRune(r) {
		return false
	}
	if r, _ := utf8.DecodeRuneInString(line[end:]); end < len(line) && wordRune(r) {
		return false
	}
	return true
}

func countIn(text string, rewrite lineRewrite) int {
	_, n := rewriteLines(text, rewrite)
	return n
}

var vaultSearchAll = vault.SearchOptions{Limit: 1 << 20, MaxHitsPerNote: 1}

func replaceTarget(query string) string {
	var words []string
	for _, word := range strings.Fields(query) {
		if !strings.HasPrefix(word, "tag:") && !strings.HasPrefix(word, "path:") && !strings.HasPrefix(word, "task:") {
			words = append(words, word)
		}
	}
	return strings.Trim(strings.Join(words, " "), "\"")
}

type replacePlan struct {
	files               []string
	whole, anywhere     int
	wholeIn, anywhereIn int
	cased, casedIn      int
}

const replaceInNotesCommand = ID + ".replace-in-notes"

func (p *Plugin) registerVaultReplace() {
	p.h.AddCommand(plugin.Command{
		ID: replaceInNotesCommand, Title: "Replace in All Notes…", Category: "Links",
		Keywords: []string{"replace everywhere", "find and replace", "rename across notes"},
		Run:      p.askVaultReplace,
	})
}

func (p *Plugin) askVaultReplace() {
	initial := ""
	if d := p.h.ActiveDocument(); d != nil {
		if text := d.Buffer().SelectedText(); !strings.Contains(text, "\n") {
			initial = text
		}
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Replace in All Notes", Label: "Find in all notes", Initial: initial,
		OnAccept: func(find string) {
			if find = strings.TrimSpace(find); find != "" {
				p.promptVaultReplace("\"" + find + "\"")
			}
		},
	})
}

func (p *Plugin) promptVaultReplace(query string) {
	find := replaceTarget(query)
	if find == "" {
		p.h.SetStatusMessage("Type the text to replace first")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Replace in All Notes", Label: "Replace “" + find + "” with",
		OnAccept: func(with string) { p.planVaultReplace(query, find, with) },
	})
}

func (p *Plugin) noteText(file string) string {
	if d := p.openDocument(file); d != nil {
		b := d.Buffer()
		lines := make([]string, b.LineCount())
		for i := range lines {
			lines[i] = b.Line(i)
		}
		return strings.Join(lines, "\n")
	}
	text, _ := p.h.Vault().Text(file)
	return text
}

func (p *Plugin) planVaultReplace(query, find, with string) {
	var plan replacePlan
	whole, anywhere, cased := replaceLiteral(find, with, true), replaceLiteral(find, with, false), replaceKeepingCase(find, with, true)
	var files []string
	for _, res := range p.h.Vault().Search(query, vaultSearchAll) {
		files = append(files, res.Path)
	}
	if strings.Trim(query, "\"") == find {
		for _, d := range p.h.Documents() {
			if p.inVault(d.Path()) && !slices.Contains(files, d.Path()) {
				files = append(files, d.Path())
			}
		}
	}
	for _, file := range files {
		text := p.noteText(file)
		n, c := countIn(text, anywhere), countIn(text, cased)
		if n == 0 && c == 0 {
			continue
		}
		plan.files = append(plan.files, file)
		if n > 0 {
			plan.anywhere += n
			plan.anywhereIn++
		}
		if w := countIn(text, whole); w > 0 {
			plan.whole += w
			plan.wholeIn++
		}
		if c > 0 {
			plan.cased += c
			plan.casedIn++
		}
	}
	if len(plan.files) == 0 {
		p.h.Toast(plugin.ToastInfo, "No notes contain “"+find+"”")
		return
	}
	message := "Replace “" + find + "” with “" + with + "” (exact case).\n" +
		"Whole words: " + matches(plan.whole) + " in " + plural(plan.wholeIn, "note") + "\n" +
		"Anywhere, also inside longer words: " + matches(plan.anywhere) + " in " + plural(plan.anywhereIn, "note")
	buttons := []plugin.Button{
		{Label: "Whole Words (" + itoa(plan.whole) + ")", Default: plan.whole > 0 || plan.cased == plan.whole},
		{Label: "Anywhere (" + itoa(plan.anywhere) + ")"},
	}
	if plan.cased > plan.whole {
		message += "\nWhole words in any case, each keeping its case (" + strings.ToUpper(find) + " → " + strings.ToUpper(with) + "): " + matches(plan.cased) + " in " + plural(plan.casedIn, "note")
		buttons = append(buttons, plugin.Button{Label: "Match Case of Each (" + itoa(plan.cased) + ")", Default: plan.whole == 0})
	}
	buttons = append(buttons, plugin.Button{Label: "Cancel"})
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Replace in All Notes", Message: message, Buttons: buttons,
		OnChoice: func(choice int) {
			switch {
			case choice == 0 && plan.whole > 0:
				p.chooseNotes(find, with, plan.files, whole, map[string]bool{}, "")
			case choice == 1 && plan.anywhere > 0:
				p.chooseNotes(find, with, plan.files, anywhere, map[string]bool{}, "")
			case choice == 2 && len(buttons) == 4:
				p.chooseNotes(find, with, plan.files, cased, map[string]bool{}, "")
			case choice == 0:
				p.h.SetStatusMessage("No whole-word matches for “" + find + "”")
			case choice == 1:
				p.h.SetStatusMessage("No matches for “" + find + "” with that exact case")
			}
		},
	})
}

func (p *Plugin) chooseNotes(find, with string, files []string, rewrite lineRewrite, skipped map[string]bool, current string) {
	var chosen []string
	var items []plugin.PickItem
	for _, file := range files {
		hits := countIn(p.noteText(file), rewrite)
		if hits == 0 {
			continue
		}
		mark := "[ ] "
		if !skipped[file] {
			mark = "[x] "
			chosen = append(chosen, file)
		}
		rel := p.h.RelPath(file)
		items = append(items, plugin.PickItem{Label: mark + rel, FilterText: rel, Hint: matches(hits), Current: file == current, Data: file})
	}
	run := plugin.PickItem{Label: "Replace in " + plural(len(chosen), "note"), Detail: "Enter on a note ticks or unticks it", Current: current == "", Data: ""}
	p.h.Pick(plugin.PickOptions{
		Title: "Replace “" + find + "” with “" + with + "” in", Placeholder: "Type to find a note",
		Items: append([]plugin.PickItem{run}, items...),
		OnAccept: func(item plugin.PickItem) {
			file := item.Data.(string)
			if file != "" {
				skipped[file] = !skipped[file]
				p.chooseNotes(find, with, files, rewrite, skipped, file)
				return
			}
			if len(chosen) == 0 {
				p.h.SetStatusMessage("No notes ticked: nothing replaced")
				return
			}
			p.applyVaultReplace(find, with, chosen, rewrite)
		},
	})
}

func (p *Plugin) applyVaultReplace(find, with string, files []string, rewrite lineRewrite) {
	p.rewriteNotes(files, rewrite, history.BeforeReplacing(find, with), func(r rewriteReport) {
		level := r.level()
		if len(r.undo) == 0 {
			p.h.Toast(level, r.String())
			return
		}
		label := "Undo Replace in " + plural(len(r.undo), "note")
		p.h.ToastWithAction(level, r.String(), plugin.ToastAction{Label: label, Run: func() { p.undoRewrite(r.undo) }, Undoes: true})
	})
}

func (p *Plugin) unsaved(done []rewritten) int {
	if p.h.Settings().Autosave.Mode != settings.AutosaveOff {
		return 0
	}
	n := 0
	for _, r := range done {
		if r.doc != nil && r.doc.Modified() {
			n++
		}
	}
	return n
}

func (p *Plugin) undoRewrite(done []rewritten) {
	var restored int
	var left []string
	var closed []rewritten
	for _, r := range done {
		d := p.openDocument(r.file)
		switch {
		case d == nil:
			closed = append(closed, r)
		case bytes.Equal(d.Buffer().Bytes(), r.after):
			b := d.Buffer()
			if err := d.Apply([]buffer.Edit{{Range: buffer.Range{End: b.End()}, Text: string(r.before)}}); err != nil {
				left = append(left, p.h.RelPath(r.file))
				continue
			}
			restored++
		default:
			left = append(left, p.h.RelPath(r.file))
		}
	}
	v, fsys := p.h.Vault(), p.h.FS()
	plugin.Async(p.h, func() ([]string, error) {
		var failed []string
		for _, r := range closed {
			data, err := fsys.ReadFile(r.file)
			if err != nil || !bytes.Equal(data, r.after) || ports.WriteFileIf(fsys, r.file, r.before, func(now []byte) bool { return bytes.Equal(now, r.after) }) != nil {
				failed = append(failed, r.file)
				continue
			}
			v.Update(r.file, string(r.before))
		}
		return failed, nil
	}, func(failed []string, _ error) {
		restored += len(closed) - len(failed)
		for _, file := range failed {
			left = append(left, p.h.RelPath(file))
		}
		p.indexChanged()
		text := "Undid the replace in " + plural(restored, "note")
		if len(left) > 0 {
			p.h.Toast(plugin.ToastWarn, text+"; left "+strings.Join(left, ", ")+" as it changed since")
			return
		}
		p.h.Toast(plugin.ToastSuccess, text)
	})
}

func matches(n int) string {
	if n == 1 {
		return "1 match"
	}
	return itoa(n) + " matches"
}

func replaceMentions(name, with string) lineRewrite {
	needle := strings.ToLower(name)
	return func(line string) (string, int) {
		lower := strings.ToLower(line)
		if len(lower) != len(line) || !strings.Contains(lower, needle) {
			return line, 0
		}
		links := mdlink.Parse(line).LinksOnLine(0)
		var out strings.Builder
		count, from := 0, 0
		for at := 0; ; {
			i := strings.Index(lower[at:], needle)
			if i < 0 {
				break
			}
			r := textRange{at + i, at + i + len(needle)}
			at = r.end
			if !standaloneMention(line, r, links) {
				continue
			}
			out.WriteString(line[from:r.start])
			out.WriteString(with)
			from = r.end
			count++
		}
		out.WriteString(line[from:])
		return out.String(), count
	}
}

func (p *Plugin) mentionsOf(file, name string) (files []string, count int) {
	seen := map[string]bool{}
	for _, m := range p.h.Vault().UnlinkedMentions(file) {
		if !strings.EqualFold(m.Context[m.Start:m.End], name) {
			continue
		}
		count++
		if !seen[m.Source] {
			seen[m.Source] = true
			files = append(files, m.Source)
		}
	}
	return files, count
}

func (p *Plugin) offerMentionRename(message, name, with string, files []string, count int) {
	if count == 0 || strings.EqualFold(name, with) {
		p.h.Toast(plugin.ToastSuccess, message)
		return
	}
	label := "Also replace " + plural(count, "unlinked mention")
	p.h.ToastWithAction(plugin.ToastSuccess, message, plugin.ToastAction{Label: label, Run: func() {
		p.rewriteNotes(files, replaceMentions(name, with), history.BeforeBulk, func(r rewriteReport) {
			p.h.Toast(r.level(), r.replacedIn(plural(r.replaced, "mention")))
		})
	}})
}
