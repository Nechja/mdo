package daily

import (
	"fmt"
	"path"
	"strings"
	"time"

	"mdoffice/internal/plugin"
)

const autoOpenedFile = "daily-auto-opened"

func (p *Plugin) openToday() {
	day := p.today()
	file := p.fileFor(day)
	previous := p.autoOpened()
	_, existed := p.h.FS().Stat(file)
	p.open(day)
	if p.documentFor(file) == nil {
		return
	}
	p.rememberAutoOpened(file)
	if previous != file {
		p.closeIfQuiet(previous)
	}
	_, fresh := p.fresh[file]
	createdWithTasks := existed != nil && !fresh
	if !p.offered[file] && !createdWithTasks {
		p.offerCarry(day, file)
	}
}

func (p *Plugin) offerCarry(day time.Time, file string) {
	p.offered[file] = true
	source, ok := p.noteBefore(day)
	if !ok {
		return
	}
	c, err := p.read(source)
	if err != nil || len(c.tasks) == 0 {
		return
	}
	when := p.h.RelPath(source)
	if from, ok := p.dayOf(source); ok && day.Sub(from) < 7*24*time.Hour {
		when = from.Format("Monday")
	}
	noun := "tasks"
	if len(c.tasks) == 1 {
		noun = "task"
	}
	p.h.ToastWithAction(plugin.ToastInfo, fmt.Sprintf("%d open %s from %s", len(c.tasks), noun, when),
		plugin.ToastAction{Label: "Carry Over", Run: p.carryOver})
}

func (p *Plugin) closeIfQuiet(file string) {
	day, ok := p.dayOf(file)
	if !ok || !day.Before(p.today()) {
		return
	}
	for _, d := range p.h.Documents() {
		if d.Path() == file && !d.Modified() {
			p.h.CloseDocument(d)
			return
		}
	}
}

func (p *Plugin) autoOpenedPath() string {
	if dir := p.h.StateDir(); dir != "" {
		return path.Join(dir, autoOpenedFile)
	}
	return ""
}

func (p *Plugin) autoOpened() string {
	file := p.autoOpenedPath()
	if file == "" {
		return ""
	}
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func (p *Plugin) rememberAutoOpened(note string) {
	file := p.autoOpenedPath()
	if file == "" {
		return
	}
	fsys := p.h.FS()
	if err := fsys.MkdirAll(path.Dir(file)); err == nil {
		err = fsys.WriteFile(file, []byte(note+"\n"))
		if err != nil {
			p.h.Logf("daily: %v", err)
		}
	}
}

func (p *Plugin) forgetAutoOpened(note string) {
	if note != "" && p.autoOpened() == note {
		p.rememberAutoOpened("")
	}
}
