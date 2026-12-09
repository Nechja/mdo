package links

import (
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/plugin"
)

const syncDelay = 150 * time.Millisecond

type indexJob struct {
	path     string
	text     string
	fromDisk bool
}

type vaultSync struct {
	generation int
	dirty      map[int]plugin.Document
	unsaved    map[int]string
	queue      []indexJob
	running    bool
	trigger    func()
	listeners  []func()
}

func itoa(n int) string { return strconv.Itoa(n) }

func (p *Plugin) registerSync() {
	p.sync = &vaultSync{dirty: map[int]plugin.Document{}, unsaved: map[int]string{}}
	p.sync.trigger = p.h.Debounce(syncDelay, p.pushDirty)
	p.h.AddDocumentListener(p.syncDocument)
	p.h.AddVaultListener(p.indexChanged)
}

func (p *Plugin) onIndexChange(listener func()) {
	p.sync.listeners = append(p.sync.listeners, listener)
}

func (p *Plugin) indexChanged() {
	p.sync.generation++
	for _, listener := range p.sync.listeners {
		listener()
	}
}

func (p *Plugin) syncDocument(e plugin.DocumentEvent) {
	s := p.sync
	id := e.Doc.ID()
	switch e.Kind {
	case plugin.DocumentChanged:
		p.markDirty(e.Doc)
	case plugin.DocumentRenamed:
		if e.Doc.Modified() {
			p.markDirty(e.Doc)
		}
		p.indexChanged()
	case plugin.DocumentSaved:
		delete(s.unsaved, id)
		delete(s.dirty, id)
		p.indexChanged()
	case plugin.DocumentClosed:
		delete(s.dirty, id)
		if file, pushed := s.unsaved[id]; pushed {
			delete(s.unsaved, id)
			s.queue = append(s.queue, indexJob{path: file, fromDisk: true})
			p.runIndexJobs()
		}
	}
}

func (p *Plugin) markDirty(d plugin.Document) {
	if !p.inVault(d.Path()) {
		return
	}
	p.sync.dirty[d.ID()] = d
	p.sync.trigger()
}

func (p *Plugin) pushDirty() {
	s := p.sync
	for id, d := range s.dirty {
		delete(s.dirty, id)
		if !p.inVault(d.Path()) {
			continue
		}
		s.unsaved[id] = d.Path()
		s.queue = append(s.queue, indexJob{path: d.Path(), text: d.Buffer().Text()})
	}
	p.runIndexJobs()
}

func (p *Plugin) runIndexJobs() {
	s := p.sync
	if s.running || len(s.queue) == 0 {
		return
	}
	jobs := s.queue
	s.queue = nil
	s.running = true
	v, files := p.h.Vault(), p.h.FS()
	p.h.Go(func() any {
		for _, job := range jobs {
			if !job.fromDisk {
				v.Update(job.path, job.text)
				continue
			}
			data, err := files.ReadFile(job.path)
			if err != nil {
				v.Remove(job.path)
				continue
			}
			v.Update(job.path, strings.ReplaceAll(string(data), "\r\n", "\n"))
		}
		return nil
	}, func(any) {
		s.running = false
		p.indexChanged()
		p.runIndexJobs()
	})
}

func (p *Plugin) activeNoteInVault() bool {
	d := p.h.ActiveDocument()
	return d != nil && !d.Untitled() && p.inVault(d.Path())
}
