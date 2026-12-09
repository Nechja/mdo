package links

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type linkTag struct {
	link   mdlink.Link
	target vault.Resolution
}

func (t linkTag) broken() bool {
	return !t.link.External && !t.target.Resolved && !t.target.Asset && t.link.Target != ""
}

type hashTag struct {
	tag mdlink.Tag
}

type lineCache struct {
	docID      int
	version    uint64
	generation int
	lines      map[int]plugin.LineDecorations
}

var plainSpan = draw.Style{}

func (p *Plugin) registerDecorations() {
	p.h.AddDecorator(p.decorate)
}

func proseLine(d plugin.Document, line int) bool {
	md := d.Markdown()
	if md.StartState(line).Mode() != markdown.ModeNormal {
		return false
	}
	switch md.Info(line).Block {
	case markdown.BlockFence, markdown.BlockCode, markdown.BlockFrontMatter, markdown.BlockMath, markdown.BlockHTML:
		return false
	}
	return true
}

func scanLine(d plugin.Document, line int) (links []mdlink.Link, tags []mdlink.Tag) {
	b := d.Buffer()
	if line < 0 || line >= b.LineCount() || !proseLine(d, line) {
		return nil, nil
	}
	var parsed mdlink.Doc
	mdlink.ParseLine(&parsed, b.Line(line), line, mdlink.State{})
	return parsed.Links, parsed.Tags
}

type refCache struct {
	docID   int
	version uint64
	known   bool
	defs    map[string]mdlink.RefDef
}

func (p *Plugin) refDefs(d plugin.Document) map[string]mdlink.RefDef {
	cache := &p.refs
	b := d.Buffer()
	if cache.known && cache.docID == d.ID() && cache.version == b.Version() {
		return cache.defs
	}
	defs := map[string]mdlink.RefDef{}
	for line := 0; line < b.LineCount(); line++ {
		text := b.Line(line)
		if !strings.Contains(text, "]:") {
			continue
		}
		label, def, ok := mdlink.RefDefinition(text)
		if _, defined := defs[label]; !ok || defined || !proseLine(d, line) {
			continue
		}
		def.Line = line
		defs[label] = def
	}
	*cache = refCache{docID: d.ID(), version: b.Version(), known: true, defs: defs}
	return defs
}

func (p *Plugin) withReferences(d plugin.Document, links []mdlink.Link) []mdlink.Link {
	kept := links[:0]
	for _, link := range links {
		if link.Ref != "" {
			def, ok := p.refDefs(d)[link.Ref]
			if !ok {
				continue
			}
			mdlink.ResolveRef(&link, def)
		}
		kept = append(kept, link)
	}
	return kept
}

func (p *Plugin) resolveLink(d plugin.Document, link mdlink.Link) linkTag {
	return linkTag{link: link, target: p.h.Vault().ResolveLink(p.sourcePath(d), link)}
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	cache := &p.lines
	version := d.Buffer().Version()
	if cache.lines == nil || cache.docID != d.ID() || cache.version != version || cache.generation != p.sync.generation {
		*cache = lineCache{docID: d.ID(), version: version, generation: p.sync.generation, lines: map[int]plugin.LineDecorations{}}
	}
	if known, ok := cache.lines[line]; ok {
		return known
	}
	out := p.lineDecorations(d, line)
	cache.lines[line] = out
	return out
}

func (p *Plugin) lineDecorations(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	links, tags := scanLine(d, line)
	for _, link := range p.withReferences(d, links) {
		out.Spans = append(out.Spans, p.linkSpans(d, link)...)
	}
	for _, tag := range tags {
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: tag.Start, End: tag.End, Role: theme.MDTag, Tag: hashTag{tag: tag}})
	}
	return out
}

func (p *Plugin) linkSpans(d plugin.Document, link mdlink.Link) []plugin.SpanDecoration {
	tag := p.resolveLink(d, link)
	spans := []plugin.SpanDecoration{{Start: link.Start, End: link.End, Style: &plainSpan, Tag: tag, Priority: -1}}
	start, end := link.TargetStart, link.TargetEnd
	if link.Kind == mdlink.Wiki {
		start, end = wikiBody(link)
	}
	if end <= start {
		return spans
	}
	switch {
	case tag.broken():
		spans = append(spans, plugin.SpanDecoration{Start: start, End: end, Role: theme.MDWikilinkBroken})
	case tag.target.Resolved && link.Kind != mdlink.Wiki:
		spans = append(spans, plugin.SpanDecoration{Start: start, End: end, Role: theme.MDWikilink})
	}
	if from, to, ok := missingAnchor(d, tag); ok {
		spans = append(spans, plugin.SpanDecoration{Start: from, End: to, Role: theme.MDWikilinkBroken})
	}
	return spans
}

func missingAnchor(d plugin.Document, tag linkTag) (start, end int, ok bool) {
	link := tag.link
	if !tag.target.Resolved || !tag.target.AnchorMissing || link.Target == "" {
		return 0, 0, false
	}
	line := d.Buffer().Line(link.Line)
	if link.End > len(line) || link.TargetEnd >= link.End {
		return 0, 0, false
	}
	hash := strings.IndexByte(line[link.TargetEnd:link.End], '#')
	if hash < 0 {
		return 0, 0, false
	}
	start = link.TargetEnd + hash
	end = start + strings.IndexAny(line[start:link.End], "|])")
	return start, end, end > start
}

func wikiBody(link mdlink.Link) (start, end int) {
	start = link.Start + 2
	if link.Embed {
		start++
	}
	return start, link.End - 2
}

func (p *Plugin) linkAt(d plugin.Document, pos buffer.Pos) (linkTag, bool) {
	links, _ := scanLine(d, pos.Line)
	for _, link := range p.withReferences(d, links) {
		if link.Start <= pos.Col && pos.Col <= link.End {
			return p.resolveLink(d, link), true
		}
	}
	return linkTag{}, false
}

func tagAt(d plugin.Document, pos buffer.Pos) (mdlink.Tag, bool) {
	_, tags := scanLine(d, pos.Line)
	for _, tag := range tags {
		if tag.Start <= pos.Col && pos.Col <= tag.End {
			return tag, true
		}
	}
	return mdlink.Tag{}, false
}

func linkTagIn(tags []any) (linkTag, bool) {
	for _, tag := range tags {
		if link, ok := tag.(linkTag); ok {
			return link, true
		}
	}
	return linkTag{}, false
}

func hashTagIn(tags []any) (hashTag, bool) {
	for _, tag := range tags {
		if found, ok := tag.(hashTag); ok {
			return found, true
		}
	}
	return hashTag{}, false
}

func linkRange(link mdlink.Link) buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: link.Line, Col: link.Start}, End: buffer.Pos{Line: link.Line, Col: link.End}}
}
