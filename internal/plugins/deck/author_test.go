package deck

import (
	"mdoffice/internal/core/locale"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugins/deck/slide"
)

func TestFixSlideDirective(t *testing.T) {
	cases := []struct {
		line, want string
		ok         bool
	}{
		{"<!-- layuot: split -->", "<!-- layout: split -->", true},
		{"<!-- _bnad: top -->", "<!-- _band: top -->", true},
		{"<!-- layout: splt -->", "<!-- layout: split -->", true},
		{"  <!-- layout:   colums-3   -->", "  <!-- layout:   columns-3   -->", true},
		{"<!-- band: top diagnal accent -->", "<!-- band: top diagonal accent -->", true},
		{"<!-- _class: invert spotligt -->", "<!-- _class: invert spotlight -->", true},
		{"<!-- bg: accent gradiant -->", "", false},
		{"<!-- bg: acent paper -->", "<!-- bg: accent paper -->", true},
		{"<!-- transition: wipf -->", "<!-- transition: wipe -->", true},
		{"<!-- align: rigth -->", "<!-- align: right -->", true},
		{"<!-- layout: xyzzy -->", "", false},
		{"<!-- band: top -->", "", false},
		{"<!-- just a comment -->", "", false},
		{"<!-- paginate: nope -->", "", false},
	}
	for _, c := range cases {
		fix, ok := fixSlideDirective(c.line)
		if ok != c.ok || ok && fix.text != c.want {
			t.Errorf("fix %q = %q, %v; want %q, %v", c.line, fix.text, ok, c.want, c.ok)
			continue
		}
		if ok && slide.DirectiveProblem(fix.text) != "" {
			t.Errorf("fix %q still has a problem: %s", fix.text, slide.DirectiveProblem(fix.text))
		}
	}
}

func TestFixSlideDirectiveMatchesTheWarningSuggestion(t *testing.T) {
	for _, line := range []string{"<!-- layuot: split -->", "<!-- layout: splt -->", "<!-- _bnad: top -->", "<!-- band: diagnal -->"} {
		problem := slide.DirectiveProblem(line)
		fix, ok := fixSlideDirective(line)
		if !ok || !strings.Contains(problem, "did you mean "+fix.to+"?") {
			t.Errorf("%q warns %q but the fix offers %q", line, problem, fix.to)
		}
	}
}

func TestFixMetaLine(t *testing.T) {
	themes := []string{"rainbow-dark", "rainbow-light", "rainbow", "cyberpunk-tokyo"}
	cases := []struct {
		line, want string
		ok         bool
	}{
		{"  theme: rainbw", "  theme: rainbow", true},
		{"  theme: \"rainbw\"", "  theme: \"rainbow\"", true},
		{"  align: centr", "  align: center", true},
		{"  band: frame diagnal", "  band: frame diagonal", true},
		{"theme: rainbw", "", false},
		{"  align: sideways", "", false},
	}
	for _, c := range cases {
		fix, ok := fixMetaLine(c.line, themes)
		if ok != c.ok || ok && fix.text != c.want {
			t.Errorf("fix %q = %q, %v; want %q, %v", c.line, fix.text, ok, c.want, c.ok)
		}
	}
}

func TestDirectiveCompletionContext(t *testing.T) {
	cases := []struct {
		line  string
		col   int
		kind  authorKind
		start int
		key   string
		ok    bool
	}{
		{"<!-- ", 5, authorName, 4, "", true},
		{"<!--", 4, authorName, 4, "", true},
		{"<!-- -->", 4, authorName, 4, "", true},
		{"<!--x -->", 4, 0, 0, "", false},
		{"<!-- lay", 8, authorName, 4, "", true},
		{"<!-- a comment", 14, 0, 0, "", false},
		{"text <!-- ", 10, 0, 0, "", false},
		{"<!-- layout: ", 13, authorValue, 13, "layout", true},
		{"<!-- layout:sp", 14, authorValue, 12, "layout", true},
		{"<!-- _band: top bot -->", 19, authorValue, 16, "_band", true},
		{"<!-- layout: split ce", 21, 0, 0, "", false},
		{"<!-- layout: split --> ", 23, 0, 0, "", false},
	}
	for _, c := range cases {
		ctx, ok := slideDirectiveContext(c.line, c.col)
		if ok != c.ok || ok && (ctx.kind != c.kind || ctx.start != c.start || ctx.key != c.key) {
			t.Errorf("%q at %d = %+v, %v", c.line, c.col, ctx, ok)
		}
	}
}

