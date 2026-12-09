package diagrams

import (
	"hash/fnv"
	"slices"

	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/render"
)

const rememberedPictures = 64

type picture struct {
	diagram *graph.Diagram
	scene   *graph.Scene
	cells   [][]render.Cell
}

type pictureKey struct {
	hash          uint64
	ascii         bool
	width, height int
}

type pictureCache struct {
	entries map[pictureKey]*picture
	order   []pictureKey
}

func newPictureCache() *pictureCache { return &pictureCache{entries: map[pictureKey]*picture{}} }

func bodyHash(lines []string) uint64 {
	h := fnv.New64a()
	for _, line := range lines {
		h.Write([]byte(line))
		h.Write([]byte{'\n'})
	}
	return h.Sum64()
}

func (c *pictureCache) get(body []string, ascii bool) *picture {
	return c.fitted(body, ascii, 0, 0)
}

type staleKey struct {
	doc, start int
	fitted     bool
}

func (p *Plugin) pruneStale(doc int, starts []int) {
	for key := range p.stale {
		if key.doc == doc && !slices.Contains(starts, key.start) {
			delete(p.stale, key)
		}
	}
}

type preview struct {
	full, fitted *picture
}

type layoutJob struct {
	body          []string
	ascii         bool
	width, height int
}

func (j layoutJob) key() pictureKey {
	return pictureKey{bodyHash(j.body), j.ascii, j.width, j.height}
}

type jobSlot struct {
	running pictureKey
	next    *layoutJob
}

func (p *Plugin) request(slot staleKey, job layoutJob) {
	if current, busy := p.jobs[slot]; busy {
		if current.running != job.key() {
			current.next = &job
		} else {
			current.next = nil
		}
		return
	}
	p.start(slot, job)
}

func (p *Plugin) start(slot staleKey, job layoutJob) {
	p.jobs[slot] = &jobSlot{running: job.key()}
	p.h.Go(func() any {
		return buildFitted(job.body, job.ascii, job.width, job.height)
	}, func(result any) {
		current := p.jobs[slot]
		delete(p.jobs, slot)
		if current != nil && current.next != nil {
			p.start(slot, *current.next)
			return
		}
		p.pictures.put(job.key(), result.(*picture))
		delete(p.decor, slot.doc)
		p.h.Redraw()
	})
}

func (p *Plugin) previewFor(doc, start int, body []string, width, height int) (preview, bool) {
	ascii := p.ascii()
	slot := staleKey{doc, start, width > 0 || height > 0}
	job := layoutJob{body: body, ascii: ascii, width: width, height: height}
	if pic, ok := p.pictures.lookup(job.key()); ok {
		shown := preview{full: pic, fitted: pic}
		p.stale[slot] = shown
		return shown, true
	}
	if diagram.Cheap(body) {
		pic := p.pictures.fitted(body, ascii, width, height)
		shown := preview{full: pic, fitted: pic}
		p.stale[slot] = shown
		return shown, true
	}
	job.body = append([]string(nil), body...)
	p.request(slot, job)
	last, ok := p.stale[slot]
	return last, ok
}

func (c *pictureCache) fitted(body []string, ascii bool, width, height int) *picture {
	key := pictureKey{bodyHash(body), ascii, width, height}
	if pic, ok := c.entries[key]; ok {
		return pic
	}
	pic := buildFitted(body, ascii, width, height)
	c.put(key, pic)
	return pic
}

func (c *pictureCache) lookup(key pictureKey) (*picture, bool) {
	pic, ok := c.entries[key]
	return pic, ok
}

func buildFitted(body []string, ascii bool, width, height int) *picture {
	if width <= 0 && height <= 0 {
		return build(body, ascii)
	}
	d, scene := diagram.Fit(body, width, height)
	return &picture{diagram: d, scene: scene, cells: render.Cells(scene, render.Options{ASCII: ascii})}
}

func (c *pictureCache) put(key pictureKey, pic *picture) {
	if _, ok := c.entries[key]; ok {
		c.entries[key] = pic
		return
	}
	c.entries[key] = pic
	c.order = append(c.order, key)
	if len(c.order) > rememberedPictures {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
}

func build(body []string, ascii bool) *picture {
	d, scene := diagram.Draw(body, diagram.Options{})
	return &picture{diagram: d, scene: scene, cells: render.Cells(scene, render.Options{ASCII: ascii})}
}

func problems(d *graph.Diagram) []graph.Problem {
	var out []graph.Problem
	for _, problem := range d.Problems {
		if !problem.Unsupported {
			out = append(out, problem)
		}
	}
	return out
}

func describe(pic *picture) string {
	d := pic.diagram
	switch d.Kind {
	case graph.Sequence:
		if d.Sequence != nil {
			return "sequence · " + plural(len(d.Sequence.Participants), "participant")
		}
	case graph.Pie:
		if d.Pie != nil {
			return "pie · " + plural(len(d.Pie.Slices), "slice")
		}
	case graph.Unknown:
		return "not a diagram yet"
	}
	text := kindTitle(d.Kind) + " · " + countOf(len(d.Nodes), noun(d.Kind))
	if d.Kind == graph.Flowchart || d.Kind == graph.State {
		text += " " + d.Direction.String()
	}
	return text
}

func kindTitle(k graph.Kind) string {
	switch k {
	case graph.ER:
		return "ER"
	case graph.State:
		return "state"
	}
	return k.String()
}

func noun(k graph.Kind) string {
	switch k {
	case graph.Class:
		return "class"
	case graph.ER:
		return "entity"
	case graph.State:
		return "state"
	}
	return "node"
}

func countOf(n int, word string) string {
	switch {
	case n == 1:
		return "1 " + word
	case word == "class":
		return plural(n, "classe")
	case word == "entity":
		return fmtCount(n) + " entities"
	}
	return plural(n, word)
}
