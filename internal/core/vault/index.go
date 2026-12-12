package vault

import (
	"slices"

	"mdoffice/internal/core/mdlink"
)

type linkIndex struct {
	byPath  map[string]*note
	byName  map[string][]*note
	byAlias map[string][]*note
	back    map[*note][]*note
}

func newLinkIndex() linkIndex {
	return linkIndex{
		byPath:  map[string]*note{},
		byName:  map[string][]*note{},
		byAlias: map[string][]*note{},
		back:    map[*note][]*note{},
	}
}

func (ix *linkIndex) unlink(n *note) {
	for _, t := range n.out {
		if t != nil && t != n {
			if i := slices.Index(ix.back[t], n); i >= 0 {
				ix.back[t] = slices.Delete(ix.back[t], i, i+1)
			}
		}
	}
}

func (ix *linkIndex) link(n *note, resolve func(from *note, kind mdlink.Kind, target string, external bool) (*note, bool)) {
	n.out = make([]*note, len(n.links))
	for i, l := range n.links {
		t, _ := resolve(n, l.kind, l.target, l.external)
		n.out[i] = t
		if t != nil && t != n {
			if srcs := ix.back[t]; len(srcs) == 0 || srcs[len(srcs)-1] != n {
				ix.back[t] = append(srcs, n)
			}
		}
	}
}

func (ix *linkIndex) rebuild(notes map[string]*note, resolve func(from *note, kind mdlink.Kind, target string, external bool) (*note, bool)) {
	ix.byPath = make(map[string]*note, len(notes))
	ix.byName = make(map[string][]*note, len(notes))
	ix.byAlias = map[string][]*note{}
	for _, n := range notes {
		if cur := ix.byPath[n.rel]; cur == nil || n.path < cur.path {
			ix.byPath[n.rel] = n
		}
		ix.byName[n.base] = append(ix.byName[n.base], n)
		for _, a := range n.aliases {
			if !slices.Contains(ix.byAlias[a], n) {
				ix.byAlias[a] = append(ix.byAlias[a], n)
			}
		}
	}
	ix.back = make(map[*note][]*note, len(notes))
	for _, n := range notes {
		ix.link(n, resolve)
	}
}
