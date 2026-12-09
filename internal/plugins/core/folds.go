package core

import (
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

type headingFolds struct {
	version uint64
	ranges  []plugin.FoldRange
}

func (p *Plugin) registerFolds() {
	cache := map[int]headingFolds{}
	p.h.AddFoldProvider(func(d plugin.Document) []plugin.FoldRange {
		md := d.Markdown()
		if md == nil || !md.IsMarkdown() {
			return nil
		}
		version := d.Buffer().Version()
		if c, ok := cache[d.ID()]; ok && c.version == version {
			return c.ranges
		}
		ranges := HeadingFolds(md, d.Buffer().LineCount())
		cache[d.ID()] = headingFolds{version: version, ranges: ranges}
		return ranges
	})
}

func HeadingFolds(md *markdown.Cache, lines int) []plugin.FoldRange {
	type open struct{ line, level int }
	var stack []open
	var out []plugin.FoldRange
	close := func(level, before int) {
		for len(stack) > 0 && stack[len(stack)-1].level >= level {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			end := before
			for end > top.line && md.Info(end).Block == markdown.BlockBlank {
				end--
			}
			if end > top.line {
				out = append(out, plugin.FoldRange{Start: top.line, End: end})
			}
		}
	}
	for i := 0; i < lines; i++ {
		info := md.Info(i)
		if info.Block != markdown.BlockHeading || info.Level == 0 {
			continue
		}
		close(int(info.Level), i-1)
		stack = append(stack, open{i, int(info.Level)})
	}
	close(0, lines-1)
	return out
}
