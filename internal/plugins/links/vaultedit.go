package links

import (
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

type lineRewrite func(line string) (string, int)

type rewriteReport struct {
	replaced int
	notes    int
	open     int
	failed   []string
}

func (r rewriteReport) String() string {
	text := "Replaced " + plural(r.replaced, "occurrence") + " in " + plural(r.notes, "note")
	if r.open > 0 {
		text += "; " + plural(r.open, "open note") + " changed but not saved, Ctrl+Z undoes each"
	}
	if len(r.failed) > 0 {
		text += "; could not change " + strings.Join(r.failed, ", ")
	}
	return text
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

func (p *Plugin) rewriteDocument(d plugin.Document, rewrite lineRewrite) (int, error) {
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
		return 0, nil
	}
	p.h.KeepVersion(d.Path(), b.Bytes(), history.BeforeBulk)
	return total, d.Apply(edits)
}

func (p *Plugin) rewriteNotes(files []string, rewrite lineRewrite, done func(rewriteReport)) {
	var report rewriteReport
	var closed []string
	for _, file := range files {
		d := p.openDocument(file)
		if d == nil {
			closed = append(closed, file)
			continue
		}
		n, err := p.rewriteDocument(d, rewrite)
		switch {
		case err != nil:
			report.failed = append(report.failed, p.noteTitle(file))
		case n > 0:
			report.replaced += n
			report.notes++
			report.open++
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
			h.KeepVersion(file, data, history.BeforeBulk)
			if err := fsys.WriteFile(file, []byte(text)); err != nil {
				disk.failed = append(disk.failed, file)
				continue
			}
			v.Update(file, text)
			disk.replaced += n
			disk.notes++
		}
		return disk, nil
	}, func(disk rewriteReport, _ error) {
		report.replaced += disk.replaced
		report.notes += disk.notes
		for _, file := range disk.failed {
			report.failed = append(report.failed, p.h.RelPath(file))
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
	whole, anywhere := replaceLiteral(find, with, true), replaceLiteral(find, with, false)
	for _, res := range p.h.Vault().Search(query, vaultSearchAll) {
		text := p.noteText(res.Path)
		n := countIn(text, anywhere)
		if n == 0 {
			continue
		}
		plan.files = append(plan.files, res.Path)
		plan.anywhere += n
		plan.anywhereIn++
		if w := countIn(text, whole); w > 0 {
			plan.whole += w
			plan.wholeIn++
		}
	}
	if plan.anywhere == 0 {
		p.h.Toast(plugin.ToastInfo, "No notes contain “"+find+"” with that exact case")
		return
	}
	message := "Replace “" + find + "” with “" + with + "” (exact case).\n" +
		"Whole words: " + matches(plan.whole) + " in " + plural(plan.wholeIn, "note") + "\n" +
		"Anywhere, also inside longer words: " + matches(plan.anywhere) + " in " + plural(plan.anywhereIn, "note")
	buttons := []plugin.Button{
		{Label: "Whole Words (" + itoa(plan.whole) + ")", Default: true},
		{Label: "Anywhere (" + itoa(plan.anywhere) + ")"},
		{Label: "Cancel"},
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Replace in All Notes", Message: message, Buttons: buttons,
		OnChoice: func(choice int) {
			switch {
			case choice == 0 && plan.whole > 0:
				p.applyVaultReplace(plan.files, replaceLiteral(find, with, true))
			case choice == 1:
				p.applyVaultReplace(plan.files, replaceLiteral(find, with, false))
			case choice == 0:
				p.h.SetStatusMessage("No whole-word matches for “" + find + "”")
			}
		},
	})
}

func (p *Plugin) applyVaultReplace(files []string, rewrite lineRewrite) {
	p.rewriteNotes(files, rewrite, func(r rewriteReport) {
		level := plugin.ToastSuccess
		if len(r.failed) > 0 {
			level = plugin.ToastWarn
		}
		p.h.Toast(level, r.String())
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
		p.rewriteNotes(files, replaceMentions(name, with), func(r rewriteReport) {
			level := plugin.ToastSuccess
			if len(r.failed) > 0 {
				level = plugin.ToastWarn
			}
			p.h.Toast(level, strings.Replace(r.String(), "occurrence", "mention", 1))
		})
	}})
}
