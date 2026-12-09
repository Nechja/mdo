package daily

import (
	"fmt"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

type taskAt struct {
	line, col int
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
	if err := p.appendTasks(today, c.carriedLines()); err != nil {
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
	for i := range c.lines {
		for _, span := range spans.Line(i) {
			if span.Kind == markdown.KindTaskUnchecked {
				c.tasks = append(c.tasks, taskAt{line: i, col: span.Start})
			}
		}
	}
	return c, nil
}

func (p *Plugin) appendTasks(d plugin.Document, tasks []string) error {
	b := d.Buffer()
	last := b.LineCount() - 1
	end := last
	for end >= 0 && strings.TrimSpace(b.Line(end)) == "" {
		end--
	}
	lines := append(append([]string{}, tasks...), "")
	first := 0
	if end >= 0 {
		first = end
		lines = append([]string{b.Line(end), ""}, lines...)
	}
	return p.changeAndSave(d, func() error { return d.ReplaceLines(first, last, lines) })
}

func (p *Plugin) markMoved(c carry) error {
	if c.doc != nil {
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
