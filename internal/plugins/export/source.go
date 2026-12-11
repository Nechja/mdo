package export

import (
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/embed"
	"mdoffice/internal/plugin"
)

const (
	compileTitle   = "Compile Folder"
	compileCommand = "export.compile"
)

type source struct {
	name      string
	path      string
	dir       string
	lines     []string
	title     string
	folder    string
	expanded  bool
	members   map[string]bool
	toc       bool
	titlePage bool
	author    string
	subtitle  string
	date      string
	titles    map[string]string
	lang      string

	chapterNotes bool
}

func (p *Plugin) documentSource(doc plugin.Document) source {
	buf := doc.Buffer()
	lines := make([]string, buf.LineCount())
	for i := range lines {
		lines[i] = buf.Line(i)
	}
	src := source{name: strings.TrimSuffix(doc.Name(), filepath.Ext(doc.Name())), path: doc.Path(), lines: lines}
	src.dir = filepath.ToSlash(p.h.VaultRoot())
	if src.path != "" {
		src.dir = path.Dir(filepath.ToSlash(src.path))
	}
	return src
}

type expansion struct {
	embed.Expander
	breaks   bool
	chapters int
	notes    []string
}

func (p *Plugin) expansion(from, base string) *expansion {
	e := &expansion{}
	e.Expander = embed.Expander{Base: base, Vault: p.h.Vault(), Root: p.h.VaultRoot(), Read: p.noteText, Chain: map[string]bool{}}
	if from != "" {
		e.Chain[filepath.ToSlash(filepath.Clean(from))] = true
	}
	e.Enter = func(at embed.Embed) []string {
		var out []string
		if at.Whole && at.Depth == 0 && e.breaks && e.chapters > 0 {
			out = append(out, "", pageBreak)
		}
		if at.Whole && at.Depth == 0 {
			e.chapters++
		}
		if at.Whole {
			e.notes = append(e.notes, at.Note)
		}
		return append(out, "", sourceLine(at.Note), "")
	}
	e.Leave = func(at embed.Embed) []string { return []string{"", sourceLine(at.Self), ""} }
	return e
}

func (p *Plugin) expandEmbeds(from, base string, lines []string) []string {
	e := p.expansion(from, base)
	e.breaks = true
	return e.Expand(from, "", lines, 0)
}

func (p *Plugin) noteText(file string) (string, error) {
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\ufeff"), nil
}

func (p *Plugin) noteBody(file string) ([]string, error) {
	text, err := p.noteText(file)
	if err != nil {
		return nil, err
	}
	return embed.Body(text), nil
}
