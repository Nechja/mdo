package merge

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/markdown"
)

func bothSentences(t *testing.T, doc []string, line int, path string) Result {
	t.Helper()
	mine, theirs := slices.Clone(doc), slices.Clone(doc)
	mine[line] = strings.Replace(doc[line], "X", "First mine. Second line.", 1)
	theirs[line] = strings.Replace(doc[line], "X", "First line. Second theirs.", 1)
	doc[line] = strings.Replace(doc[line], "X", "First line. Second line.", 1)
	return Three(doc, mine, theirs, ProseLanguage(markdown.DetectLanguage(path, doc[0]), path))
}

func TestUJProseMaskComesFromTheMarkdownBlocks(t *testing.T) {
	for name, tc := range map[string]struct {
		doc  []string
		line int
	}{
		"inside a four-backtick fence": {[]string{"# Notes", "", "````md", "```", "X", "```", "````", "", "End."}, 4},
		"after an inner fence":         {[]string{"# Notes", "", "````md", "```go", "x := 1", "```", "X", "````"}, 6},
		"tilde fence":                  {[]string{"# Notes", "", "~~~~", "~~~", "X", "~~~~"}, 4},
		"indented code":                {[]string{"# Notes", "", "    X", "", "End."}, 2},
		"html block":                   {[]string{"# Notes", "", "<div>", "X", "</div>", "", "End."}, 3},
		"front matter":                 {[]string{"---", "X", "---", "", "Body."}, 1},
		"table without outer pipes":    {[]string{"# Notes", "", "a | b", "--|--", "X", "", "End."}, 4},
		"display math":                 {[]string{"# Notes", "", "$$", "X", "$$"}, 3},
	} {
		if r := bothSentences(t, tc.doc, tc.line, "notes.md"); r.Conflicts != 1 {
			t.Errorf("%s: merged by sentence: %q", name, r.Mine)
		}
	}
	for name, tc := range map[string]struct {
		doc  []string
		line int
	}{
		"after a closed four-backtick fence": {[]string{"# Notes", "", "````", "```", "````", "", "X"}, 6},
		"list item":                          {[]string{"# Notes", "", "- X"}, 2},
		"paragraph after front matter":       {[]string{"---", "a: b", "---", "", "X"}, 4},
	} {
		r := bothSentences(t, tc.doc, tc.line, "notes.md")
		if r.Conflicts != 0 || r.Mine[tc.line] != "First mine. Second theirs." && r.Mine[tc.line] != "- First mine. Second theirs." {
			t.Errorf("%s: prose not merged: %+v", name, r)
		}
	}
}
