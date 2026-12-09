package export

import (
	"path"
	"strings"
)

func (p *parser) enterSource(file string) (node, bool) {
	p.source = file
	if p.opts.Within == nil || file == "" || p.sources[file] != nil {
		return node{}, false
	}
	id := p.uniqueID("note-" + slug(strings.TrimSuffix(path.Base(file), path.Ext(file))))
	p.sources[file] = &sourceAnchors{id: id}
	return node{kind: nodeAnchor, id: id}, true
}

func (p *parser) linkSources(doc *document) {
	if p.opts.Within == nil {
		return
	}
	visit := func(s *span) {
		if (s.kind == spanWiki || s.kind == spanLink) && s.note != "" {
			s.href = p.sourceHref(s.note, s.anchor)
		}
	}
	walkSpans(doc.blocks, visit)
	for i := range doc.footnotes {
		walkSpans(doc.footnotes[i].blocks, visit)
	}
}

func (p *parser) sourceHref(note, heading string) string {
	anchors := p.sources[note]
	if anchors == nil {
		return "#"
	}
	if heading == "" {
		return "#" + anchors.id
	}
	if i := strings.LastIndexByte(heading, '#'); i >= 0 {
		heading = strings.TrimSpace(heading[i+1:])
	}
	want := slug(heading)
	matches := []func(h tocEntry) bool{
		func(h tocEntry) bool { return strings.EqualFold(h.text, heading) },
		func(h tocEntry) bool { return slug(h.text) == heading },
		func(h tocEntry) bool { return slug(h.text) == want },
	}
	for _, match := range matches {
		for _, h := range anchors.headings {
			if match(h) {
				return "#" + h.id
			}
		}
	}
	return "#" + anchors.id
}

func walkSpans(nodes []node, visit func(*span)) {
	for i := range nodes {
		n := &nodes[i]
		eachSpan(n.text, visit)
		walkSpans(n.children, visit)
		for j := range n.items {
			walkSpans(n.items[j].blocks, visit)
		}
		if n.table == nil {
			continue
		}
		for j := range n.table.head {
			eachSpan(n.table.head[j].text, visit)
		}
		for _, row := range n.table.rows {
			for j := range row {
				eachSpan(row[j].text, visit)
			}
		}
	}
}

func eachSpan(spans []span, visit func(*span)) {
	for i := range spans {
		visit(&spans[i])
		eachSpan(spans[i].children, visit)
	}
}
