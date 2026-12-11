package mdedit

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/sheet"
)

func bufferOf(text string) *buffer.Buffer {
	return buffer.NewFromBytes([]byte(text), buffer.Options{TabWidth: 4, IndentWidth: 4})
}

func applied(t *testing.T, text string, change func(dr *draft)) string {
	t.Helper()
	b := bufferOf(text)
	dr := newDraft(b)
	change(dr)
	virtual := make([]string, dr.Len())
	for i := range virtual {
		virtual[i] = dr.Line(i)
	}
	if e, ok := dr.edit(); ok {
		if err := b.ApplyEdits([]buffer.Edit{e}); err != nil {
			t.Fatalf("applying the draft edit: %v", err)
		}
	}
	if got := b.Text(); got != strings.Join(virtual, "\n") {
		t.Fatalf("the edit produced %q but the draft reads %q", got, strings.Join(virtual, "\n"))
	}
	return b.Text()
}

func TestDraftEditIsMinimalAndMatchesTheDraft(t *testing.T) {
	text := "a\nb\nc\nd"
	cases := []struct {
		name   string
		change func(dr *draft)
		want   string
		edit   buffer.Edit
	}{
		{"set one line", func(dr *draft) { dr.cover(0, 3); dr.set(2, "C") }, "a\nb\nC\nd",
			buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: 2}, End: buffer.Pos{Line: 2, Col: 1}}, Text: "C"}},
		{"insert in the middle", func(dr *draft) { dr.insert(1, "x", "y") }, "a\nx\ny\nb\nc\nd",
			buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: 1}, End: buffer.Pos{Line: 1}}, Text: "x\ny\n"}},
		{"append at the end", func(dr *draft) { dr.insert(4, "e") }, "a\nb\nc\nd\ne",
			buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: 3, Col: 1}, End: buffer.Pos{Line: 3, Col: 1}}, Text: "\ne"}},
		{"remove the last line", func(dr *draft) { dr.remove(3, 3) }, "a\nb\nc",
			buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: 2, Col: 1}, End: buffer.Pos{Line: 3, Col: 1}}}},
		{"remove from the middle", func(dr *draft) { dr.remove(1, 2) }, "a\nd",
			buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: 1}, End: buffer.Pos{Line: 3}}}},
		{"swap two lines", func(dr *draft) { line := dr.Line(1); dr.remove(1, 1); dr.insert(2, line) }, "a\nc\nb\nd",
			buffer.Edit{Range: buffer.Range{Start: buffer.Pos{Line: 1}, End: buffer.Pos{Line: 2, Col: 1}}, Text: "c\nb"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := applied(t, text, c.change); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
			dr := newDraft(bufferOf(text))
			c.change(dr)
			if e, _ := dr.edit(); e != c.edit {
				t.Fatalf("edit = %+v, want %+v", e, c.edit)
			}
		})
	}
	dr := newDraft(bufferOf(text))
	dr.cover(0, 3)
	dr.set(1, "b")
	if _, changed := dr.edit(); changed {
		t.Fatal("an unchanged draft still produced an edit")
	}
}

func TestMapColFollowsTheTextAroundAChangedPrefix(t *testing.T) {
	cases := []struct {
		before, after string
		col, want     int
	}{
		{"- item", "  - item", 0, 2},
		{"- item", "  - item", 6, 8},
		{"  - item", "- item", 1, 0},
		{"9. nine", "10. nine", 7, 8},
		{"9. nine", "10. nine", 0, 0},
		{"text", "# text", 2, 4},
		{"## text", "text", 1, 0},
		{"1. ", "   1. ", 3, 6},
		{"- [ ] task", "- [x] task", 3, 3},
		{"- [ ] task", "- [x] task", 10, 10},
	}
	for _, c := range cases {
		if got := mapCol(c.before, c.after, c.col); got != c.want {
			t.Errorf("mapCol(%q, %q, %d) = %d, want %d", c.before, c.after, c.col, got, c.want)
		}
	}
}

