package daily

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

type taskAt struct {
	line, col int
	heading   string
}

type carry struct {
	file  string
	doc   plugin.Document
	lines []string
	tasks []taskAt
}

func (c carry) carriedLines() []string {
	indent := -1
	for _, t := range c.tasks {
		line := c.lines[t.line]
		n := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent < 0 || n < indent {
			indent = n
		}
	}
	out := make([]string, len(c.tasks))
	for i, t := range c.tasks {
		out[i] = strings.TrimRight(c.lines[t.line][indent:], "\r")
	}
	return out
}

const carryWindow = 7 * 24 * time.Hour

type carried []carry

func (cs carried) count() int {
	n := 0
	for _, c := range cs {
		n += len(c.tasks)
	}
	return n
}

func (cs carried) lines() []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.carriedLines()...)
	}
	return out
}

func (p *Plugin) carryOver() {
	if _, ok := p.noteBefore(p.today()); !ok {
		p.h.SetStatusMessage("No earlier daily note")
		return
	}
	p.open(p.today())
	today := p.documentFor(p.fileFor(p.today()))
	if today == nil {
		return
	}
	cs, looked := p.recentTasks(p.today())
	older := p.olderTasks(p.today(), looked)
	if len(cs) == 0 {
		where := "the daily notes of the last week"
		if len(looked) == 1 {
			where = p.h.RelPath(looked[0])
		}
		p.h.SetStatusMessage("No open tasks in " + where)
		p.mentionOlder(older)
		return
	}
	end, err := p.appendTasks(today, cs)
	if err != nil {
		p.fail("Could not add the tasks to "+p.h.RelPath(today.Path()), err)
		return
	}
	p.h.RevealPosition(today, end)
	marked := 0
	for _, c := range cs {
		n, err := p.markMoved(c)
		if err != nil {
			p.fail("Could not mark the carried tasks in "+p.h.RelPath(c.file), err)
			return
		}
		marked += n
	}
	p.h.SetStatusMessage(carriedMessage(cs.count(), marked, p.h.RelPath(cs[0].file), len(cs)))
	p.mentionOlder(older)
}

func carriedMessage(count, marked int, first string, notes int) string {
	noun, them := "tasks", "them"
	if count == 1 {
		noun, them = "task", "it"
	}
	from := first
	if notes > 1 {
		from = fmt.Sprintf("%d daily notes", notes)
	}
	text := fmt.Sprintf("Carried over %d open %s from %s", count, noun, from)
	switch {
	case marked == count:
		return text + " and marked " + them + " [>] there"
	case marked == 0:
		return text + "; none could be marked [>] there because the note changed on disk"
	}
	return fmt.Sprintf("%s; marked %d [>] there, the rest changed on disk", text, marked)
}

func (p *Plugin) openTaskLines() []string {
	cs, _ := p.recentTasks(p.today().AddDate(0, 0, 1))
	return cs.lines()
}

func (p *Plugin) tasksBefore(day time.Time) (recent, older carried) {
	recent, looked := p.recentTasks(day)
	return recent, p.olderTasks(day, looked)
}

func (p *Plugin) recentTasks(day time.Time) (carried, []string) {
	days, files := p.notes()
	var cs carried
	var looked []string
	for i := len(days) - 1; i >= 0; i-- {
		if !days[i].Before(day) {
			continue
		}
		if len(looked) > 0 && day.Sub(days[i]) > carryWindow {
			break
		}
		file := files[days[i]]
		looked = append(looked, file)
		c, err := p.read(file)
		if err != nil {
			p.fail("Could not read "+p.h.RelPath(file), err)
			continue
		}
		if len(c.tasks) > 0 {
			cs = append(carried{c}, cs...)
		}
	}
	return cs, looked
}

func (p *Plugin) olderTasks(day time.Time, looked []string) carried {
	days, files := p.notes()
	var cs carried
	for i := len(days) - 1; i >= 0; i-- {
		file := files[days[i]]
		if !days[i].Before(day) || slices.Contains(looked, file) {
			continue
		}
		if c, err := p.read(file); err == nil && len(c.tasks) > 0 {
			cs = append(cs, c)
		}
	}
	return cs
}

