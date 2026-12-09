package pixels

import (
	"slices"
	"strings"
	"testing"
	"time"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
)

func applyChange(old []string, change lineChange) []string {
	return slices.Concat(old[:change.first], change.lines, old[change.last+1:])
}

func TestDiffLinesReplacesTheSmallestRangeAndNeverAnEmptyOne(t *testing.T) {
	cases := []struct {
		name         string
		old, updated string
		first, last  int
	}{
		{"one row", "f a b c d", "f a X c d", 2, 2},
		{"grow at the end", "f a b", "f a b c", 2, 2},
		{"grow in the middle", "f a b", "f a X b", 1, 1},
		{"shrink at the end", "f a b c", "f a", 2, 3},
		{"shrink in the middle", "f a b c", "f a c", 2, 2},
		{"everything", "f a b", "f x y z", 1, 2},
		{"repeated rows grow", "f a a", "f a a a", 2, 2},
		{"repeated rows shrink", "f a a a", "f a a", 3, 3},
	}
	for _, tc := range cases {
		old, updated := strings.Fields(tc.old), strings.Fields(tc.updated)
		change, changed := diffLines(old, updated)
		if !changed {
			t.Fatalf("%s: no change reported", tc.name)
		}
		if change.first > change.last || change.first < 1 {
			t.Fatalf("%s: range %d..%d is empty or touches the fence", tc.name, change.first, change.last)
		}
		if got := applyChange(old, change); !slices.Equal(got, updated) {
			t.Fatalf("%s: applying %+v gives %v, want %v", tc.name, change, got, updated)
		}
		if change.first != tc.first || change.last != tc.last {
			t.Errorf("%s: range %d..%d, want %d..%d", tc.name, change.first, change.last, tc.first, tc.last)
		}
	}
	if _, changed := diffLines(strings.Fields("f a b"), strings.Fields("f a b")); changed {
		t.Fatal("identical lines report a change")
	}
}

func TestKeptBodyLeavesEveryUntouchedHeaderLineByteForByte(t *testing.T) {
	block := px.Block{Indent: 2, Prefix: "  ", Fence: "```", Closed: true}
	old := []string{"  title: Heart", "  size:  3x1", "  palette: ", "    .: transparent", "    r:  #e40303 red", "  author: nobody", "  ---", "  r.r "}
	canvas, err := px.ParseLines(unindented(block, old))
	if err != nil {
		t.Fatal(err)
	}
	if got := keptBody(block, old, canvas); !slices.Equal(got, old) {
		t.Fatalf("an unchanged drawing was rewritten:\n%q", got)
	}
	canvas.Set(1, 0, 1)
	want := slices.Concat(old[:7], []string{"  rrr"})
	if got := keptBody(block, old, canvas); !slices.Equal(got, want) {
		t.Fatalf("painting a pixel rewrote the header:\n%q", got)
	}
	canvas.SetColour(1, theme.RGB(0, 0xFF, 0))
	want[4] = "    r: #00FF00 red"
	if got := keptBody(block, old, canvas); !slices.Equal(got, want) {
		t.Fatalf("recolouring must rewrite one palette line and keep the order of the others:\n%q", got)
	}
	canvas.Resize(4, 2, px.AnchorTopLeft)
	want = []string{"  title: Heart", "  size: 4x2", "  palette: ", "    .: transparent", "    r: #00FF00 red", "  author: nobody", "  ---", "  rrr.", "  ...."}
	if got := keptBody(block, old, canvas); !slices.Equal(got, want) {
		t.Fatalf("resizing must rewrite the size line where it stands:\n%q", got)
	}
	bare := []string{"r.r"}
	loose, _ := px.ParseLines(bare)
	if got := keptBody(px.Block{}, bare, loose); !slices.Equal(got, px.FormatLines(loose)) {
		t.Fatalf("a body without a header separator was not replaced:\n%q", got)
	}
}

func TestParseSize(t *testing.T) {
	good := map[string][2]int{"16x16": {16, 16}, " 8 X 12 ": {8, 12}, "32×24": {32, 24}, "9*5": {9, 5}, "10,4": {10, 4}, "24": {24, 24}}
	for text, want := range good {
		w, h, ok := parseSize(text)
		if !ok || w != want[0] || h != want[1] {
			t.Errorf("parseSize(%q) = %d, %d, %v", text, w, h, ok)
		}
	}
	for _, text := range []string{"", "x", "8x", "x8", "axb", "8x8x8", "-4x4", "1.5x2", "99999x2"} {
		if w, h, ok := parseSize(text); ok {
			t.Errorf("parseSize(%q) accepted %dx%d", text, w, h)
		}
	}
}