func TestParseItemAgreesWithTheCoreListContinuation(t *testing.T) {
	lines := []string{
		"- a", "* a", "+ a", "-", "- ", "1. a", "12) a", "1.", "1.a", "-a", "  - [ ] task", "- [x] done", "- [x]done",
		"> - quoted", "> > 3. deep", ">- tight", "\t- tabbed", "---", "* * *", "- - -", "plain", "", "   ", "> ", "1234567890. long",
	}
	for _, line := range lines {
		it := parseItem(line)
		c := markdown.ContinueList(line+" x", len(line)+2)
		wantsMarker := c.Prefix != "" && strings.TrimSpace(c.Prefix[it.quoteEnd:]) != ""
		padded := parseItem(line + " x")
		if padded.hasMarker() != wantsMarker {
			t.Errorf("%q: marker=%v but the core continuation is %q", line+" x", padded.hasMarker(), c.Prefix)
		}
		if it.hasMarker() && it.content < it.markEnd {
			t.Errorf("%q: content %d before the marker end %d", line, it.content, it.markEnd)
		}
	}
	it := parseItem("> >   12) [x] done")
	if it.depth != 2 || it.indent != 2 || !it.ordered || it.num != 12 || !it.hasTask() || "> >   12) [x] done"[it.content:] != "done" {
		t.Fatalf("parsed %+v", it)
	}
}

func shifted(t *testing.T, text string, first, last, direction int) string {
	t.Helper()
	return applied(t, text, func(dr *draft) { shiftItems(dr, first, last, direction, false) })
}

func TestIndentingListItemsAdaptsMarkersAndNumbers(t *testing.T) {
	cases := []struct {
		name        string
		text        string
		first, last int
		direction   int
		want        string
	}{
		{"bullet under bullet", "- a\n- b\n- c", 1, 1, 1, "- a\n  - b\n- c"},
		{"ordered starts a sublist at one and the rest closes up", "1. a\n2. b\n3. c", 1, 1, 1, "1. a\n   1. b\n2. c"},
		{"ordered joins an existing sublist", "1. a\n   1. x\n2. b\n3. c", 2, 2, 1, "1. a\n   1. x\n   2. b\n2. c"},
		{"the first item cannot be indented", "- a\n- b", 0, 0, 1, "- a\n- b"},
		{"children move with their parent", "- a\n- b\n  - c\n- d", 1, 1, 1, "- a\n  - b\n    - c\n- d"},
		{"outdent adopts the parent numbering", "1. a\n   1. x\n   2. y\n2. b", 2, 2, -1, "1. a\n   1. x\n2. y\n3. b"},
		{"outdent restarts the orphaned tail", "1. a\n   1. x\n   2. y\n   3. z\n2. b", 2, 2, -1, "1. a\n   1. x\n2. y\n   1. z\n3. b"},
		{"outdented bullet takes the parent style", "1. a\n   - x", 1, 1, -1, "1. a\n2. x"},
		{"ordered child of a bullet becomes a bullet", "* a\n  1. x", 1, 1, -1, "* a\n* x"},
		{"inside a blockquote", "> - a\n> - b", 1, 1, 1, "> - a\n>   - b"},
		{"tasks keep their box", "- [ ] a\n- [x] b", 1, 1, 1, "- [ ] a\n  - [x] b"},
		{"a range of items", "- a\n- b\n- c\n- d", 1, 2, 1, "- a\n  - b\n  - c\n- d"},
		{"wide markers set the child offset", "10. a\n11. b", 1, 1, 1, "10. a\n    1. b"},
		{"an all-ones list stays all ones", "1. a\n1. b\n1. c", 2, 2, 1, "1. a\n1. b\n   1. c"},
		{"top level outdent does nothing", "- a\n- b", 1, 1, -1, "- a\n- b"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := shifted(t, c.text, c.first, c.last, c.direction); got != c.want {
				t.Fatalf("got\n%s\nwant\n%s", got, c.want)
			}
		})
	}
	tabbed := applied(t, "- a\n- b\n\t- c", func(dr *draft) { shiftItems(dr, 1, 1, 1, true) })
	if tabbed != "- a\n\t- b\n\t\t- c" {
		t.Fatalf("with tabs got %q", tabbed)
	}
}

