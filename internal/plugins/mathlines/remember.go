package mathlines

import (
	"encoding/json"
	"path"

	"mdoffice/internal/plugin"
)

const gridMemoryFile = "sheets.json"

type gridMemory struct {
	Grid map[string]int `json:"grid"`
}

func (p *Plugin) gridMemoryPath() string {
	if dir := p.h.StateDir(); dir != "" {
		return path.Join(dir, gridMemoryFile)
	}
	return ""
}

func (p *Plugin) gridFiles() map[string]int {
	if p.remembered != nil {
		return p.remembered
	}
	p.remembered = map[string]int{}
	if file := p.gridMemoryPath(); file != "" {
		if data, err := p.h.FS().ReadFile(file); err == nil {
			var m gridMemory
			if json.Unmarshal(data, &m) == nil && m.Grid != nil {
				p.remembered = m.Grid
			}
		}
	}
	return p.remembered
}

func (p *Plugin) saveGridFiles() {
	file := p.gridMemoryPath()
	if file == "" {
		return
	}
	data, err := json.MarshalIndent(gridMemory{Grid: p.gridFiles()}, "", "  ")
	if err != nil {
		return
	}
	if err := p.h.FS().MkdirAll(path.Dir(file)); err == nil {
		if err := p.h.FS().WriteFile(file, append(data, '\n')); err != nil {
			p.h.Logf("mathlines: %v", err)
		}
	}
}

func (p *Plugin) rememberGrid(d plugin.Document, line int) {
	if d.Untitled() || d.Path() == "" {
		return
	}
	files := p.gridFiles()
	if at, ok := files[d.Path()]; ok && at == line {
		return
	}
	files[d.Path()] = line
	p.saveGridFiles()
}

func (p *Plugin) forgetGrid(d plugin.Document) {
	files := p.gridFiles()
	if _, ok := files[d.Path()]; !ok {
		return
	}
	delete(files, d.Path())
	p.saveGridFiles()
}

func (p *Plugin) leftGrid(d plugin.Document) {
	p.h.Post(func() {
		if p.quitting {
			return
		}
		for _, open := range p.h.Documents() {
			if open.ID() == d.ID() && p.h.ActiveViewID(d) != viewID {
				p.forgetGrid(d)
				return
			}
		}
	})
}

func (p *Plugin) reopenGrid(e plugin.DocumentEvent) {
	d := e.Doc
	switch e.Kind {
	case plugin.DocumentOpened, plugin.DocumentActivated:
		p.h.Post(func() { p.considerGrid(d) })
	case plugin.DocumentSaved, plugin.DocumentRenamed:
		if g := p.grids[d.ID()]; g != nil && p.h.ActiveViewID(d) == viewID {
			p.considered[d.ID()] = true
			p.rememberGrid(d, g.anchorLine)
		}
	case plugin.DocumentClosed:
		delete(p.considered, d.ID())
	}
}

func (p *Plugin) considerActiveGrid() {
	if d := p.h.ActiveDocument(); d != nil {
		p.considerGrid(d)
	}
}

func (p *Plugin) considerGrid(d plugin.Document) {
	if p.considered[d.ID()] || p.h.ActiveDocument() != d {
		return
	}
	p.considered[d.ID()] = true
	if d.Untitled() || d.Path() == "" || p.h.ActiveViewID(d) != "" {
		return
	}
	if line, ok := p.gridFiles()[d.Path()]; ok && p.viewAvailable(d, line) {
		p.openAt(d, line)
	}
}
