package pixels

import (
	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/plugin"
)

type foldCache struct {
	version uint64
	ranges  []plugin.FoldRange
}

func (p *Plugin) foldProvider() plugin.FoldProvider {
	cache := map[int]foldCache{}
	return func(d plugin.Document) []plugin.FoldRange {
		md := d.Markdown()
		if !p.decorations || !p.h.Options().Bool(optionFoldSource, true) || md == nil || !md.IsMarkdown() {
			return nil
		}
		version := d.Buffer().Version()
		c, ok := cache[d.ID()]
		if !ok || c.version != version {
			c = foldCache{version: version}
			for _, b := range md.FencedBlocks(version, px.BlockLanguage) {
				if b.Closed && b.End-1 > b.Start {
					c.ranges = append(c.ranges, plugin.FoldRange{Start: b.Start, End: b.End - 1})
				}
			}
			cache[d.ID()] = c
		}
		out := make([]plugin.FoldRange, len(c.ranges))
		for i, f := range c.ranges {
			f.Folded = len(p.decorate(d, f.End+1).Blocks) > 0
			out[i] = f
		}
		return out
	}
}