func TestListNumberingSpotsConstantLists(t *testing.T) {
	src := markdown.Lines(strings.Split("1. a\n1. b\n   1. x\n1. c\n\ntext\n\n5. only\n\ntext\n3. p\n4. q", "\n"))
	n, ok := listNumbering(src, 3)
	if !ok || !n.constant || n.first != 0 || n.items != 3 {
		t.Fatalf("all-ones list: %+v %v", n, ok)
	}
	if n, _ := listNumbering(src, 2); n.constant || n.items != 1 {
		t.Fatalf("a single nested item is not a constant list: %+v", n)
	}
	if n, _ := listNumbering(src, 11); n.constant || n.first != 10 || n.start != 3 {
		t.Fatalf("a counting list: %+v", n)
	}
	if _, ok := listNumbering(src, 9); ok {
		t.Fatal("a paragraph has no numbering")
	}
	if got := continuationPrefix(src, 1, "2. "); got != "1. " {
		t.Fatalf("continuing an all-ones list gives %q", got)
	}
	if got := continuationPrefix(src, 11, "5. "); got != "5. " {
		t.Fatalf("continuing a counting list gives %q", got)
	}
}

func TestMovingOrderedItemsKeepsTheListStart(t *testing.T) {
	move := func(text string, first, last int, up bool) string {
		return applied(t, text, func(dr *draft) {
			if up {
				anchors := anchorsOf(bufferLines{dr.b}, first-1, first, last)
				above := dr.Line(first - 1)
				dr.remove(first-1, first-1)
				dr.insert(last, above)
				restoreStarts(dr, anchors)
				for _, i := range []int{first - 1, last - 1, last} {
					dr.renumberAround(i)
				}
				return
			}
			anchors := anchorsOf(bufferLines{dr.b}, first, last, last+1)
			below := dr.Line(last + 1)
			dr.remove(last+1, last+1)
			dr.insert(first, below)
			restoreStarts(dr, anchors)
			for _, i := range []int{first, first + 1, last + 1} {
				dr.renumberAround(i)
			}
		})
	}
	if got := move("1. a\n2. b\n3. c", 1, 1, true); got != "1. b\n2. a\n3. c" {
		t.Fatalf("second up: %q", got)
	}
	if got := move("3. a\n4. b\n5. c", 0, 0, false); got != "3. b\n4. a\n5. c" {
		t.Fatalf("first down in a list starting at 3: %q", got)
	}
	if got := move("1. a\n2. b\n3. c\n4. d", 1, 2, false); got != "1. a\n2. d\n3. b\n4. c" {
		t.Fatalf("two lines down: %q", got)
	}
	if got := move("1. a\n   1. x\n2. b", 2, 2, true); got != "1. a\n2. b\n   1. x" {
		t.Fatalf("across a nested list: %q", got)
	}
}

