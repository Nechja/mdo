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
	if len(cs) == 0 {
		where := "the daily notes of the last week"
		if len(looked) == 1 {
			where = p.h.RelPath(looked[0])
		}
		p.h.SetStatusMessage("No open tasks in " + where)
		return
	}
	end, err := p.appendTasks(today, cs)
	if err != nil {
		p.fail("Could not add the tasks to "+p.h.RelPath(today.Path()), err)
		return
	}
	p.h.RevealPosition(today, end)
	for _, c := range cs {
		if err := p.markMoved(c); err != nil {
			p.fail("Could not mark the carried tasks in "+p.h.RelPath(c.file), err)
			return
		}
	}
	noun, them := "tasks", "them"
	if cs.count() == 1 {
		noun, them = "task", "it"
	}
	from := p.h.RelPath(cs[0].file)
	if len(cs) > 1 {
		from = fmt.Sprintf("%d daily notes", len(cs))
	}
	p.h.SetStatusMessage(fmt.Sprintf("Carried over %d open %s from %s and marked %s [>] there", cs.count(), noun, from, them))
}

func (p *Plugin) openTasksBefore(day time.Time) carried {
	cs, _ := p.recentTasks(day)
	return cs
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
	spans := markdown.NewCache(markdown.Lines(c.lines))
	heading := ""
	for i, line := range c.lines {
		if info := spans.Info(i); info.Block == markdown.BlockHeading {
			heading = ""
			if info.Level > 1 {
				heading = strings.TrimSpace(line)
			}
		}
		for _, span := range spans.Line(i) {
			if span.Kind == markdown.KindTaskUnchecked && strings.TrimSpace(line[min(len(line), span.Start+3):]) != "" {
				c.tasks = append(c.tasks, taskAt{line: i, col: span.Start, heading: heading})
			}
		}
	}
	return c, nil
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

func (p *Plugin) markMoved(c carry) error {
	if c.doc != nil {
		p.h.KeepVersion(c.doc.Path(), c.doc.Buffer().Bytes(), history.BeforeBulk)
		edits := make([]buffer.Edit, len(c.tasks))
		for i, t := range c.tasks {
			edits[i] = buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: t.line, Col: t.col + 1}, End: buffer.Pos{Line: t.line, Col: t.col + 2}}, Text: ">"}
		}
		return p.changeAndSave(c.doc, func() error { return c.doc.Apply(edits) })
	}
	if err := p.h.CheckDerivedWrite(c.file); err != nil {
		return err
	}
	lines := append([]string{}, c.lines...)
	for _, t := range c.tasks {
		lines[t.line] = lines[t.line][:t.col+1] + ">" + lines[t.line][t.col+2:]
	}
	content := strings.Join(lines, "\n")
	p.h.KeepVersion(c.file, []byte(strings.Join(c.lines, "\n")), history.BeforeBulk)
	if err := p.h.FS().WriteFile(c.file, []byte(content)); err != nil {
		return err
	}
	p.h.Vault().Update(c.file, content)
	return nil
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
