package links

import (
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const syncDelay = 150 * time.Millisecond

type indexJob struct {
	path     string
	text     string
	fromDisk bool
	stamp    uint64
}

type restamps map[string]map[uint64]uint64

func (r restamps) rebase(job *indexJob) {
	for {
		to, ok := r[job.path][job.stamp]
		if !ok {
			return
		}
		job.stamp = to
	}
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
			s.queue = append(s.queue, indexJob{path: file, fromDisk: true, stamp: p.h.Vault().Stamp(file)})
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
	v := p.h.Vault()
	for id, d := range s.dirty {
		delete(s.dirty, id)
		if !p.inVault(d.Path()) {
			continue
		}
		s.unsaved[id] = d.Path()
		s.queue = append(s.queue, indexJob{path: d.Path(), text: d.Buffer().Text(), stamp: v.Stamp(d.Path())})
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
		return indexBatch(v, files, jobs)
	}, func(out any) {
		s.running = false
		written := out.(restamps)
		for i := range s.queue {
			written.rebase(&s.queue[i])
		}
		p.indexChanged()
		p.runIndexJobs()
	})
}

func indexBatch(v *vault.Vault, files ports.FS, jobs []indexJob) restamps {
	written := restamps{}
	for _, job := range jobs {
		written.rebase(&job)
		var to uint64
		var ok bool
		if !job.fromDisk {
			to, ok = v.UpdateAt(job.path, job.text, job.stamp)
		} else if data, err := files.ReadFile(job.path); err != nil {
			to, ok = v.RemoveAt(job.path, job.stamp)
		} else {
			to, ok = v.UpdateAt(job.path, strings.ReplaceAll(string(data), "\r\n", "\n"), job.stamp)
		}
		if ok {
			if written[job.path] == nil {
				written[job.path] = map[uint64]uint64{}
			}
			written[job.path][job.stamp] = to
		}
	}
	return written
}

func (p *Plugin) activeNoteInVault() bool {
	d := p.h.ActiveDocument()
	return d != nil && !d.Untitled() && p.inVault(d.Path())
}