func TestAppendFootnoteNumbersAndPlacesTheDefinition(t *testing.T) {
	add := func(text string, at buffer.Pos) (string, buffer.Pos) {
		var target buffer.Pos
		got := applied(t, text, func(dr *draft) {
			target = appendFootnote(dr, at, nextFootnote(bufferLines{dr.b}))
		})
		return got, target
	}
	got, target := add("Text here.\nMore.", buffer.Pos{Line: 0, Col: 4})
	if got != "Text[^1] here.\nMore.\n\n[^1]: " || target != (buffer.Pos{Line: 3, Col: 6}) {
		t.Fatalf("first footnote: %q at %+v", got, target)
	}
	got, target = add("A[^1] b[^7].\n\n[^1]: one\n[^7]: seven\n\n", buffer.Pos{Line: 0, Col: 5})
	if got != "A[^1][^8] b[^7].\n\n[^1]: one\n[^7]: seven\n[^8]: " || target != (buffer.Pos{Line: 4, Col: 6}) {
		t.Fatalf("next free number after existing definitions: %q at %+v", got, target)
	}
	got, target = add("only", buffer.Pos{Line: 0, Col: 4})
	if got != "only[^1]\n\n[^1]: " || target != (buffer.Pos{Line: 2, Col: 6}) {
		t.Fatalf("single line document: %q at %+v", got, target)
	}
	if n := nextFootnote(markdown.Lines{"see [^note] and [^12] and [^3]"}); n != 13 {
		t.Fatalf("next footnote = %d, want 13", n)
	}
}

