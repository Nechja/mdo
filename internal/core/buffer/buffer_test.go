package buffer

import (
	"bytes"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func newBuf(text string) *Buffer {
	return NewFromBytes([]byte(text), Options{TabWidth: 4, IndentWidth: 4})
}

func at(line, col int) Pos { return Pos{line, col} }

func caret(b *Buffer, line, col int) { b.MoveTo(at(line, col), false) }

func sel(b *Buffer, al, ac, hl, hc int) {
	b.SetSelection(Selection{at(al, ac), at(hl, hc)})
}

func wantText(t *testing.T, b *Buffer, want string) {
	t.Helper()
	if got := b.Text(); got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
}

func wantSel(t *testing.T, b *Buffer, al, ac, hl, hc int) {
	t.Helper()
	want := Selection{at(al, ac), at(hl, hc)}
	if got := b.Selection(); got != want {
		t.Fatalf("selection = %+v, want %+v", got, want)
	}
}

func TestRoundTripPreservesBytes(t *testing.T) {
	for _, in := range []string{
		"",
		"one",
		"one\n",
		"one\ntwo",
		"one\r\ntwo\r\n",
		"one\r\ntwo",
		"\n\n\n",
		"bad \xff\xfe utf8 \xc3\n\xe4\xb8",
		"lone\rcr stays\n",
	} {
		if got := NewFromBytes([]byte(in), Options{}).Bytes(); !bytes.Equal(got, []byte(in)) {
			t.Errorf("round trip of %q gave %q", in, got)
		}
	}
}

func TestCRLFDocumentKeepsCRLFForNewAndPastedLines(t *testing.T) {
	b := newBuf("a\r\nb\r\n")
	caret(b, 0, 1)
	b.Newline()
	b.InsertText("x\ny\r\nz")
	wantText(t, b, "a\r\nx\r\ny\r\nz\r\nb\r\n")
	if b.LineCount() != 6 {
		t.Fatalf("pasted CRLF must not leave CR inside lines; lines = %d", b.LineCount())
	}
	b.SetLineEnding(LF)
	wantText(t, b, "a\nx\ny\nz\nb\n")
}

const (
	eAcute = "e\u0301"
	family = "👨\u200d👩\u200d👧"
	flag   = "🇯🇵"
)

func TestCaretMovesAndDeletesByGraphemeCluster(t *testing.T) {
	line := "a" + eAcute + family + flag + "日x"
	b := newBuf(line)
	var stops []int
	for {
		stops = append(stops, b.Cursor().Col)
		before := b.Cursor()
		b.MoveRight(false)
		if b.Cursor() == before {
			break
		}
	}
	want := []int{0, 1, 1 + len(eAcute), 1 + len(eAcute) + len(family), 1 + len(eAcute) + len(family) + len(flag)}
	want = append(want, want[4]+len("日"), len(line))
	if !slices.Equal(stops, want) {
		t.Fatalf("stops = %v, want %v", stops, want)
	}

	b.Backspace()
	b.Backspace()
	b.Backspace()
	wantText(t, b, "a"+eAcute+family)
	b.Backspace()
	wantText(t, b, "a"+eAcute)
	caret(b, 0, 1)
	b.Delete()
	wantText(t, b, "a")
}

func TestPositionsInsideAClusterSnapToItsStart(t *testing.T) {
	b := newBuf("a" + family + "b")
	b.MoveTo(at(0, 3), false)
	if got := b.Cursor(); got != at(0, 1) {
		t.Fatalf("cursor = %+v, want col 1", got)
	}
}

func TestColumnConversions(t *testing.T) {
	line := "\ta日" + eAcute + family + "z"
	cols := []int{0, 1, 2, 5, 5 + len(eAcute), 5 + len(eAcute) + len(family), len(line)}
	cells := []int{0, 4, 5, 7, 8, 10, 11}
	for i, col := range cols {
		if got := ColToCell(line, col, 4); got != cells[i] {
			t.Errorf("ColToCell(%d) = %d, want %d", col, got, cells[i])
		}
		if got := ColToGrapheme(line, col); got != i {
			t.Errorf("ColToGrapheme(%d) = %d, want %d", col, got, i)
		}
		if got := GraphemeToCol(line, i); got != col {
			t.Errorf("GraphemeToCol(%d) = %d, want %d", i, got, col)
		}
	}

	for cell, col := range []int{0, 0, 0, 0, 1, 2, 2, 5, 5 + len(eAcute), 5 + len(eAcute), 5 + len(eAcute) + len(family), len(line), len(line)} {
		if got := CellToCol(line, cell, 4); got != col {
			t.Errorf("CellToCol(%d) = %d, want %d", cell, got, col)
		}
	}
	if got := ColToCell("ab\tc", 3, 4); got != 4 {
		t.Errorf("tab after two cells should end at stop 4, got %d", got)
	}
}

func TestWordMotion(t *testing.T) {

	cases := []struct {
		text         string
		rightStops   []Pos
		leftStops    []Pos
		leftFromEnd  bool
		skipLeftTest bool
	}{
		{
			text:       "foo.bar(baz)  qux_1",
			rightStops: []Pos{{0, 3}, {0, 4}, {0, 7}, {0, 8}, {0, 11}, {0, 12}, {0, 19}},
			leftStops:  []Pos{{0, 14}, {0, 11}, {0, 8}, {0, 7}, {0, 4}, {0, 3}, {0, 0}},
		},
		{
			text:       "a ==> b",
			rightStops: []Pos{{0, 1}, {0, 5}, {0, 7}},
			leftStops:  []Pos{{0, 6}, {0, 2}, {0, 0}},
		},
		{

			text:       "漢字かなカタカナabc",
			rightStops: []Pos{{0, 6}, {0, 12}, {0, 24}, {0, 27}},
			leftStops:  []Pos{{0, 24}, {0, 12}, {0, 6}, {0, 0}},
		},
		{
			text:       "one\n  two\n\nthree",
			rightStops: []Pos{{0, 3}, {1, 5}, {2, 0}, {3, 5}},
			leftStops:  []Pos{{3, 0}, {2, 0}, {1, 2}, {1, 0}, {0, 0}},
		},
		{
			text:       "na" + "i\u0308" + "ve café",
			rightStops: []Pos{{0, 7}, {0, 13}},
			leftStops:  []Pos{{0, 8}, {0, 0}},
		},
	}
	for _, c := range cases {
		b := newBuf(c.text)
		var got []Pos
		for {
			before := b.Cursor()
			b.MoveWordRight(false)
			if b.Cursor() == before {
				break
			}
			got = append(got, b.Cursor())
		}
		if !slices.Equal(got, c.rightStops) {
			t.Errorf("%q word-right stops = %v, want %v", c.text, got, c.rightStops)
		}
		got = nil
		for {
			before := b.Cursor()
			b.MoveWordLeft(false)
			if b.Cursor() == before {
				break
			}
			got = append(got, b.Cursor())
		}
		if !slices.Equal(got, c.leftStops) {
			t.Errorf("%q word-left stops = %v, want %v", c.text, got, c.leftStops)
		}
	}
}

func TestDeleteWord(t *testing.T) {
	b := newBuf("alpha beta.gamma\nnext")
	caret(b, 0, 16)
	b.DeleteWordLeft()
	wantText(t, b, "alpha beta.\nnext")
	b.DeleteWordLeft()
	wantText(t, b, "alpha beta\nnext")
	caret(b, 0, 5)
	b.DeleteWordRight()
	wantText(t, b, "alpha\nnext")

	b.DeleteWordRight()
	wantText(t, b, "alphanext")
	b2 := newBuf("ab\ncd")
	caret(b2, 1, 0)
	b2.DeleteWordLeft()
	wantText(t, b2, "abcd")
}

func TestArrowCollapsesSelectionToItsEdge(t *testing.T) {
	b := newBuf("hello world")
	sel(b, 0, 8, 0, 2)
	b.MoveRight(false)
	wantSel(t, b, 0, 8, 0, 8)
	sel(b, 0, 2, 0, 8)
	b.MoveLeft(false)
	wantSel(t, b, 0, 2, 0, 2)
	sel(b, 0, 2, 0, 8)
	b.MoveLeft(true)
	wantSel(t, b, 0, 2, 0, 7)
}

func TestVerticalMoveKeepsStickyDisplayColumn(t *testing.T) {
	b := newBuf("0123456789\nab\n\t日本語日本語\nxy")
	caret(b, 0, 7)
	b.MoveDown(false)
	wantSel(t, b, 1, 2, 1, 2)
	b.MoveDown(false)

	wantSel(t, b, 2, 4, 2, 4)
	b.MoveUp(false)
	b.MoveUp(false)
	wantSel(t, b, 0, 7, 0, 7)

	b.MoveRight(false)
	b.MoveDown(false)
	b.MoveDown(false)
	wantSel(t, b, 2, 7, 2, 7)

	b.PageDown(10, true)
	wantSel(t, b, 2, 7, 3, 2)
	b.PageUp(10, false)
	wantSel(t, b, 0, 0, 0, 0)
}

func TestSmartHome(t *testing.T) {
	b := newBuf("    indented\n\t \nplain")
	caret(b, 0, 9)
	b.MoveLineStart(false)
	wantSel(t, b, 0, 4, 0, 4)
	b.MoveLineStart(false)
	wantSel(t, b, 0, 0, 0, 0)
	b.MoveLineStart(true)
	wantSel(t, b, 0, 0, 0, 4)

	caret(b, 0, 2)
	b.MoveLineStart(false)
	wantSel(t, b, 0, 4, 0, 4)
	caret(b, 1, 2)
	b.MoveLineStart(false)
	wantSel(t, b, 1, 0, 1, 0)
}

func TestClickSelections(t *testing.T) {
	b := newBuf("foo, bar baz\nlast")
	b.SelectWordAt(at(0, 6))
	wantSel(t, b, 0, 5, 0, 8)

	b.SelectWordAt(at(0, 3))
	wantSel(t, b, 0, 0, 0, 3)
	b.SelectLine(0)
	wantSel(t, b, 0, 0, 1, 0)
	if b.SelectedText() != "foo, bar baz\n" {
		t.Fatalf("selected %q", b.SelectedText())
	}
	b.SelectLine(1)
	wantSel(t, b, 1, 0, 1, 4)
}

func typeString(b *Buffer, s string) {
	for _, r := range s {
		b.Type(string(r))
	}
}

func TestTypingCoalescesPerWord(t *testing.T) {
	b := newBuf("")
	typeString(b, "hello world  again")
	for _, want := range []string{"hello world  ", "hello world", "hello", ""} {
		if !b.Undo() {
			t.Fatalf("ran out of undo steps before reaching %q", want)
		}
		wantText(t, b, want)
	}
	if b.Undo() {
		t.Fatal("unexpected extra undo step")
	}
	for b.Redo() {
	}
	wantText(t, b, "hello world  again")
	wantSel(t, b, 0, 18, 0, 18)
}

func TestTypingRunIsBrokenByMovementAndExplicitBreak(t *testing.T) {
	b := newBuf("")
	typeString(b, "ab")
	b.MoveLeft(false)
	b.MoveRight(false)
	typeString(b, "cd")
	b.BreakUndo()
	typeString(b, "ef")
	b.Undo()
	wantText(t, b, "abcd")
	b.Undo()
	wantText(t, b, "ab")

	typeString(b, "X")
	b.Undo()
	wantText(t, b, "ab")
}

func TestBackspaceRunIsOneUndoStepSeparateFromTyping(t *testing.T) {
	b := newBuf("")
	typeString(b, "word")
	b.Backspace()
	b.Backspace()
	typeString(b, "k")
	wantText(t, b, "wok")
	b.Undo()
	wantText(t, b, "wo")
	b.Undo()
	wantText(t, b, "word")
	b.Undo()
	wantText(t, b, "")
}

func TestUndoRestoresSelection(t *testing.T) {
	b := newBuf("one two three")
	sel(b, 0, 7, 0, 4)
	b.InsertText("2")
	wantText(t, b, "one 2 three")
	b.MoveDocEnd(false)
	b.Undo()
	wantText(t, b, "one two three")
	wantSel(t, b, 0, 7, 0, 4)
	b.Redo()
	wantSel(t, b, 0, 5, 0, 5)
}

func TestNewEditClearsRedo(t *testing.T) {
	b := newBuf("")
	b.InsertText("a")
	b.InsertText("b")
	b.Undo()
	b.InsertText("c")
	if b.Redo() {
		t.Fatal("redo should be gone after a new edit")
	}
	wantText(t, b, "ac")
}

func TestModifiedTracksSavedPoint(t *testing.T) {
	b := newBuf("base")
	check := func(want bool, when string) {
		t.Helper()
		if b.Modified() != want {
			t.Fatalf("Modified() = %v %s", !want, when)
		}
	}
	check(false, "after load")
	b.MoveDocEnd(false)
	typeString(b, "ab")
	check(true, "after typing")
	b.MarkSaved()
	check(false, "after save")
	typeString(b, "cd")
	check(true, "after typing past the save point")
	b.Undo()
	wantText(t, b, "baseab")
	check(false, "after undoing back to the save point")
	b.Undo()
	check(true, "after undoing past the save point")
	b.Redo()
	check(false, "after redoing to the save point")
	b.Undo()
	b.InsertText("zz")
	check(true, "after diverging from the saved state")
	b.Undo()
	check(true, "the pre-save state is not the saved state")
}

func TestApplyEditsUsesOriginalCoordinatesInAnyOrder(t *testing.T) {
	base := "alpha beta\ngamma delta\nepsilon"
	edits := []Edit{
		{Range{at(0, 0), at(0, 5)}, "A"},
		{Range{at(0, 6), at(0, 10)}, "B1\nB2"},
		{Range{at(0, 10), at(1, 0)}, ""},
		{Range{at(1, 6), at(1, 6)}, "<"},
		{Range{at(1, 6), at(1, 6)}, ">"},
		{Range{at(2, 0), at(2, 7)}, "the\r\nend"},
	}
	const want = "A B1\nB2gamma <>delta\nthe\nend"
	rng := rand.New(rand.NewSource(1))
	for i := 0; i < 20; i++ {
		shuffled := slices.Clone(edits)
		rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })

		lt, gt := -1, -1
		for k, e := range shuffled {
			switch e.Text {
			case "<":
				lt = k
			case ">":
				gt = k
			}
		}
		if lt > gt {
			shuffled[lt], shuffled[gt] = shuffled[gt], shuffled[lt]
		}
		b := newBuf(base)
		if err := b.ApplyEdits(shuffled); err != nil {
			t.Fatal(err)
		}
		wantText(t, b, want)
		if !b.Undo() || b.Text() != base || b.CanUndo() {
			t.Fatalf("batch must be exactly one undo step; text %q", b.Text())
		}
	}
}

