package diagrams

import (
	"hash/fnv"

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

func (c *pictureCache) fitted(body []string, ascii bool, width, height int) *picture {
	key := pictureKey{bodyHash(body), ascii, width, height}
	if pic, ok := c.entries[key]; ok {
		return pic
	}
	pic := build(body, ascii)
	if width > 0 || height > 0 {
		d, scene := diagram.Fit(body, width, height)
		pic = &picture{diagram: d, scene: scene, cells: render.Cells(scene, render.Options{ASCII: ascii})}
	}
	c.entries[key] = pic
	c.order = append(c.order, key)
	if len(c.order) > rememberedPictures {
		delete(c.entries, c.order[0])
		c.order = c.order[1:]
	}
	return pic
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