func TestTocLinesNestWithoutSkippingLevelsAndDisambiguateAnchors(t *testing.T) {
	got := tocLines([]tocHeading{
		{2, "Intro"}, {4, "Deep & Wide!"}, {3, "Setup"}, {2, "Intro"}, {1, "Über Größe 日本"}, {2, "a [b] c"},
	})
	want := []string{
		"- [Intro](#intro)",
		"  - [Deep & Wide!](#deep--wide)",
		"  - [Setup](#setup)",
		"- [Intro](#intro-1)",
		"- [Über Größe 日本](#über-größe-日本)",
		"  - [a \\[b\\] c](#a-b-c)",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if tocLines(nil) != nil {
		t.Fatal("no headings should give no lines")
	}
}

func TestTableSizeParsing(t *testing.T) {
	for value, want := range map[string][2]int{"3x2": {3, 2}, " 4 X 10 ": {4, 10}, "2×5": {2, 5}, "3,4": {3, 4}, "3 4": {3, 4}} {
		c, r, ok := parseTableSize(value)
		if !ok || c != want[0] || r != want[1] {
			t.Errorf("parseTableSize(%q) = %d,%d,%v", value, c, r, ok)
		}
	}
	for _, bad := range []string{"", "3", "x", "0x2", "3x0", "27x1", "2x201", "axb", "1x2x3", "-1x2"} {
		if _, _, ok := parseTableSize(bad); ok {
			t.Errorf("parseTableSize(%q) accepted", bad)
		}
	}
	lines := tableSkeleton(2, 1)
	want := []string{"| Column 1 | Column 2 |", "| -------- | -------- |", "|          |          |"}
	if !slices.Equal(lines, want) {
		t.Fatalf("skeleton:\n%s", strings.Join(lines, "\n"))
	}
}

func TestCellOffsetsIgnoreEscapedAndCodePipes(t *testing.T) {
	raw := "> | a \\| b | `x|y` |  日本 |"
	starts := cellStarts(raw)
	if len(starts) != 3 || raw[starts[0]:starts[0]+6] != "a \\| b" || raw[starts[1]:starts[1]+5] != "`x|y`" || !strings.HasPrefix(raw[starts[2]:], "日本") {
		t.Fatalf("cell starts %v in %q", starts, raw)
	}
	t1, ok := markdown.TableAt(markdown.Lines{raw, "> |---|---|---|"}, 0)
	if !ok || t1.Columns() != 3 {
		t.Fatalf("the core table sees %d columns", t1.Columns())
	}
	if got := cellOffset(raw, 1, starts[1]+3); got != 3 {
		t.Fatalf("offset inside the code cell = %d", got)
	}
	if got := cellOffset(raw, 2, starts[2]-1); got != 0 {
		t.Fatalf("offset in the padding before a cell = %d", got)
	}
	if got := cellStarts("a | b"); len(got) != 2 || got[0] != 0 || got[1] != 4 {
		t.Fatalf("a row without edge pipes: %v", got)
	}
	if got := cellStarts("| a |  |"); len(got) != 2 {
		t.Fatalf("an empty middle cell must count: %v", got)
	}
}

func TestSortRowsIsNumericAwareStableAndFollowsTheCursorRow(t *testing.T) {
	lines := markdown.Lines{"| n | v |", "|---|---|", "| b | 10 |", "| a | 9 |", "| c | 1,000 |", "| d | x |"}
	table := func() *markdown.Table { tb, _ := markdown.TableAt(lines, 0); return tb }
	column := func(tb *markdown.Table, col int) string {
		var cells []string
		for _, r := range tb.Rows[1:] {
			cells = append(cells, r[col])
		}
		return strings.Join(cells, " ")
	}
	tb := table()
	if row, _ := sortRows(tb, 1, 1, false, sheet.NumberStyle{}); column(tb, 1) != "9 10 1,000 x" || row != 2 {
		t.Fatalf("ascending by the numeric column: %q, the cursor row went to %d", column(tb, 1), row)
	}
	tb = table()
	if row, _ := sortRows(tb, 4, 1, true, sheet.NumberStyle{}); column(tb, 1) != "x 1,000 10 9" || row != 1 {
		t.Fatalf("descending: %q, the cursor row went to %d", column(tb, 1), row)
	}
	tb = table()
	if row, _ := sortRows(tb, 0, 0, false, sheet.NumberStyle{}); column(tb, 0) != "a b c d" || row != 0 {
		t.Fatalf("by text from the header row: %q row %d", column(tb, 0), row)
	}
}

func spansOf(line string) []markdown.Span {
	spans, _, _ := markdown.TokenizeLine(line, "", markdown.State{})
	return spans
}

func styleNamed(id string) inlineStyle {
	for _, s := range inlineStyles {
		if s.id == id {
			return s
		}
	}
	panic(id)
}

func TestEnclosingMarkersFindsTheStyledRunAroundTheCaret(t *testing.T) {
	line := "a **two words** b *it* __bb__ ***bi*** `co de` ==hl== [[wiki note]] ~~st~~"
	spans := spansOf(line)
	find := func(style, around string) (string, bool) {
		at := strings.Index(line, around)
		pair, ok := enclosingMarkers(line, spans, at, at+len(around), styleNamed(style))
		if !ok {
			return "", false
		}
		return line[pair.open.Start:pair.closing.End], true
	}
	cases := []struct{ style, around, want string }{
		{"mdedit.bold", "words", "**two words**"},
		{"mdedit.bold", "bb", "__bb__"},
		{"mdedit.bold", "bi", "**bi**"},
		{"mdedit.italic", "it", "*it*"},
		{"mdedit.italic", "bi", "***bi***"},
		{"mdedit.code", "de", "`co de`"},
		{"mdedit.highlight", "hl", "==hl=="},
		{"mdedit.wikilink", "note", "[[wiki note]]"},
		{"mdedit.strikethrough", "st", "~~st~~"},
	}
	for _, c := range cases {
		if got, ok := find(c.style, c.around); !ok || got != c.want {
			t.Errorf("%s around %q = %q, %v; want %q", c.style, c.around, got, ok, c.want)
		}
	}
	for _, c := range []struct{ style, around string }{
		{"mdedit.bold", "it"}, {"mdedit.italic", "words"}, {"mdedit.bold", " b "}, {"mdedit.code", "hl"},
	} {
		if got, ok := find(c.style, c.around); ok {
			t.Errorf("%s around %q should not be enclosed, got %q", c.style, c.around, got)
		}
	}
}

func TestLinkDetection(t *testing.T) {
	for _, good := range []string{"https://example.com", "http://a.b/c?d=e#f", "mailto:me@example.com", "ftp://host/file", " https://x.y "} {
		if !isURL(good) {
			t.Errorf("%q should be a URL", good)
		}
	}
	for _, bad := range []string{"", "example.com", "note: text", "https://", "two words https://x.y", "c:\\path", "javascript:alert(1)"} {
		if isURL(bad) {
			t.Errorf("%q should not be a URL", bad)
		}
	}
	line := "see [the docs](https://x.y) and ![pic](a.png) or [other](b)"
	m, ok := linkAround(line, 8, 8)
	if !ok || line[m.start:m.end] != "[the docs](https://x.y)" || line[m.textStart:m.textEnd] != "the docs" {
		t.Fatalf("caret in the text: %+v %v", m, ok)
	}
	if _, ok := linkAround(line, strings.Index(line, "pic"), strings.Index(line, "pic")); ok {
		t.Fatal("an image is not a link to toggle")
	}
	if _, ok := linkAround(line, 0, 3); ok {
		t.Fatal("plain text is not inside a link")
	}
	if !insideLinkTarget(line, strings.Index(line, "x.y"), strings.Index(line, "x.y")+3) {
		t.Fatal("the URL part is a link target")
	}
	if got := linkTarget(" my file (1).md "); got != "<my file (1).md>" {
		t.Fatalf("a target with spaces must be bracketed, got %q", got)
	}
}

func TestAutoCloseOnlyWhereItCannotSurprise(t *testing.T) {
	cases := []struct {
		line string
		col  int
		open string
		want bool
	}{
		{"(", 1, "(", true},
		{"(word", 1, "(", false},
		{"( word", 1, "(", true},
		{"[)", 1, "[", true},
		{"foo(,", 4, "(", false},
		{"[[]", 2, "[", true},
		{"`", 1, "`", true},
		{"``", 2, "`", false},
		{"don`", 4, "`", false},
		{"a `", 3, "`", true},
		{"(é", 1, "(", false},
		{"(\t", 1, "(", true},
	}
	for _, c := range cases {
		if got := closeAllowed(c.line, c.col, c.open); got != c.want {
			t.Errorf("closeAllowed(%q, %d, %q) = %v, want %v", c.line, c.col, c.open, got, c.want)
		}
	}
}

func TestFenceGrowsPastBackticksInTheContent(t *testing.T) {
	if got := fenceFor([]string{"plain", "  text"}); got != "```" {
		t.Fatalf("plain content: %q", got)
	}
	if got := fenceFor([]string{"```go", "x", "```"}); got != "````" {
		t.Fatalf("content with a fence: %q", got)
	}
}

func TestDraftEditsCarryTheCaretToItsTargetEvenThroughRedo(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		caret  buffer.Pos
		change func(dr *draft)
		target buffer.Pos
		want   string
	}{
		{"new item after the caret line", "1. a\n2. b\n3. c", buffer.Pos{Line: 0, Col: 4},
			func(dr *draft) { dr.insert(1, "2. "); dr.set(2, "3. b"); dr.set(3, "4. c") },
			buffer.Pos{Line: 1, Col: 3}, "1. a\n2. \n3. b\n4. c"},
		{"split in the middle of multibyte text", "- héllo wörld", buffer.Pos{Line: 0, Col: 9},
			func(dr *draft) { dr.set(0, "- héllo "); dr.insert(1, "- wörld") },
			buffer.Pos{Line: 1, Col: 2}, "- héllo \n- wörld"},
		{"caret at the start of the first changed line", "intro\nb\na", buffer.Pos{Line: 1},
			func(dr *draft) { dr.set(1, "1. b"); dr.set(2, "2. a") },
			buffer.Pos{Line: 1, Col: 3}, "intro\n1. b\n2. a"},
		{"caret line removed", "| a |\n|---|\n|   |\nafter", buffer.Pos{Line: 2, Col: 2},
			func(dr *draft) { dr.remove(2, 2); dr.insert(2, "") },
			buffer.Pos{Line: 2}, "| a |\n|---|\n\nafter"},
		{"table reformatted around the caret", "| a | b |\n|-|-|\n| long | 2 |", buffer.Pos{Line: 2, Col: 6},
			func(dr *draft) { dr.set(0, "| a    | b   |"); dr.set(1, "| ---- | --- |"); dr.set(2, "| long | 2   |") },
			buffer.Pos{Line: 0, Col: 3}, "| a    | b   |\n| ---- | --- |\n| long | 2   |"},
		{"caret far below the change", "1. a\n2. b\n\ntail", buffer.Pos{Line: 3, Col: 2},
			func(dr *draft) { dr.set(1, "1. b") },
			buffer.Pos{Line: 1, Col: 3}, "1. a\n1. b\n\ntail"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := bufferOf(c.text)
			b.SetSelection(caret(c.caret))
			dr := newDraft(b)
			c.change(dr)
			if err := b.ApplyEdits(dr.edits(c.caret, c.target)); err != nil {
				t.Fatalf("applying: %v", err)
			}
			if got := b.Text(); got != c.want {
				t.Fatalf("text = %q, want %q", got, c.want)
			}
			if got := b.Cursor(); got != c.target {
				t.Fatalf("the caret lands on %+v after the edit, want %+v", got, c.target)
			}
			b.Undo()
			if got := b.Text(); got != c.text {
				t.Fatalf("undo left %q, want %q", got, c.text)
			}
			if got := b.Cursor(); got != c.caret {
				t.Fatalf("undo puts the caret on %+v, want %+v", got, c.caret)
			}
			b.Redo()
			if got := b.Cursor(); got != c.target || b.Text() != c.want {
				t.Fatalf("redo gives %q with the caret on %+v, want %q and %+v", b.Text(), got, c.want, c.target)
			}
		})
	}
}