func TestExampleDeckIsCleanAndCoversEverySyntax(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(exampleDeck, "\n"), "\n")
	d := slide.Parse(lines)
	meta, spans := slide.Outline(lines, locale.Locale{})
	if !meta.Deck || meta.Theme != "rainbow" || !meta.Paginate {
		t.Fatalf("front matter not read: %+v", meta)
	}
	fenced := false
	for i, line := range lines {
		t2 := strings.TrimSpace(line)
		if strings.HasPrefix(t2, "```") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if i < spans[0].First {
			if _, _, problem := slide.MetaProblem(line); problem != "" {
				t.Errorf("front matter line %d %q: %s", i+1, line, problem)
			}
			continue
		}
		if problem := slide.DirectiveProblem(line); problem != "" {
			t.Errorf("line %d %q: %s", i+1, line, problem)
		}
		if strings.HasPrefix(line, "<!--") {
			parts, ok := singleLineDirective(line)
			if !ok || !knownDirective(parts.key) {
				t.Errorf("line %d %q is not a recognised directive", i+1, line)
			}
		}
		if dashes(line) && i > 0 && strings.TrimSpace(lines[i-1]) != "" {
			t.Errorf("line %d: a slide break right under text reads as a heading underline", i+1)
		}
	}
	if len(d.Slides) != exampleSlides {
		t.Errorf("%d slides, want %d", len(d.Slides), exampleSlides)
	}
	layouts := map[string]bool{}
	callouts := map[string]bool{}
	steps, notes, footnotes, marks, pixels, tables := 0, 0, 0, 0, 0, 0
	for _, s := range d.Slides {
		layouts[s.Layout.Name()] = true
		if s.Steps > 1 {
			steps++
		}
		if s.Notes != "" {
			notes++
		}
		footnotes += len(s.Footnotes)
		for _, b := range s.Blocks {
			switch b.Kind {
			case slide.BlockQuote:
				if b.Callout != "" {
					callouts[b.Callout] = true
				}
			case slide.BlockCode:
				marks += len(b.Marks)
			case slide.BlockPixels:
				pixels++
			case slide.BlockTable:
				tables++
			}
		}
	}
	for _, name := range slide.LayoutNames() {
		if !layouts[name] {
			t.Errorf("no slide uses the %s layout", name)
		}
	}
	for _, kind := range []string{"note", "tip", "important", "warning", "caution"} {
		if !callouts[kind] {
			t.Errorf("no %s callout", kind)
		}
	}
	if steps < 1 || notes < 3 || footnotes != 1 || marks < 3 || pixels < 3 || tables != 1 {
		t.Errorf("steps %d, notes %d, footnotes %d, code mark groups %d, drawings %d, tables %d", steps, notes, footnotes, marks, pixels, tables)
	}
	for _, want := range []string{"_bg: gradient", "_bg: flag", "bg: accent paper", "band: top", "_band: bottom", "_band: frame", "_band: left", "_band: right", "_band: side", "_band: diagonal", "_band: banner", "_class: invert", "_class: spotlight", "_build: items", "<!-- pause -->", "header:", "footer:", "paginate:", "🌈", "_transition: hack", "_transition: glitch", "_transition: matrix", "_transition: dissolve 900ms ease-in-out", "_build: items fade", "```mermaid", "](team-photo.png)", "Slide Element…", "Deck Style…"} {
		if !strings.Contains(exampleDeck, want) {
			t.Errorf("the example deck does not show %q", want)
		}
	}
}

const exampleSlides = 32

