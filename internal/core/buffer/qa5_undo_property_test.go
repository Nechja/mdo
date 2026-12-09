package buffer

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func qa5Original(rng *rand.Rand) string {
	parts := []string{"plain", "é", "é", "👨‍👩‍👧", "🇳🇴", "日本語", "\t", "  ", "**b**", "[[x]]", "- [ ] ", "ß", "İ", ""}
	var sb strings.Builder
	if rng.Intn(4) == 0 {
		sb.WriteString("\ufeff")
	}
	lines := 1 + rng.Intn(12)
	for range lines {
		for range rng.Intn(5) {
			sb.WriteString(parts[rng.Intn(len(parts))])
		}
		switch rng.Intn(3) {
		case 0:
			sb.WriteString("\r\n")
		default:
			sb.WriteString("\n")
		}
	}
	if rng.Intn(3) == 0 {
		sb.WriteString("no newline at end")
	}
	return sb.String()
}

func TestQA5RandomEditsUndoToOriginalBytesAndRedoStepByStep(t *testing.T) {
	pieces := []string{"a", "\n", "x\ny", "\r\n", "👨‍👩‍👧", "́", "é", "日本", "🇳🇴", "\t", "", "**", "line one\nline two\n"}
	regexes := []string{`^`, `$`, `\b`, `x*`, `[a-z]+`, `(?s)a.*?\n`, `\n\n`, `e\x{301}`}
	for seed := int64(0); seed < 150; seed++ {
		rng := rand.New(rand.NewSource(seed))
		original := qa5Original(rng)
		b := NewFromBytes([]byte(original), Options{TabWidth: 4, IndentWidth: 4})
		want := string(b.Bytes())
		if want != original {
			t.Fatalf("seed %d: load/save round trip changed bytes:\n%q\n%q", seed, original, want)
		}
		shadow := bufLines(b)
		b.OnChange(func(c Change) { shadow = applyChange(shadow, b, c) })
		pos := func() Pos {
			l := rng.Intn(b.LineCount())
			return b.Clamp(Pos{l, rng.Intn(len(b.Line(l)) + 1)})
		}
		ordered := func() (Pos, Pos) {
			x, y := pos(), pos()
			if y.Before(x) {
				x, y = y, x
			}
			return x, y
		}
		piece := func() string { return pieces[rng.Intn(len(pieces))] }
		ops := []func(){
			func() { b.Type(piece()) },
			func() { b.InsertText(piece() + piece()) },
			func() { b.Newline() },
			func() { b.Backspace() },
			func() { b.Delete() },
			func() { b.DeleteWordLeft() },
			func() { b.DeleteLines() },
			func() { b.MoveLinesDown() },
			func() { b.DuplicateLines() },
			func() { b.InsertLinesAbove(piece()) },
			func() {
				x, y := ordered()
				b.SetSelection(Selection{x, y})
				b.DeleteSelection()
			},
			func() {
				x, y := ordered()
				if err := b.ReplaceRange(x, y, piece()); err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
			},
			func() {
				var edits []Edit
				last := Pos{}
				for range 1 + rng.Intn(4) {
					x, y := ordered()
					if x.Before(last) {
						continue
					}
					edits = append(edits, Edit{Range: Range{x, y}, Text: piece()})
					last = y
				}
				_ = b.ApplyEdits(edits)
			},
			func() {
				q, err := Compile(regexes[rng.Intn(len(regexes))], FindOptions{Regex: true, Case: CaseMode(rng.Intn(3))})
				if err != nil {
					t.Fatalf("seed %d: %v", seed, err)
				}
				b.ReplaceAll(q, piece())
			},
			func() {
				q, _ := Compile(regexes[rng.Intn(len(regexes))], FindOptions{Regex: true})
				x, y := ordered()
				b.ReplaceAllIn(q, "<$0>", Range{x, y})
			},
			func() {
				first := rng.Intn(b.LineCount())
				last := first + rng.Intn(b.LineCount()-first)
				var lines []string
				var from []int
				for l := last; l >= first; l-- {
					lines = append(lines, b.Line(l))
					from = append(from, l)
				}
				_ = b.RearrangeLines(first, last, lines, from, b.Selection())
			},
			func() { b.MoveTo(pos(), rng.Intn(2) == 0) },
			func() { b.BreakUndo() },
		}
		for i := 0; i < 120; i++ {
			ops[rng.Intn(len(ops))]()
			for _, p := range []Pos{b.Selection().Anchor, b.Selection().Head} {
				if p != b.Clamp(p) {
					t.Fatalf("seed %d step %d: selection %+v off a cluster boundary", seed, i, p)
				}
			}
		}
		final := string(b.Bytes())
		var trail []string
		for b.Undo() {
			trail = append(trail, string(b.Bytes()))
			if s := b.Selection(); s.Head != b.Clamp(s.Head) || s.Anchor != b.Clamp(s.Anchor) {
				t.Fatalf("seed %d: undo left selection %+v outside the text", seed, s)
			}
		}
		if got := string(b.Bytes()); got != original {
			t.Fatalf("seed %d: undoing everything gave\n%q\nwant\n%q", seed, got, original)
		}
		if b.Modified() {
			t.Fatalf("seed %d: fully undone buffer is modified", seed)
		}
		slices.Reverse(trail)
		for i := 1; i < len(trail); i++ {
			if !b.Redo() {
				t.Fatalf("seed %d: redo stopped after %d of %d steps", seed, i-1, len(trail))
			}
			if got := string(b.Bytes()); got != trail[i] {
				t.Fatalf("seed %d: redo step %d gave\n%q\nwant\n%q", seed, i, got, trail[i])
			}
		}
		if len(trail) > 0 && !b.Redo() {
			t.Fatalf("seed %d: last redo missing", seed)
		}
		if got := string(b.Bytes()); got != final {
			t.Fatalf("seed %d: redoing everything gave\n%q\nwant\n%q", seed, got, final)
		}
		if b.Redo() {
			t.Fatalf("seed %d: redo past the final state", seed)
		}
		if !slices.Equal(shadow, bufLines(b)) {
			t.Fatalf("seed %d: change events drifted from the text", seed)
		}
	}
}
