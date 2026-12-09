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

func (p *Plugin) previewFor(doc, start int, body []string, width, height int) (preview, bool) {
	ascii := p.ascii()
	hash := bodyHash(body)
	fullKey, fitKey := pictureKey{hash, ascii, 0, 0}, pictureKey{hash, ascii, width, height}
	full, haveFull := p.pictures.lookup(fullKey)
	fitted, haveFit := p.pictures.lookup(fitKey)
	stale := staleKey{doc, start, width > 0 || height > 0}
	if haveFull && haveFit {
		p.stale[stale] = preview{full, fitted}
		return preview{full, fitted}, true
	}
	if diagram.Cheap(body) {
		full, fitted = p.pictures.get(body, ascii), p.pictures.fitted(body, ascii, width, height)
		p.stale[stale] = preview{full, fitted}
		return preview{full, fitted}, true
	}
	if !p.pending[fitKey] {
		p.pending[fitKey] = true
		lines := append([]string(nil), body...)
		p.h.Go(func() any {
			return preview{build(lines, ascii), buildFitted(lines, ascii, width, height)}
		}, func(result any) {
			delete(p.pending, fitKey)
			done := result.(preview)
			p.pictures.put(fullKey, done.full)
			p.pictures.put(fitKey, done.fitted)
			p.decor = map[int]*decorCache{}
			p.h.Redraw()
		})
	}
	last, ok := p.stale[stale]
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