func TestExpandSnippetFindsPlaceholdersInOrder(t *testing.T) {
	lines, marks := expandSnippet("```${go} {${2|3}}\nplain\n> ${a} and ${b}")
	if strings.Join(lines, "\n") != "```go {2|3}\nplain\n> a and b" {
		t.Fatalf("lines %q", lines)
	}
	want := []snippetMark{{0, 3, 5}, {0, 7, 10}, {2, 2, 3}, {2, 8, 9}}
	if len(marks) != len(want) {
		t.Fatalf("marks %+v", marks)
	}
	for i := range want {
		if marks[i] != want[i] {
			t.Fatalf("mark %d = %+v, want %+v", i, marks[i], want[i])
		}
	}
}

func snippetSession(text string, first int) *placeholders {
	lines, marks := expandSnippet(text)
	s := &placeholders{first: first, lines: lines}
	for _, m := range marks {
		s.marks = append(s.marks, buffer.Range{Start: buffer.Pos{Line: m.line, Col: m.start}, End: buffer.Pos{Line: m.line, Col: m.end}})
	}
	return s
}

func TestPlaceholdersFollowTypingNewlinesAndEditsAbove(t *testing.T) {
	s := snippetSession("> ${quote} by ${name}\n— ${who}", 10)
	doc := map[int]string{10: "> Hello there by name", 11: "— who"}
	line := func(i int) string { return doc[i] }
	if !s.edited(buffer.Change{FirstLine: 10, OldLastLine: 10, NewLastLine: 10}, line) {
		t.Fatal("typing over the first placeholder ended the session")
	}
	if got := s.marks[0]; got.Start.Col != 2 || got.End.Col != 13 {
		t.Fatalf("first mark %+v", got)
	}
	if got := s.marks[1]; got.Start.Col != 17 || got.End.Col != 21 {
		t.Fatalf("second mark did not shift: %+v", got)
	}
	doc = map[int]string{10: "> Hello", 11: "there by name", 12: "— who"}
	if !s.edited(buffer.Change{FirstLine: 10, OldLastLine: 10, NewLastLine: 11}, line) {
		t.Fatal("a newline inside the placeholder ended the session")
	}
	if got := s.mark(0); got.Start != (buffer.Pos{Line: 10, Col: 2}) || got.End != (buffer.Pos{Line: 11, Col: 5}) {
		t.Fatalf("first mark after newline %+v", got)
	}
	if got := s.mark(2); got.Start.Line != 12 || got.Start.Col != len("— ") {
		t.Fatalf("third mark after newline %+v", got)
	}
	if !s.edited(buffer.Change{FirstLine: 2, OldLastLine: 2, NewLastLine: 4}, line) || s.mark(2).Start.Line != 14 {
		t.Fatalf("an edit above did not move the session: %+v", s.mark(2))
	}
	if !s.edited(buffer.Change{FirstLine: 30, OldLastLine: 30, NewLastLine: 30}, line) {
		t.Fatal("an edit below ended the session")
	}
	if s.edited(buffer.Change{FirstLine: 11, OldLastLine: 13, NewLastLine: 12}, line) {
		t.Fatal("an edit reaching outside the snippet kept the session")
	}
}

func TestPlaceElementKeepsBlankLinesAndDirectivesTidy(t *testing.T) {
	body := []string{"", "## Two", "", "- a", "- b", ""}
	pl := placeElement(body, 3, true, []string{"layout: split", "_band: top"}, "> ${quote}", false)
	want := []string{"<!-- layout: split -->", "<!-- _band: top -->", "", "## Two", "", "- a", "- b", "", "> quote", ""}
	if strings.Join(pl.body, "\n") != strings.Join(want, "\n") {
		t.Fatalf("body %q", pl.body)
	}
	if pl.textFirst != 8 || pl.textLines != 1 || pl.marks[0] != (snippetMark{0, 2, 7}) {
		t.Fatalf("placement %+v", pl)
	}
	pl = placeElement([]string{"<!-- layout: grid -->", "## Two", "text"}, 2, true, []string{"layout: number"}, "# ${42%}", true)
	want = []string{"<!-- layout: number -->", "", "# 42%", "", "## Two", "text"}
	if strings.Join(pl.body, "\n") != strings.Join(want, "\n") {
		t.Fatalf("lead body %q", pl.body)
	}
	pl = placeElement([]string{"## Last", "```go", "", "x", "```"}, 2, false, nil, "${tip}", false)
	if pl.textFirst != 6 || pl.body[5] != "" || len(pl.body) != 7 {
		t.Fatalf("a fence with a blank line was split: %q", pl.body)
	}
}

