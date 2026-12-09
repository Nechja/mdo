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

func (p *Plugin) carryOver() {
	source, ok := p.noteBefore(p.today())
	if !ok {
		p.h.SetStatusMessage("No earlier daily note")
		return
	}
	p.open(p.today())
	today := p.documentFor(p.fileFor(p.today()))
	if today == nil {
		return
	}
	c, err := p.read(source)
	if err != nil {
		p.fail("Could not read "+p.h.RelPath(source), err)
		return
	}
	if len(c.tasks) == 0 {
		p.h.SetStatusMessage("No open tasks in " + p.h.RelPath(source))
		return
	}
	if err := p.appendTasks(today, c); err != nil {
		p.fail("Could not add the tasks to "+p.h.RelPath(today.Path()), err)
		return
	}
	if err := p.markMoved(c); err != nil {
		p.fail("Could not mark the carried tasks in "+p.h.RelPath(source), err)
		return
	}
	noun, them := "tasks", "them"
	if len(c.tasks) == 1 {
		noun, them = "task", "it"
	}
	p.h.SetStatusMessage(fmt.Sprintf("Carried over %d open %s from %s and marked %s [>] there", len(c.tasks), noun, p.h.RelPath(source), them))
}

func (p *Plugin) openTasksBefore(day time.Time) (carry, bool) {
	file, ok := p.noteBefore(day)
	if !ok {
		return carry{}, false
	}
	c, err := p.read(file)
	if err != nil {
		p.fail("Could not read "+p.h.RelPath(file), err)
		return carry{}, false
	}
	return c, true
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

func (p *Plugin) appendTasks(d plugin.Document, c carry) error {
	b := d.Buffer()
	old := make([]string, b.LineCount())
	for i := range old {
		old[i] = b.Line(i)
	}
	lines := old
	carried := c.carriedLines()
	for start := 0; start < len(carried); {
		end := start + 1
		for end < len(carried) && c.tasks[end].heading == c.tasks[start].heading {
			end++
		}
		lines = placeTasks(lines, c.tasks[start].heading, carried[start:end])
		start = end
	}
	first := 0
	for first < len(old)-1 && first < len(lines)-1 && old[first] == lines[first] {
		first++
	}
	return p.changeAndSave(d, func() error { return d.ReplaceLines(first, len(old)-1, lines[first:]) })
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