func TestConstrain(t *testing.T) {
	from := px.Point{X: 4, Y: 4}
	cases := []struct {
		tool tool
		to   px.Point
		want px.Point
	}{
		{toolRectangle, px.Point{X: 9, Y: 6}, px.Point{X: 9, Y: 9}},
		{toolEllipse, px.Point{X: 1, Y: 6}, px.Point{X: 1, Y: 7}},
		{toolRectangle, px.Point{X: 2, Y: 0}, px.Point{X: 0, Y: 0}},
		{toolLine, px.Point{X: 12, Y: 5}, px.Point{X: 12, Y: 4}},
		{toolLine, px.Point{X: 5, Y: 0}, px.Point{X: 4, Y: 0}},
		{toolLine, px.Point{X: 8, Y: 7}, px.Point{X: 8, Y: 8}},
		{toolLine, px.Point{X: 1, Y: 7}, px.Point{X: 1, Y: 7}},
		{toolLine, from, from},
	}
	for _, tc := range cases {
		if got := constrain(tc.tool, from, tc.to); got != tc.want {
			t.Errorf("constrain(%v, %v, %v) = %v, want %v", tc.tool, from, tc.to, got, tc.want)
		}
	}
}

func TestZoomHelpers(t *testing.T) {
	if got := fitZoom(8, 6, 72, 28); got != 8 {
		t.Errorf("an 8x6 drawing in 72x28 cells fits at %d, want 8", got)
	}
	if got := fitZoom(128, 128, 72, 28); got != 1 {
		t.Errorf("a 128x128 drawing fits at %d, want 1", got)
	}
	if got := fitZoom(1, 1, 72, 28); got != 16 {
		t.Errorf("a single pixel fits at %d, want 16", got)
	}
	steps := []int{1}
	for steps[len(steps)-1] != nextZoom(steps[len(steps)-1], 1) {
		steps = append(steps, nextZoom(steps[len(steps)-1], 1))
	}
	if !slices.Equal(steps, zoomLevels) {
		t.Errorf("zooming in walks %v, want %v", steps, zoomLevels)
	}
	if nextZoom(1, -1) != 1 || nextZoom(16, 1) != 16 || nextZoom(7, 1) != 2 {
		t.Error("zoom steps do not clamp at the ends or recover from an unknown level")
	}
	for _, tc := range [][4]int{{0, 8, 20, -6}, {-3, 8, 8, 0}, {5, 100, 20, 5}, {95, 100, 20, 80}, {-9, 100, 20, 0}} {
		if got := settleAxis(tc[0], tc[1], tc[2]); got != tc[3] {
			t.Errorf("settleAxis(%d, %d, %d) = %d, want %d", tc[0], tc[1], tc[2], got, tc[3])
		}
	}
}

func TestParseClipAcceptsFencedAndBareDrawingsOnly(t *testing.T) {
	canvas := px.New(2, 2)
	canvas.Set(1, 0, 1)
	fenced := clipText(canvas)
	for name, text := range map[string]string{
		"fenced":  fenced,
		"windows": strings.ReplaceAll(fenced, "\n", "\r\n"),
		"bare":    strings.Join(px.FormatLines(canvas), "\n"),
		"quoted":  "Look:\n\n" + fenced + "\nBye\n",
	} {
		got, ok := parseClip(text)
		if !ok || got.Width() != 2 || got.Height() != 2 || got.At(1, 0) != 1 || got.At(0, 0) != canvas.At(0, 0) {
			t.Errorf("%s clipboard text did not parse back", name)
		}
	}
	for _, text := range []string{"", "hello", "a.b\n.a.\n", "```pixels\n```\n", "size: 2x2\n---\nzz\nzz\n"} {
		if _, ok := parseClip(text); ok {
			t.Errorf("parseClip(%q) accepted text that is not a drawing", text)
		}
	}
}

