package core

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"mdoffice/internal/plugin"
)

const (
	templateMemoryFile = "templates.json"
	recentAnswers      = 5
)

type templateMemory struct {
	Answers map[string][]string `json:"answers"`
	Folders map[string]string   `json:"folders"`
	madeBy  map[int]string
}

func (p *Plugin) templateMemory() *templateMemory {
	if p.templates != nil {
		return p.templates
	}
	m := &templateMemory{Answers: map[string][]string{}, Folders: map[string]string{}, madeBy: map[int]string{}}
	p.templates = m
	if file := p.templateMemoryPath(); file != "" {
		if data, err := p.h.FS().ReadFile(file); err == nil {
			_ = json.Unmarshal(data, m)
		}
	}
	if m.Answers == nil {
		m.Answers = map[string][]string{}
	}
	if m.Folders == nil {
		m.Folders = map[string]string{}
	}
	return m
}

func (p *Plugin) followTemplateNotes(e plugin.DocumentEvent) {
	if p.templates == nil {
		return
	}
	m := p.templates
	template, ok := m.madeBy[e.Doc.ID()]
	switch {
	case !ok:
	case e.Kind == plugin.DocumentClosed:
		delete(m.madeBy, e.Doc.ID())
	case e.Kind == plugin.DocumentRenamed && !e.Doc.Untitled():
		m.Folders[template] = p.h.RelPath(path.Dir(e.Doc.Path()))
		p.saveTemplateMemory()
	}
}

func (p *Plugin) templateMemoryPath() string {
	if dir := p.h.StateDir(); dir != "" {
		return path.Join(dir, templateMemoryFile)
	}
	return ""
}

func (p *Plugin) saveTemplateMemory() {
	file := p.templateMemoryPath()
	if file == "" {
		return
	}
	data, err := json.MarshalIndent(p.templateMemory(), "", "  ")
	if err != nil {
		return
	}
	fsys := p.h.FS()
	if err := fsys.MkdirAll(path.Dir(file)); err == nil {
		err = fsys.WriteFile(file, append(data, '\n'))
		if err != nil {
			p.h.Logf("templates: %v", err)
		}
	}
}

func (m *templateMemory) remember(field, answer string) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return
	}
	recent := slices.DeleteFunc(slices.Clone(m.Answers[field]), func(s string) bool { return s == answer })
	m.Answers[field] = append([]string{answer}, recent[:min(len(recent), recentAnswers-1)]...)
}

func (m *templateMemory) suggestions(field, typed string) []string {
	var out []string
	for _, answer := range m.Answers[field] {
		if strings.HasPrefix(strings.ToLower(answer), strings.ToLower(typed)) {
			out = append(out, answer)
		}
	}
	return out
}
