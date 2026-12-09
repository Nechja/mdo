package buffer

import (
	"math/rand"
	"strings"
	"testing"
)

func TestMixedLineEndingsRoundTripByteExact(t *testing.T) {
	for _, in := range []string{
		"a\r\nb\nc\r\n",
		"a\nb\r\nc",
		"\r\n\n\r\n\n",
		"x\n\r\n",
		"a\r\nb\r\nc\nd\r\n",
	} {
		b := newBuf(in)
		if got := string(b.Bytes()); got != in {
			t.Errorf("round trip of %q gave %q", in, got)
		}
		if !b.MixedLineEndings() {
			t.Errorf("%q not reported as mixed", in)
		}
	}
	if newBuf("a\r\nb\r\n").MixedLineEndings() || newBuf("a\nb").MixedLineEndings() {
		t.Fatal("pure files reported as mixed")
	}
}

func TestEditingAMixedFileKeepsUntouchedEndings(t *testing.T) {
	b := newBuf("one\r\ntwo\nthree\nfour\r\n")
	caret(b, 1, 3)
	b.Type("!")
	wantText(t, b, "one\r\ntwo!\nthree\nfour\r\n")

	caret(b, 0, 3)
	b.Newline()
	b.Type("new")
	wantText(t, b, "one\r\nnew\ntwo!\nthree\nfour\r\n")

	caret(b, 2, 0)
	b.InsertText("p1\r\np2\n")
	wantText(t, b, "one\r\nnew\np1\np2\ntwo!\nthree\nfour\r\n")

	caret(b, 5, 0)
	b.Backspace()
	wantText(t, b, "one\r\nnew\np1\np2\ntwo!three\nfour\r\n")
}

func TestDominantEndingOfACRLFMajorityFileIsUsedForNewLines(t *testing.T) {
	b := newBuf("a\r\nb\r\nc\nd")
	caret(b, 3, 1)
	b.Newline()
	b.Type("e")
	wantText(t, b, "a\r\nb\r\nc\nd\r\ne")
	if b.LineEnding() != CRLF {
		t.Fatalf("dominant = %v", b.LineEnding())
	}
}

func TestUndoRestoresMixedEndingsByteExact(t *testing.T) {
	in := "a\r\nb\nc\r\nd\ne"
	b := newBuf(in)
	sel(b, 0, 1, 3, 1)
	b.DeleteSelection()
	wantText(t, b, "a\ne")
	b.Undo()
	wantText(t, b, in)
	b.Redo()
	wantText(t, b, "a\ne")
	b.Undo()
	caret(b, 1, 0)
	b.DeleteLines()
	b.MoveLinesDown()
	b.Undo()
	b.Undo()
	wantText(t, b, in)
}

func TestSetLineEndingNormalisesAMixedFile(t *testing.T) {
	b := newBuf("a\r\nb\nc\n")
	b.SetLineEnding(LF)
	wantText(t, b, "a\nb\nc\n")
	if !b.Modified() || b.MixedLineEndings() {
		t.Fatal("normalising a mixed file must mark it modified and unmix it")
	}
}

func TestRandomEditsOnMixedFileUndoToOriginalBytes(t *testing.T) {
	for seed := int64(1); seed <= 40; seed++ {
		r := rand.New(rand.NewSource(seed))
		var sb strings.Builder
		for range 30 {
			sb.WriteString(strings.Repeat("w", r.Intn(6)))
			if r.Intn(2) == 0 {
				sb.WriteString("\r\n")
			} else {
				sb.WriteString("\n")
			}
		}
		in := sb.String()
		b := newBuf(in)
		for range 60 {
			n := b.LineCount()
			p := Pos{r.Intn(n), 0}
			p.Col = r.Intn(len(b.Line(p.Line)) + 1)
			q := Pos{r.Intn(n), 0}
			q.Col = r.Intn(len(b.Line(q.Line)) + 1)
			b.SetSelection(Selection{p, q})
			switch r.Intn(5) {
			case 0:
				b.DeleteSelection()
			case 1:
				b.InsertText("x\ny")
			case 2:
				b.Newline()
			case 3:
				b.MoveLinesUp()
			default:
				b.Backspace()
			}
		}
		final := string(b.Bytes())
		for b.Undo() {
		}
		if got := string(b.Bytes()); got != in {
			t.Fatalf("seed %d: undoing everything gave\n%q\nwant\n%q", seed, got, in)
		}
		for b.Redo() {
		}
		if got := string(b.Bytes()); got != final {
			t.Fatalf("seed %d: redoing everything gave\n%q\nwant\n%q", seed, got, final)
		}
	}
}

func TestMovedAndDuplicatedLinesCarryTheirOwnEndings(t *testing.T) {
	b := newBuf("a\r\nb\nc\n")
	caret(b, 0, 0)
	b.MoveLinesDown()
	wantText(t, b, "b\na\r\nc\n")
	b.MoveLinesDown()
	wantText(t, b, "b\nc\na\r\n")
	b.MoveLinesUp()
	wantText(t, b, "b\na\r\nc\n")
	b.Undo()
	b.Redo()
	wantText(t, b, "b\na\r\nc\n")
	b.DuplicateLines()
	wantText(t, b, "b\na\r\na\r\nc\n")
	b.Undo()
	b.Undo()
	b.Undo()
	b.Undo()
	wantText(t, b, "a\r\nb\nc\n")
}

func TestUndoAfterConvertingLineEndingsDoesNotResurrectOldOnes(t *testing.T) {
	b := newBuf("a\r\nb\nc\r\nd\n")
	sel(b, 0, 1, 2, 1)
	b.DeleteSelection()
	b.SetLineEnding(LF)
	b.Undo()
	wantText(t, b, "a\nb\nc\nd\n")
	b.Redo()
	b.Undo()
	wantText(t, b, "a\nb\nc\nd\n")
}

func TestSingleKeyEditsOnALargeMixedFileStayCheap(t *testing.T) {
	const lines = 50_000
	var sb strings.Builder
	for i := range lines {
		sb.WriteString("some markdown text on a line")
		if i%2 == 0 {
			sb.WriteString("\r\n")
		} else {
			sb.WriteString("\n")
		}
	}
	b := newBuf(sb.String())
	caret(b, lines/2, 4)
	if allocs := testing.AllocsPerRun(200, func() { b.Type("x") }); allocs > 20 {
		t.Fatalf("typing one character made %v allocations", allocs)
	}
	caret(b, lines/2, 0)
	if allocs := testing.AllocsPerRun(50, func() { b.Newline(); b.Backspace() }); allocs > 60 {
		t.Fatalf("splitting and joining a line made %v allocations", allocs)
	}
}

func TestRearrangeLinesCarriesEachLinesEnding(t *testing.T) {
	b := newBuf("1. a\r\n2. b\nc\r\n")
	if err := b.RearrangeLines(0, 1, []string{"1. b", "2. a"}, []int{1, 0}, Selection{Pos{1, 4}, Pos{1, 4}}); err != nil {
		t.Fatal(err)
	}
	wantText(t, b, "1. b\n2. a\r\nc\r\n")
	if b.Cursor() != (Pos{1, 4}) {
		t.Fatalf("cursor = %v", b.Cursor())
	}
	b.Undo()
	wantText(t, b, "1. a\r\n2. b\nc\r\n")
	b.Redo()
	wantText(t, b, "1. b\n2. a\r\nc\r\n")
	if b.RearrangeLines(0, 1, []string{"x\ny", "z"}, []int{0, 1}, Selection{}) == nil {
		t.Fatal("a line containing a break was accepted")
	}
}