func TestApplyEditsRejectsBadBatchesWithoutChangingAnything(t *testing.T) {
	b := newBuf("hello world")
	v := b.Version()
	for name, edits := range map[string][]Edit{
		"overlap":      {{Range{at(0, 0), at(0, 5)}, "x"}, {Range{at(0, 4), at(0, 6)}, "y"}},
		"past line":    {{Range{at(0, 0), at(0, 1)}, "x"}, {Range{at(0, 5), at(0, 12)}, "y"}},
		"past doc":     {{Range{at(1, 0), at(1, 0)}, "x"}},
		"reversed":     {{Range{at(0, 5), at(0, 2)}, "x"}},
		"insert in it": {{Range{at(0, 0), at(0, 5)}, "x"}, {Range{at(0, 3), at(0, 3)}, "y"}},
	} {
		if err := b.ApplyEdits(edits); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	if b.Text() != "hello world" || b.Version() != v || b.CanUndo() {
		t.Fatal("rejected batches must leave the buffer untouched")
	}
}

func TestApplyEditsCarriesSelectionWithItsText(t *testing.T) {
	b := newBuf("aaa bbb ccc\nddd")
	sel(b, 0, 4, 1, 3)
	err := b.ApplyEdits([]Edit{
		{Range{at(0, 0), at(0, 3)}, "x"},
		{Range{at(0, 8), at(0, 11)}, "1\n2\n3"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, b, "x bbb 1\n2\n3\nddd")
	wantSel(t, b, 0, 2, 3, 3)

	b = newBuf("hello world")
	caret(b, 0, 8)
	b.ReplaceRange(at(0, 6), at(0, 11), "you")
	wantSel(t, b, 0, 9, 0, 9)
}

func TestNewlineCarriesIndent(t *testing.T) {
	b := newBuf("\t  item text")
	caret(b, 0, 7)
	b.Newline()
	wantText(t, b, "\t  item\n\t   text")
	wantSel(t, b, 1, 3, 1, 3)

	b = newBuf("    x")
	caret(b, 0, 2)
	b.Newline()
	wantText(t, b, "  \n    x")
}

func TestSoftTabs(t *testing.T) {
	b := newBuf("      x")
	caret(b, 0, 6)
	b.Backspace()
	wantText(t, b, "    x")
	b.Backspace()
	wantText(t, b, "x")

	b = newBuf("ab  cd")
	caret(b, 0, 4)
	b.Backspace()
	wantText(t, b, "ab cd")

	b = newBuf("ab")
	caret(b, 0, 2)
	b.Tab()
	wantText(t, b, "ab  ")
	b.Tab()
	wantText(t, b, "ab      ")
}

func TestTabKeyIndentsMultiLineSelection(t *testing.T) {
	b := newBuf("one\ntwo\nthree")
	sel(b, 0, 1, 1, 2)
	b.Tab()
	wantText(t, b, "    one\n    two\nthree")
	sel(b, 0, 5, 0, 7)
	b.Tab()
	wantText(t, b, "    o   \n    two\nthree")
}

func TestIndentOutdentKeepSelectionOnSameText(t *testing.T) {
	b := newBuf("one\n\n  two\nthree")
	sel(b, 0, 1, 2, 4)
	before := b.SelectedText()
	b.Indent()

	wantText(t, b, "    one\n\n      two\nthree")
	wantSel(t, b, 0, 5, 2, 8)
	b.Outdent()
	wantText(t, b, "one\n\n  two\nthree")
	if b.SelectedText() != before {
		t.Fatalf("selection drifted: %q", b.SelectedText())
	}
	b.Outdent()
	wantText(t, b, "one\n\ntwo\nthree")
	wantSel(t, b, 0, 1, 2, 2)

	sel(b, 0, 0, 1, 0)
	b.Indent()
	wantText(t, b, "    one\n\ntwo\nthree")
	wantSel(t, b, 0, 0, 1, 0)

	caret(b, 3, 0)
	b.Indent()
	wantSel(t, b, 3, 4, 3, 4)

	tabs := NewFromBytes([]byte("  \tx"), Options{UseTabs: true, IndentWidth: 4})
	tabs.Outdent()
	wantText(t, tabs, "x")
}

func TestMoveLinesCarriesSelection(t *testing.T) {
	b := newBuf("a\nbb\nccc\ndddd")
	sel(b, 1, 1, 2, 2)
	if !b.MoveLinesUp() {
		t.Fatal("expected a move")
	}
	wantText(t, b, "bb\nccc\na\ndddd")
	wantSel(t, b, 0, 1, 1, 2)
	if b.MoveLinesUp() {
		t.Fatal("already at the top")
	}
	b.MoveLinesDown()
	b.MoveLinesDown()
	wantText(t, b, "a\ndddd\nbb\nccc")
	wantSel(t, b, 2, 1, 3, 2)
	if b.MoveLinesDown() {
		t.Fatal("already at the bottom")
	}
	b.Undo()
	wantText(t, b, "a\nbb\nccc\ndddd")
	wantSel(t, b, 1, 1, 2, 2)

	b = newBuf("a\nb\nc")
	sel(b, 0, 0, 1, 0)
	b.MoveLinesDown()
	wantText(t, b, "b\na\nc")
	wantSel(t, b, 1, 0, 2, 0)
	b.MoveLinesDown()
	wantText(t, b, "b\nc\na")
	if b.SelectedText() != "a" {
		t.Fatalf("selection lost its line: %q", b.SelectedText())
	}
}

func TestDuplicate(t *testing.T) {
	b := newBuf("one\ntwo")
	caret(b, 0, 2)
	b.DuplicateLines()
	wantText(t, b, "one\none\ntwo")
	wantSel(t, b, 1, 2, 1, 2)

	sel(b, 2, 0, 2, 2)
	b.DuplicateSelection()
	wantText(t, b, "one\none\ntwtwo")
	wantSel(t, b, 2, 2, 2, 4)
}

func TestDeleteLines(t *testing.T) {
	b := newBuf("one\ntwo\nthree\nfour")
	sel(b, 1, 1, 2, 2)
	b.DeleteLines()
	wantText(t, b, "one\nfour")
	wantSel(t, b, 1, 2, 1, 2)
	b.DeleteLines()
	wantText(t, b, "one")
	b.DeleteLines()
	wantText(t, b, "")
}

func TestToggleSurround(t *testing.T) {
	type S = Selection
	cases := []struct {
		name        string
		text        string
		sel         S
		open, close string
		want        string
		wantSel     S
	}{
		{"wrap selection", "a bold b", S{at(0, 2), at(0, 6)}, "**", "**", "a **bold** b", S{at(0, 4), at(0, 8)}},
		{"unwrap when markers sit outside", "a **bold** b", S{at(0, 4), at(0, 8)}, "**", "**", "a bold b", S{at(0, 2), at(0, 6)}},
		{"unwrap when markers are selected", "a **bold** b", S{at(0, 2), at(0, 10)}, "**", "**", "a bold b", S{at(0, 2), at(0, 6)}},
		{"backward selection stays backward", "a bold b", S{at(0, 6), at(0, 2)}, "**", "**", "a **bold** b", S{at(0, 8), at(0, 4)}},
		{"caret in word wraps the word", "a bold b", S{at(0, 4), at(0, 4)}, "**", "**", "a **bold** b", S{at(0, 6), at(0, 6)}},
		{"caret in wrapped word unwraps", "a **bold** b", S{at(0, 5), at(0, 5)}, "**", "**", "a bold b", S{at(0, 3), at(0, 3)}},
		{"no word inserts empty pair", "a  b", S{at(0, 2), at(0, 2)}, "**", "**", "a **** b", S{at(0, 4), at(0, 4)}},
		{"empty pair is removed again", "a **** b", S{at(0, 4), at(0, 4)}, "**", "**", "a  b", S{at(0, 2), at(0, 2)}},
		{"italic on bold adds, not halves", "**bold**", S{at(0, 2), at(0, 6)}, "*", "*", "***bold***", S{at(0, 3), at(0, 7)}},
		{"italic off bold-italic keeps bold", "***bold***", S{at(0, 3), at(0, 7)}, "*", "*", "**bold**", S{at(0, 2), at(0, 6)}},
		{"bold off bold-italic keeps italic", "***bold***", S{at(0, 3), at(0, 7)}, "**", "**", "*bold*", S{at(0, 1), at(0, 5)}},
		{"asymmetric pair", "see note here", S{at(0, 4), at(0, 8)}, "[[", "]]", "see [[note]] here", S{at(0, 6), at(0, 10)}},
		{"asymmetric unwrap", "see [[note]] here", S{at(0, 7), at(0, 7)}, "[[", "]]", "see note here", S{at(0, 5), at(0, 5)}},
		{"multi-line", "one\ntwo", S{at(0, 1), at(1, 2)}, "~~", "~~", "o~~ne\ntw~~o", S{at(0, 3), at(1, 2)}},
	}
	for _, c := range cases {
		b := newBuf(c.text)
		b.SetSelection(c.sel)
		b.ToggleSurround(c.open, c.close)
		if b.Text() != c.want || b.Selection() != c.wantSel {
			t.Errorf("%s: got %q %+v, want %q %+v", c.name, b.Text(), b.Selection(), c.want, c.wantSel)
		}
		b.Undo()
		if b.Text() != c.text || b.CanUndo() {
			t.Errorf("%s: not a single undo step", c.name)
		}
	}
}

func TestFind(t *testing.T) {
	b := newBuf("Cat cat concat\ncAT. Category\nno match here")
	find := func(pattern string, o FindOptions) []Range {
		t.Helper()
		q, err := Compile(pattern, o)
		if err != nil {
			t.Fatal(err)
		}
		return b.FindAll(q)
	}
	r := func(line, s, e int) Range { return Range{at(line, s), at(line, e)} }

	cases := []struct {
		name    string
		pattern string
		o       FindOptions
		want    []Range
	}{
		{"insensitive", "cat", FindOptions{}, []Range{r(0, 0, 3), r(0, 4, 7), r(0, 11, 14), r(1, 0, 3), r(1, 5, 8)}},
		{"sensitive", "cat", FindOptions{Case: CaseSensitive}, []Range{r(0, 4, 7), r(0, 11, 14)}},
		{"smart lower is insensitive", "cat", FindOptions{Case: SmartCase}, []Range{r(0, 0, 3), r(0, 4, 7), r(0, 11, 14), r(1, 0, 3), r(1, 5, 8)}},
		{"smart with upper is sensitive", "Cat", FindOptions{Case: SmartCase}, []Range{r(0, 0, 3), r(1, 5, 8)}},
		{"whole word", "cat", FindOptions{WholeWord: true}, []Range{r(0, 0, 3), r(0, 4, 7), r(1, 0, 3)}},
		{"literal metacharacters", "cAT.", FindOptions{Case: CaseSensitive}, []Range{r(1, 0, 4)}},
		{"regex", `c[a-z]+t\b`, FindOptions{Regex: true, Case: CaseSensitive}, []Range{r(0, 4, 7), r(0, 8, 14)}},
		{"smart case ignores regex escapes", `\Bcat`, FindOptions{Regex: true, Case: SmartCase}, []Range{r(0, 11, 14)}},
		{"anchors are per line", `^c\w+`, FindOptions{Regex: true}, []Range{r(0, 0, 3), r(1, 0, 3)}},
		{"never spans lines", `concat\s+cAT`, FindOptions{Regex: true}, nil},
	}
	for _, c := range cases {
		if got := find(c.pattern, c.o); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	if _, err := Compile("(", FindOptions{Regex: true}); err == nil {
		t.Error("invalid regex should not compile")
	}
	if _, err := Compile("(", FindOptions{}); err != nil {
		t.Error("a literal paren is a valid literal pattern")
	}
}

func TestFindNextPrevWrap(t *testing.T) {
	b := newBuf("x a\na x\nnone")
	q, _ := Compile("a", FindOptions{})
	next := func(from Pos, wrap bool) string {
		r, ok := b.FindNext(q, from, wrap)
		return fmt.Sprint(r.Start, ok)
	}
	prev := func(from Pos, wrap bool) string {
		r, ok := b.FindPrev(q, from, wrap)
		return fmt.Sprint(r.Start, ok)
	}
	for _, c := range []struct{ got, want string }{
		{next(at(0, 0), false), "{0 2} true"},
		{next(at(0, 2), false), "{0 2} true"},
		{next(at(0, 3), false), "{1 0} true"},
		{next(at(1, 1), false), "{0 0} false"},
		{next(at(1, 1), true), "{0 2} true"},
		{prev(at(1, 0), false), "{0 2} true"},
		{prev(at(0, 2), false), "{0 0} false"},
		{prev(at(0, 2), true), "{1 0} true"},
		{prev(at(2, 4), false), "{1 0} true"},
	} {
		if c.got != c.want {
			t.Errorf("got %s, want %s", c.got, c.want)
		}
	}
}

func TestReplaceAll(t *testing.T) {
	b := newBuf("key=value; k2=v2\nplain\nz=9")
	caret(b, 2, 3)
	q, _ := Compile(`(?P<k>\w+)=(\w+)`, FindOptions{Regex: true})
	if n := b.ReplaceAll(q, "$2 <- ${k}"); n != 3 {
		t.Fatalf("count = %d", n)
	}
	wantText(t, b, "value <- key; v2 <- k2\nplain\n9 <- z")
	wantSel(t, b, 2, 6, 2, 6)
	b.Undo()
	wantText(t, b, "key=value; k2=v2\nplain\nz=9")
	wantSel(t, b, 2, 3, 2, 3)
	if b.CanUndo() {
		t.Fatal("ReplaceAll must be one undo step")
	}

	lit, _ := Compile("k2", FindOptions{})
	b.ReplaceAll(lit, "$1")
	wantText(t, b, "key=value; $1=v2\nplain\nz=9")

	b = newBuf("a,b,c\nd,e")
	comma, _ := Compile(",", FindOptions{})
	b.ReplaceAll(comma, "\n")
	wantText(t, b, "a\nb\nc\nd\ne")

	b = newBuf("x\n\ny")
	bol, _ := Compile("^", FindOptions{Regex: true})
	b.ReplaceAllIn(bol, "> ", Range{at(0, 0), at(1, 0)})
	wantText(t, b, "> x\n> \ny")
}

func TestReplaceMatchOnlyReplacesARealMatch(t *testing.T) {
	b := newBuf("foo(1) foo(2)")
	q, _ := Compile(`foo\((\d)\)`, FindOptions{Regex: true})
	if b.ReplaceMatch(q, Range{at(0, 1), at(0, 6)}, "x") {
		t.Fatal("a range that is not a match must be refused")
	}
	if !b.ReplaceMatch(q, Range{at(0, 7), at(0, 13)}, "bar[$1]") {
		t.Fatal("expected replacement")
	}
	wantText(t, b, "foo(1) bar[2]")
	wantSel(t, b, 0, 7, 0, 13)
}

func applyChange(shadow []string, b *Buffer, c Change) []string {
	fresh := make([]string, 0, c.NewLastLine-c.FirstLine+1)
	for l := c.FirstLine; l <= c.NewLastLine; l++ {
		fresh = append(fresh, b.Line(l))
	}
	return slices.Replace(shadow, c.FirstLine, c.OldLastLine+1, fresh...)
}

func bufLines(b *Buffer) []string {
	out := make([]string, b.LineCount())
	for i := range out {
		out[i] = b.Line(i)
	}
	return out
}

func TestRandomOpsModel(t *testing.T) {
	pieces := []string{"a", "b", " ", "  ", "\n", "\t", "é", eAcute, "日本", family, flag, "**", "foo", "bar.baz", "x\ny\n", "- "}
	markers := [][2]string{{"**", "**"}, {"*", "*"}, {"[[", "]]"}, {"`", "`"}}
	q, _ := Compile(`[ab]+`, FindOptions{Regex: true})

	for seed := int64(0); seed < 40; seed++ {
		rng := rand.New(rand.NewSource(seed))
		original := "first line\n\tsecond " + family + " line\n\n    日本語 fourth\nlast"
		b := NewFromBytes([]byte(original), Options{TabWidth: 4, IndentWidth: 4, UseTabs: seed%2 == 0})
		shadow := bufLines(b)
		b.OnChange(func(c Change) { shadow = applyChange(shadow, b, c) })

		randPos := func() Pos {
			l := rng.Intn(b.LineCount())
			return Pos{l, rng.Intn(len(b.Line(l)) + 1)}
		}
		piece := func() string { return pieces[rng.Intn(len(pieces))] }
		ext := func() bool { return rng.Intn(3) == 0 }

		ops := []func(){
			func() { b.Type(piece()) },
			func() { b.Type("q") },
			func() { b.Type(" ") },
			func() { b.InsertText(piece() + piece()) },
			func() { b.Newline() },
			func() { b.Backspace() },
			func() { b.Delete() },
			func() { b.DeleteWordLeft() },
			func() { b.DeleteWordRight() },
			func() { b.DeleteLines() },
			func() { b.DuplicateLines() },
			func() { b.DuplicateSelection() },
			func() { b.MoveLinesUp() },
			func() { b.MoveLinesDown() },
			func() { b.Indent() },
			func() { b.Outdent() },
			func() { b.Tab() },
			func() { m := markers[rng.Intn(len(markers))]; b.ToggleSurround(m[0], m[1]) },
			func() { b.ReplaceAll(q, "<$0>") },
			func() {
				x, y := b.Clamp(randPos()), b.Clamp(randPos())
				if y.Before(x) {
					x, y = y, x
				}
				if err := b.ReplaceRange(x, y, piece()); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
			},
			func() { b.MoveLeft(ext()) },
			func() { b.MoveRight(ext()) },
			func() { b.MoveWordLeft(ext()) },
			func() { b.MoveWordRight(ext()) },
			func() { b.MoveUp(ext()) },
			func() { b.MoveDown(ext()) },
			func() { b.MoveLineStart(ext()) },
			func() { b.MoveLineEnd(ext()) },
			func() { b.MoveTo(randPos(), ext()) },
			func() { b.SelectWordAt(randPos()) },
			func() { b.SelectLine(rng.Intn(b.LineCount())) },
			func() { b.Undo() },
			func() { b.Redo() },
		}

		for i := 0; i < 300; i++ {
			ops[rng.Intn(len(ops))]()

			s := b.Selection()
			for _, p := range []Pos{s.Anchor, s.Head} {
				if p != b.Clamp(p) {
					t.Fatalf("seed %d step %d: selection end %+v is not a valid cluster boundary in %q", seed, i, p, b.Line(p.Line))
				}
			}
			if !slices.Equal(shadow, bufLines(b)) {
				t.Fatalf("seed %d step %d: change events do not describe the edit", seed, i)
			}
		}

		final := b.Text()

		steps := 0
		for b.Undo() {
			steps++
		}
		if b.Text() != original {
			t.Fatalf("seed %d: undoing everything gave %q", seed, b.Text())
		}
		if b.Modified() {
			t.Fatalf("seed %d: fully undone buffer reports modified", seed)
		}
		for ; steps > 0; steps-- {
			b.Redo()
		}
		if b.Text() != final {
			t.Fatalf("seed %d: redoing everything gave\n%q\nwant\n%q", seed, b.Text(), final)
		}
		if !slices.Equal(shadow, bufLines(b)) {
			t.Fatalf("seed %d: change events drifted during undo/redo", seed)
		}
	}
}

func TestSingleKeyEditsOnLargeFileDoNotCopyTheDocument(t *testing.T) {
	const lines = 50_000
	b := newBuf(strings.Repeat("some markdown text on a line\n", lines))
	caret(b, lines/2, 4)

	allocs := testing.AllocsPerRun(200, func() { b.Type("x") })
	if allocs > 20 {
		t.Fatalf("typing one character made %v allocations", allocs)
	}
	var before, after testingMem
	before.read()
	for i := 0; i < 200; i++ {
		b.Type("y")
	}
	after.read()
	if per := (after.bytes - before.bytes) / 200; per > 16<<10 {
		t.Fatalf("typing one character allocated %d bytes", per)
	}
}

func TestByteOrderMarkStaysOutOfTheTextAndReturnsOnSave(t *testing.T) {
	b := newBuf("\uFEFF# title\r\nbody")
	if b.Line(0) != "# title" || !b.HasByteOrderMark() {
		t.Fatalf("first line = %q, mark = %v", b.Line(0), b.HasByteOrderMark())
	}
	caret(b, 0, 0)
	b.Type("x")
	wantText(t, b, "x# title\r\nbody")
	if got := string(b.Bytes()); got != "\uFEFFx# title\r\nbody" {
		t.Fatalf("bytes = %q", got)
	}
	b.Load([]byte("plain"))
	if b.HasByteOrderMark() || string(b.Bytes()) != "plain" {
		t.Fatalf("a reload without the mark still writes one: %q", b.Bytes())
	}
	inner := newBuf("a\uFEFFb")
	if inner.HasByteOrderMark() || string(inner.Bytes()) != "a\uFEFFb" {
		t.Fatalf("a mark inside the text must stay text: %q", inner.Bytes())
	}
}

func TestInsertLinesAboveKeepsTheCaretOnItsCharacter(t *testing.T) {
	b := newBuf("one\ntwo")
	caret(b, 1, 2)
	b.InsertLinesAbove("new\r\nlines")
	wantText(t, b, "one\nnew\nlines\ntwo")
	wantSel(t, b, 3, 2, 3, 2)
	b.Undo()
	wantText(t, b, "one\ntwo")
	wantSel(t, b, 1, 2, 1, 2)
	b.Redo()
	wantSel(t, b, 3, 2, 3, 2)
	sel(b, 3, 1, 0, 1)
	b.InsertLinesAbove("top\n")
	wantText(t, b, "top\none\nnew\nlines\ntwo")
	wantSel(t, b, 1, 1, 1, 1)
}

func TestIndentStyleFollowsTheLoadedFile(t *testing.T) {
	soft := Options{TabWidth: 4, IndentWidth: 4}
	hard := Options{TabWidth: 4, IndentWidth: 4, UseTabs: true}
	cases := []struct {
		text string
		opts Options
		tabs bool
	}{
		{"a\n\tb\n\t\tc\n  d\n", soft, true},
		{"a\n  b\n    c\n\td\n", hard, false},
		{"a\nb\n", soft, false},
		{"a\nb\n", hard, true},
		{"a\n\tb\n  c\n", soft, false},
		{"a\n\tb\n  c\n", hard, true},
		{"a\n   \n\tb\n", soft, true},
	}
	for _, c := range cases {
		b := NewFromBytes([]byte(c.text), c.opts)
		if got := b.Options().UseTabs; got != c.tabs {
			t.Errorf("%q with UseTabs=%v: UseTabs = %v, want %v", c.text, c.opts.UseTabs, got, c.tabs)
		}
		flipped := c.opts
		flipped.UseTabs = !flipped.UseTabs
		b.SetOptions(flipped)
		b.SetOptions(c.opts)
		if got := b.Options().UseTabs; got != c.tabs {
			t.Errorf("%q after a settings change: UseTabs = %v, want %v", c.text, got, c.tabs)
		}
	}
	b := NewFromBytes([]byte("top\n\tin\n"), soft)
	caret(b, 1, 3)
	b.Newline()
	b.Tab()
	b.Type("x")
	wantText(t, b, "top\n\tin\n\t\tx\n")
}