func TestStateMemoryRestoresAFloatingSelection(t *testing.T) {
	canvas := px.New(4, 4)
	canvas.Set(0, 0, 1)
	ed := px.NewEditor(canvas)
	ed.Select(px.Rect{X: 0, Y: 0, W: 1, H: 1})
	ed.MoveSelection(2, 2)
	if !ed.IsFloating() {
		t.Fatal("moving a selection did not float it")
	}
	body := px.FormatLines(ed.Composite())
	memory := &stateMemory{states: map[uint64]memento{}}
	memory.remember(body, ed)
	ed.MoveSelection(1, 0)
	recalled, known := memory.recall(body)
	if !known {
		t.Fatal("the remembered state is gone")
	}
	if !recalled.IsFloating() || recalled.Selection() != (px.Rect{X: 2, Y: 2, W: 1, H: 1}) {
		t.Fatalf("recalled selection %v, floating %v", recalled.Selection(), recalled.IsFloating())
	}
	if !slices.Equal(px.FormatLines(recalled.Composite()), body) {
		t.Fatal("the recalled drawing differs from the remembered text")
	}
	recalled.MoveSelection(-2, -2)
	if again, _ := memory.recall(body); again.Selection() != (px.Rect{X: 2, Y: 2, W: 1, H: 1}) {
		t.Fatal("using a recalled editor changed the memory")
	}
	if _, known := memory.recall([]string{"other"}); known {
		t.Fatal("an unknown body was recalled")
	}
	for i := 0; i < 600; i++ {
		memory.remember([]string{strings.Repeat("x", i)}, ed)
	}
	if len(memory.states) > 256 || len(memory.order) != len(memory.states) {
		t.Fatalf("the memory holds %d states and %d keys", len(memory.states), len(memory.order))
	}
}

func TestProblemAnnotations(t *testing.T) {
	if got := moreProblems(`"z" is not in the palette`); got != `"z" is not in the palette (+1 more)` {
		t.Errorf("first repeat: %q", got)
	}
	if got := moreProblems(`"z" is not in the palette (+1 more)`); got != `"z" is not in the palette (+2 more)` {
		t.Errorf("second repeat: %q", got)
	}
	if start, end := problemSpan("  ..é.z", "..é.z", 3); start != 4 || end != 6 {
		t.Errorf("a two byte pixel spans %d..%d, want 4..6", start, end)
	}
	if start, end := problemSpan("  ..z", "..z", 9); start != 0 || end != 5 {
		t.Errorf("a column past the row spans %d..%d, want the whole line", start, end)
	}
	if problemLine(px.ParseError{Line: 99}, 10, 8) != 0 || problemLine(px.ParseError{Line: 3}, 10, 8) != 3 || problemLine(px.ParseError{}, 10, 8) != 0 {
		t.Error("problems outside the block must land on the fence line")
	}
}

func TestSwatchAndRowSpans(t *testing.T) {
	spans := swatchSpans("  r: #E40303 red", 2, 4.5)
	if len(spans) != 1 || spans[0].Start != 7 || spans[0].End != 14 || spans[0].Style == nil {
		t.Fatalf("swatch spans %+v", spans)
	}
	for _, text := range []string{"size: 8x8", "  .: transparent", "  r: #E4030 red", "# heading"} {
		if spans := swatchSpans(text, 0, 4.5); spans != nil {
			t.Errorf("swatchSpans(%q) = %+v", text, spans)
		}
	}
	colours := map[rune]px.RGB{'r': theme.RGB(255, 0, 0), 'g': theme.RGB(0, 255, 0), 'é': theme.RGB(0, 0, 255)}
	rows := rowSpans(".rr.gé.r", 2, colours, 4.5)
	want := [][2]int{{3, 5}, {6, 7}, {7, 9}, {10, 11}}
	if len(rows) != len(want) {
		t.Fatalf("row spans %+v", rows)
	}
	for i, span := range rows {
		if span.Start != want[i][0] || span.End != want[i][1] {
			t.Errorf("span %d covers %d..%d, want %d..%d", i, span.Start, span.End, want[i][0], want[i][1])
		}
	}
}

func TestWritingALargeDrawingThroughIsInstant(t *testing.T) {
	canvas := px.New(128, 128)
	old := slices.Concat([]string{"```pixels"}, px.FormatLines(canvas))
	ed := px.NewEditor(canvas)
	memory := &stateMemory{states: map[uint64]memento{}}
	began := time.Now()
	const rounds = 50
	for i := 0; i < rounds; i++ {
		canvas.Set(i, 64, 1)
		body := keptBody(px.Block{}, old[1:], ed.Composite())
		updated := slices.Concat([]string{"```pixels"}, body)
		change, changed := diffLines(old, updated)
		if !changed || change.first != change.last || len(change.lines) != 1 {
			t.Fatalf("one painted pixel rewrites lines %d..%d with %d lines", change.first, change.last, len(change.lines))
		}
		memory.remember(body, ed)
		old = updated
	}
	if each := time.Since(began) / rounds; each > 8*time.Millisecond {
		t.Fatalf("committing a 128x128 drawing takes %v, the budget for a frame is 8ms", each)
	} else {
		t.Logf("committing a 128x128 drawing: %v", each)
	}
}