func TestDeckMetaEditCreatesAndUpdatesTheDeckBlock(t *testing.T) {
	values := []metaValue{{"theme", "rainbow"}, {"style", ""}, {"band", "frame"}}
	apply := func(lines []string) string {
		e := deckMetaEdit(lines, values)
		out := append(append(append([]string{}, lines[:e.First]...), e.Lines...), lines[e.Last+1:]...)
		return strings.Join(out, "\n")
	}
	cases := []struct{ in, want string }{
		{"# Talk\n\n---\n\n## Two", "---\ndeck:\n  theme: rainbow\n  band: frame\n---\n# Talk\n\n---\n\n## Two"},
		{"---\ntitle: Talk\n---\n# One", "---\ntitle: Talk\ndeck:\n  theme: rainbow\n  band: frame\n---\n# One"},
		{"---\ndeck:\n    theme: paper\n    style: zerocool\n    footer: x\ntitle: T\n---\n# One", "---\ndeck:\n    theme: rainbow\n    footer: x\n    band: frame\ntitle: T\n---\n# One"},
	}
	for _, c := range cases {
		if got := apply(strings.Split(c.in, "\n")); got != c.want {
			t.Errorf("%q\ngot  %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestTransitionQueryKeepsTimingOnEveryMatch(t *testing.T) {
	items := transitionItems("fa 800ms ease-in", "")
	if len(items) == 0 || items[0].Label != "fade 800ms ease-in" || items[0].Hint != "800ms ease-in" {
		t.Fatalf("items %+v", items)
	}
	items = transitionItems("1.2s", "")
	if len(items) != len(slide.TransitionNames()) || items[0].Data != "wipe 1.2s" {
		t.Fatalf("a bare duration should apply to every transition: %+v", items[0])
	}
	items = transitionItems("zoom 12parsecs", "")
	if len(items) == 0 || items[0].Label != "zoom" || !strings.Contains(items[0].Detail, "not a duration") {
		t.Fatalf("a bad duration should be explained: %+v", items)
	}
}

func TestValueChoicesFollowWhatIsTyped(t *testing.T) {
	if got := valueChoices("_transition", "fade 800ms"); slices.Contains(got, "500ms") || !slices.Contains(got, "ease-out") {
		t.Fatalf("after a duration only easings remain: %v", got)
	}
	if got := valueChoices("build", "items fade"); slices.Contains(got, "fade") || !slices.Contains(got, "slide") {
		t.Fatalf("build effects %v", got)
	}
	if got := valueChoices("_transition", ""); !slices.Contains(got, "hack") {
		t.Fatalf("transition names %v", got)
	}
}

func TestFencedLinesFollowCommonMark(t *testing.T) {
	cases := []struct {
		name string
		body []string
		want []bool
	}{
		{"deep indent is text", []string{"    ```", "x"}, []bool{false, false}},
		{"short closer stays inside", []string{"````", "```", "x", "````", "y"}, []bool{true, true, true, true, false}},
		{"other marker stays inside", []string{"~~~", "```", "x", "~~~", "y"}, []bool{true, true, true, true, false}},
		{"tab indented closer stays inside", []string{"```", "\t```", "x", "```", "y"}, []bool{true, true, true, true, false}},
		{"closer with info stays inside", []string{"```", "``` go", "```", "y"}, []bool{true, true, true, false}},
	}
	for _, c := range cases {
		if got := fencedLines(c.body); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
