package links

import (
	"strings"

	"mdoffice/internal/core/vault"
)

const (
	graphNearLimit = 40
	graphFarLimit  = 5
)

type graphSide int

const (
	sideIncoming graphSide = -1
	sideCentre   graphSide = 0
	sideOutgoing graphSide = 1
)

type graphNode struct {
	path     string
	title    string
	broken   bool
	more     int
	side     graphSide
	depth    int
	parent   *graphNode
	children []*graphNode
	row      int
}

func (n *graphNode) selectable() bool { return n.more == 0 }

func (n *graphNode) column() int { return int(n.side) * n.depth }

type graphModel struct {
	centre   *graphNode
	incoming []*graphNode
	outgoing []*graphNode
	nodes    []*graphNode
	rows     int
	linkedBy int
	linksTo  int
}

type neighbour struct {
	path   string
	title  string
	broken bool
}

func sourcesOf(v *vault.Vault, file string) []neighbour {
	var out []neighbour
	seen := map[string]bool{file: true}
	for _, link := range v.Backlinks(file) {
		if !seen[link.Source] {
			seen[link.Source] = true
			out = append(out, neighbour{path: link.Source, title: link.SourceTitle})
		}
	}
	return out
}

func targetsOf(v *vault.Vault, file string) []neighbour {
	var out []neighbour
	seen := map[string]bool{file: true}
	for _, link := range v.Outgoing(file) {
		switch {
		case link.Target.Resolved && !seen[link.Target.Path]:
			seen[link.Target.Path] = true
			info, _ := v.Note(link.Target.Path)
			out = append(out, neighbour{path: link.Target.Path, title: info.Title})
		case !link.Target.Resolved && link.Target.CreatePath != "" && !seen[strings.ToLower(link.Target.CreatePath)]:
			seen[strings.ToLower(link.Target.CreatePath)] = true
			out = append(out, neighbour{path: link.Target.CreatePath, title: strings.TrimSuffix(link.Link.Target, ".md"), broken: true})
		}
	}
	return out
}

func neighboursOf(v *vault.Vault, file string, side graphSide) []neighbour {
	if side == sideIncoming {
		return sourcesOf(v, file)
	}
	return targetsOf(v, file)
}

func attach(parent *graphNode, found []neighbour, limit int, skip map[string]bool) int {
	total := 0
	for _, nb := range found {
		if skip[nb.path] {
			continue
		}
		total++
		if total > limit {
			continue
		}
		parent.children = append(parent.children, &graphNode{
			path: nb.path, title: nb.title, broken: nb.broken,
			side: parent.side, depth: parent.depth + 1, parent: parent,
		})
	}
	if hidden := total - limit; hidden > 0 {
		parent.children = append(parent.children, &graphNode{more: hidden, side: parent.side, depth: parent.depth + 1, parent: parent})
	}
	return total
}

func growSide(v *vault.Vault, centre *graphNode, side graphSide, depth int) (near []*graphNode, total int) {
	root := &graphNode{path: centre.path, side: side}
	total = attach(root, neighboursOf(v, centre.path, side), graphNearLimit, nil)
	for _, n := range root.children {
		n.parent = centre
		if depth >= 2 && n.selectable() && !n.broken {
			attach(n, neighboursOf(v, n.path, side), graphFarLimit, map[string]bool{centre.path: true})
		}
	}
	return root.children, total
}

func buildGraph(v *vault.Vault, file string, depth int) *graphModel {
	info, ok := v.Note(file)
	if !ok {
		return nil
	}
	g := &graphModel{centre: &graphNode{path: file, title: info.Title}}
	g.incoming, g.linkedBy = growSide(v, g.centre, sideIncoming, depth)
	g.outgoing, g.linksTo = growSide(v, g.centre, sideOutgoing, depth)
	g.layout()
	return g
}

func blockRows(near []*graphNode) int {
	rows := 0
	for _, n := range near {
		rows += max(1, len(n.children))
	}
	return rows
}

func placeSide(near []*graphNode, top int) {
	row := top
	for _, n := range near {
		n.row = row
		for i, child := range n.children {
			child.row = row + i
		}
		row += max(1, len(n.children))
	}
}

func (g *graphModel) layout() {
	in, out := blockRows(g.incoming), blockRows(g.outgoing)
	g.rows = max(in, out, 1)
	g.centre.row = (g.rows - 1) / 2
	placeSide(g.incoming, (g.rows-in)/2)
	placeSide(g.outgoing, (g.rows-out)/2)
	g.nodes = []*graphNode{g.centre}
	for _, side := range [][]*graphNode{g.incoming, g.outgoing} {
		for _, n := range side {
			g.nodes = append(g.nodes, n)
			g.nodes = append(g.nodes, n.children...)
		}
	}
}

func (g *graphModel) find(file string, side graphSide, depth int) *graphNode {
	var fallback *graphNode
	for _, n := range g.nodes {
		if n.path != file || !n.selectable() {
			continue
		}
		if n.side == side && n.depth == depth {
			return n
		}
		if fallback == nil {
			fallback = n
		}
	}
	return fallback
}

func (g *graphModel) inColumn(column int) []*graphNode {
	var out []*graphNode
	for _, n := range g.nodes {
		if n.column() == column && n.selectable() {
			out = append(out, n)
		}
	}
	return out
}

func nearestRow(nodes []*graphNode, row int) *graphNode {
	var best *graphNode
	for _, n := range nodes {
		if best == nil || abs(n.row-row) < abs(best.row-row) {
			best = n
		}
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (g *graphModel) vertical(from *graphNode, step int) *graphNode {
	var best *graphNode
	for _, n := range g.inColumn(from.column()) {
		if (n.row-from.row)*step <= 0 {
			continue
		}
		if best == nil || abs(n.row-from.row) < abs(best.row-from.row) {
			best = n
		}
	}
	if best == nil {
		return from
	}
	return best
}

func (g *graphModel) horizontal(from *graphNode, step int) *graphNode {
	towardCentre := int(from.side)*step < 0
	switch {
	case from.side != sideCentre && towardCentre:
		return from.parent
	case from.side != sideCentre:
		for _, child := range from.children {
			if child.selectable() {
				return child
			}
		}
		return from
	}
	if next := nearestRow(g.inColumn(step), from.row); next != nil {
		return next
	}
	return from
}

func (g *graphModel) sharedTitle(n *graphNode) bool {
	for _, other := range g.nodes {
		if other.title == n.title && other.path != n.path && other.selectable() {
			return true
		}
	}
	return false
}
