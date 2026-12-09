package markdown

import (
	"sort"
	"strings"
)

type Slide struct {
	First, Last int

	Title string
}

func isSlideSeparator(line string) bool {
	t := trimBlankRight(line)
	return len(t) >= 3 && strings.Trim(t, "-") == ""
}

func Slides(src Source) []Slide {
	n := src.Len()
	var slides []Slide
	cur := Slide{}
	var st State
	for i := 0; i < n; i++ {
		line := src.Line(i)
		if st.mode == ModeFence {

			if _, class := fenceSplit(line, st); class == fenceContent {
				continue
			}
		}
		next := ""
		if i+1 < n {
			next = src.Line(i + 1)
		}
		spans, out, info := TokenizeLine(line, next, st)
		st = out
		switch {
		case info.Block == BlockFrontMatter:
			cur.First = i + 1
		case info.Block == BlockRule && info.Quote == 0 && isSlideSeparator(line):
			cur.Last = i - 1
			slides = append(slides, cur)
			cur = Slide{First: i + 1}
		case info.Block == BlockHeading && cur.Title == "":
			cur.Title = strings.TrimSpace(PlainText(line, spans))
		}
	}
	cur.Last = n - 1
	return append(slides, cur)
}

func SlideAt(slides []Slide, line int) int {
	i := sort.Search(len(slides), func(i int) bool { return slides[i].First > line })
	return max(i-1, 0)
}