func (p *Plugin) mentionOlder(older carried) {
	n := older.count()
	if n == 0 {
		return
	}
	text := fmt.Sprintf("%d older open tasks not carried", n)
	if n == 1 {
		text = "1 older open task not carried"
	}
	p.h.ToastWithAction(plugin.ToastInfo, text, plugin.ToastAction{Label: "Show", Run: func() { p.showOlder(older) }})
}

func (p *Plugin) showOlder(older carried) {
	if len(older) == 1 {
		p.openFile(older[0].file)
		return
	}
	items := make([]plugin.PickItem, len(older))
	for i, c := range older {
		noun := "open tasks"
		if len(c.tasks) == 1 {
			noun = "open task"
		}
		items[i] = plugin.PickItem{Label: p.h.RelPath(c.file), Detail: fmt.Sprintf("%d %s", len(c.tasks), noun), Data: c.file}
	}
	p.h.Pick(plugin.PickOptions{
		Title:       "Older Open Tasks",
		Placeholder: "Open a daily note",
		Items:       items,
		OnAccept: func(item plugin.PickItem) {
			if file, ok := item.Data.(string); ok {
				p.openFile(file)
			}
		},
	})
}

func (p *Plugin) documentFor(file string) plugin.Document {
	for _, d := range p.h.Documents() {
		if d.Path() == file {
			return d
		}
	}
	return nil
}

func (p *Plugin) read(file string) (carry, error) {
	c := carry{file: file, doc: p.documentFor(file)}
	if c.doc != nil {
		b := c.doc.Buffer()
		for i := 0; i < b.LineCount(); i++ {
			c.lines = append(c.lines, b.Line(i))
		}
	} else {
		data, err := p.h.FS().ReadFile(file)
		if err != nil {
			return c, err
		}
		c.lines = strings.Split(string(data), "\n")
	}
	c.tasks = openTasks(c.lines)
	return c, nil
}

func openTasks(lines []string) []taskAt {
	var tasks []taskAt
	spans := markdown.NewCache(markdown.Lines(lines))
	heading := ""
	for i, line := range lines {
		if info := spans.Info(i); info.Block == markdown.BlockHeading {
			heading = ""
			if info.Level > 1 {
				heading = strings.TrimSpace(line)
			}
		}
		for _, span := range spans.Line(i) {
			if span.Kind == markdown.KindTaskUnchecked && strings.TrimSpace(line[min(len(line), span.Start+3):]) != "" {
				tasks = append(tasks, taskAt{line: i, col: span.Start, heading: heading})
			}
		}
	}
	return tasks
}

func (p *Plugin) appendTasks(d plugin.Document, cs carried) (buffer.Pos, error) {
	b := d.Buffer()
	old := make([]string, b.LineCount())
	for i := range old {
		old[i] = b.Line(i)
	}
	lines := old
	type group struct {
		heading string
		tasks   []string
	}
	var groups []group
	for _, c := range cs {
		for i, line := range c.carriedLines() {
			heading := c.tasks[i].heading
			at := slices.IndexFunc(groups, func(g group) bool { return g.heading == heading })
			if at < 0 {
				groups = append(groups, group{heading: heading})
				at = len(groups) - 1
			}
			groups[at].tasks = append(groups[at].tasks, line)
		}
	}
	for _, g := range groups {
		lines = placeTasks(lines, g.heading, g.tasks)
	}
	end := lastCarried(lines, cs.lines())
	if box := strings.Index(lines[end.Line], "] "); box >= 0 {
		fresh := strings.TrimLeft(lines[end.Line][:box+2], " \t")
		lines = slices.Insert(lines, end.Line+1, fresh)
		end = buffer.Pos{Line: end.Line + 1, Col: len(fresh)}
	}
	first := 0
	for first < len(old)-1 && first < len(lines)-1 && old[first] == lines[first] {
		first++
	}
	if err := p.changeAndSave(d, func() error { return d.ReplaceLines(first, len(old)-1, lines[first:]) }); err != nil {
		return buffer.Pos{}, err
	}
	return end, nil
}