func TestMarkerPairCoversCaretsInsideAndMapsThemOntoTheUnwrappedText(t *testing.T) {
	line := "a **bold** b"
	pair, ok := enclosingMarkers(line, spansOf(line), 5, 5, styleNamed("mdedit.bold"))
	if !ok {
		t.Fatal("the caret inside the bold run is not enclosed")
	}
	for col, want := range map[int]bool{1: false, 2: false, 3: true, 4: true, 8: true, 9: true, 10: false, 11: false} {
		if got := pair.covers(col, col); got != want {
			t.Errorf("covers(caret at %d) = %v, want %v", col, got, want)
		}
	}
	if !pair.covers(2, 10) || pair.covers(1, 10) || pair.covers(2, 11) {
		t.Error("a selection is covered exactly when it stays within the markers")
	}
	for col, want := range map[int]int{0: 0, 2: 2, 3: 2, 4: 2, 6: 4, 8: 6, 9: 6, 10: 6, 12: 8} {
		if got := pair.without(col); got != want {
			t.Errorf("without(%d) = %d, want %d", col, got, want)
		}
	}
}

func TestTableWatchIgnoresEditsOnTheLineBelowTheTable(t *testing.T) {
	w := tableWatch{tracked: true, first: 2, last: 5}
	cases := []struct {
		c    buffer.Change
		want bool
	}{
		{buffer.Change{FirstLine: 6, OldLastLine: 6, NewLastLine: 9}, false},
		{buffer.Change{FirstLine: 0, OldLastLine: 1, NewLastLine: 1}, false},
		{buffer.Change{FirstLine: 5, OldLastLine: 5, NewLastLine: 6}, true},
		{buffer.Change{FirstLine: 1, OldLastLine: 2, NewLastLine: 2}, true},
		{buffer.Change{FirstLine: 3, OldLastLine: 3, NewLastLine: 3}, true},
	}
	for _, tc := range cases {
		if got := w.touchedBy(tc.c); got != tc.want {
			t.Errorf("change %+v touched=%v want %v", tc.c, got, tc.want)
		}
	}
}
