package deck

import (
	"strings"
	"testing"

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
	meta, spans := slide.Outline(lines)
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
	for _, want := range []string{"_bg: gradient", "_bg: flag", "bg: accent paper", "band: top", "_band: bottom", "_band: frame", "_band: left", "_band: right", "_band: side", "_band: diagonal", "_band: banner", "_class: invert", "_class: spotlight", "_build: items", "<!-- pause -->", "header:", "footer:", "paginate:", "🌈"} {
		if !strings.Contains(exampleDeck, want) {
			t.Errorf("the example deck does not show %q", want)
		}
	}
}

const exampleSlides = 22
