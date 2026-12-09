package markdown

import "strings"

func fenceOf(s State, lang string) bool {
	return s.Mode() == ModeFence && strings.EqualFold(s.Lang(), lang)
}

func (c *Cache) InsideFence(line int, lang string) bool {
	if start := c.StartState(line); start.Mode() == ModeFence {
		return fenceOf(start, lang)
	}
	return fenceOf(c.EndState(line), lang)
}

func (c *Cache) FenceExtent(line, lineCount, limit int) (start, end int) {
	start, end = line, line
	for start > 0 && c.StartState(start).Mode() == ModeFence && line-start < limit {
		start--
	}
	last := lineCount - 1
	for end < last && c.StartState(end+1).Mode() == ModeFence && end-line < limit {
		end++
	}
	return start, end
}