func lastCarried(lines, tasks []string) buffer.Pos {
	for i := len(lines) - 1; i >= 0; i-- {
		if slices.Contains(tasks, lines[i]) {
			return buffer.Pos{Line: i, Col: len(lines[i])}
		}
	}
	return buffer.Pos{}
}

func placeTasks(lines []string, heading string, tasks []string) []string {
	at := slices.IndexFunc(lines, func(line string) bool { return heading != "" && strings.TrimSpace(line) == heading })
	if at < 0 {
		out := slices.Clone(lines[:lastFilled(lines, 0, len(lines))+1])
		if len(out) > 0 {
			out = append(out, "")
		}
		if heading != "" {
			out = append(out, heading, "")
		}
		return append(append(out, tasks...), "")
	}
	next := at + 1
	for next < len(lines) && (headingLevel(lines[next]) == 0 || headingLevel(lines[next]) > headingLevel(heading)) {
		next++
	}
	anchor := max(at, lastFilled(lines, at+1, next))
	out := slices.Clone(lines[:anchor+1])
	if anchor == at || !listItem(lines[anchor]) {
		out = append(out, "")
	}
	out = append(out, tasks...)
	if next < len(lines) {
		out = append(append(out, ""), lines[next:]...)
	} else {
		out = append(out, "")
	}
	return out
}

func lastFilled(lines []string, from, to int) int {
	for i := to - 1; i >= from; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return i
		}
	}
	return -1
}

func listItem(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "+ ") {
		return true
	}
	digits := len(trimmed) - len(strings.TrimLeft(trimmed, "0123456789"))
	return digits > 0 && (strings.HasPrefix(trimmed[digits:], ". ") || strings.HasPrefix(trimmed[digits:], ") "))
}

func headingLevel(line string) int {
	n := len(line) - len(strings.TrimLeft(line, "#"))
	if n == 0 || n > 6 || (n < len(line) && line[n] != ' ') {
		return 0
	}
	return n
}

func (p *Plugin) markMoved(c carry) (int, error) {
	if c.doc != nil {
		if plugin.KeepBeforeReplacing(p.h, c.doc, history.BeforeBulk) == plugin.ReplaceRefused {
			return 0, errVersionNotSaved
		}
		edits := make([]buffer.Edit, len(c.tasks))
		for i, t := range c.tasks {
			edits[i] = buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: t.line, Col: t.col + 1}, End: buffer.Pos{Line: t.line, Col: t.col + 2}}, Text: ">"}
		}
		return len(edits), p.changeAndSave(c.doc, func() error { return c.doc.Apply(edits) })
	}
	marked := 0
	err := p.h.RewriteNote(c.file, func(old []byte) []byte {
		lines, n := markedOnDisk(c, string(old))
		if marked = n; n == 0 {
			return nil
		}
		return []byte(strings.Join(lines, "\n"))
	})
	if err != nil {
		return 0, err
	}
	return marked, nil
}

func markedOnDisk(c carry, onDisk string) ([]string, int) {
	lines := strings.Split(onDisk, "\n")
	claimed := map[int]bool{}
	marked := 0
	for _, t := range c.tasks {
		want := c.lines[t.line]
		at := t.line
		if at >= len(lines) || lines[at] != want || claimed[at] {
			at = slices.IndexFunc(lines, func(line string) bool { return line == want })
			for at >= 0 && claimed[at] {
				next := slices.IndexFunc(lines[at+1:], func(line string) bool { return line == want })
				if next < 0 {
					at = -1
					break
				}
				at += next + 1
			}
		}
		if at < 0 {
			continue
		}
		claimed[at] = true
		lines[at] = lines[at][:t.col+1] + ">" + lines[at][t.col+2:]
		marked++
	}
	return lines, marked
}

func (p *Plugin) changeAndSave(d plugin.Document, change func() error) error {
	saved := !d.Modified()
	if err := change(); err != nil {
		return err
	}
	if saved {
		return p.h.SaveDocument(d)
	}
	return nil
}
