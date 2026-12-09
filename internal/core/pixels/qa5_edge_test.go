package pixels

import (
	"bytes"
	"strings"
	"testing"
)

func TestTheSmallestAndLargestEditableCanvasesRoundTrip(t *testing.T) {
	for _, side := range []int{1, 256} {
		c := New(side, side)
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				if (x*7+y*3)%5 == 0 {
					c.Set(x, y, uint8(1+(x+y)%3))
				}
			}
		}
		text := Format(c)
		back, err := Parse(text)
		if err != nil || !back.Equal(c) || Format(back) == "" || Format(back) != text {
			t.Fatalf("%dx%d does not round trip: %v", side, side, err)
		}
	}
}

func TestMalformedBlocksStillOpenAndSayWhatIsWrong(t *testing.T) {
	cases := []struct {
		name, body, want, problem string
	}{
		{"duplicate key", "size: 3x1\npalette:\n  r: #FF0000\n  r: #00FF00\n---\nrrr", "rrr", "defined twice"},
		{"duplicate colour", "size: 2x1\npalette:\n  r: #FF0000\n  s: #FF0000\n---\nrs", "rs", ""},
		{"ragged rows", "size: 3x3\npalette:\n  r: #FF0000\n---\nr\nrrrrr\nrr", "r....\nrrrrr\nrr...", ""},
		{"tab in a row", "size: 3x1\npalette:\n  r: #FF0000\n---\nr\tr", "r.r", "\"\\t\" is not in the palette"},
		{"crlf", "size: 2x2\r\npalette:\r\n  r: #FF0000\r\n---\r\nr.\r\n.r\r\n", "r.\n.r", ""},
	}
	for _, c := range cases {
		canvas, err := Parse(c.body)
		if canvas == nil {
			t.Fatalf("%s: no canvas (%v)", c.name, err)
		}
		lines := FormatLines(canvas)
		rows := lines[len(lines)-canvas.Height():]
		if got := strings.Join(rows, "\n"); got != c.want {
			t.Errorf("%s: rows\n%s\nwant\n%s", c.name, got, c.want)
		}
		switch {
		case c.problem == "" && err != nil:
			t.Errorf("%s: unexpected problem %v", c.name, err)
		case c.problem != "" && (err == nil || !strings.Contains(err.Error(), c.problem)):
			t.Errorf("%s: problem %v, want %q", c.name, err, c.problem)
		}
	}
}

func TestFillOnALargeCanvasWithDiagonalGapsStaysInItsCell(t *testing.T) {
	c := New(256, 256)
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			if (x+y)%7 == 0 {
				c.Set(x, y, 1)
			}
		}
	}
	region := c.FloodFill(Point{1, 0}, 2, FillOptions{})
	if region != (Rect{X: 0, Y: 0, W: 6, H: 6}) && region.W > 7 {
		t.Fatalf("the fill leaked through diagonal gaps: %+v", region)
	}
	for y := 0; y < 256; y++ {
		for x := 0; x < 256; x++ {
			if c.At(x, y) == 2 && x+y >= 7 {
				t.Fatalf("pixel %d,%d was filled across the diagonal wall", x, y)
			}
		}
	}
}

func TestTenThousandStrokesKeepHistoryBoundedAndUndoable(t *testing.T) {
	e := NewEditor(New(256, 256))
	for i := 0; i < 10000; i++ {
		e.BeginStroke()
		e.Stroke(Point{i % 256, (i / 256) % 256}, Point{(i * 7) % 256, (i * 3) % 256}, Brush{Size: 2}, Symmetry{}, uint8(1+i%3))
		e.EndStroke()
	}
	if e.UndoDepth() > DefaultHistorySteps || e.HistoryBytes() > DefaultHistoryBytes {
		t.Fatalf("history holds %d steps in %d bytes", e.UndoDepth(), e.HistoryBytes())
	}
	undone := 0
	for e.CanUndo() {
		if _, ok := e.Undo(); !ok {
			break
		}
		undone++
	}
	if undone != DefaultHistorySteps {
		t.Fatalf("undid %d steps, want %d", undone, DefaultHistorySteps)
	}
}

func TestPNGExportImportExportIsByteForByte(t *testing.T) {
	c := New(37, 23)
	for y := 0; y < 23; y++ {
		for x := 0; x < 37; x++ {
			c.Set(x, y, uint8((x*y)%c.PaletteSize()))
		}
	}
	first, err := EncodePNG(c, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, options := range []ImportOptions{{}, {MaxColours: 16}, {Palette: c.Palette()}} {
		back, err := ImportPNG(first, options)
		if err != nil {
			t.Fatal(err)
		}
		second, err := EncodePNG(back, 1)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first, second) {
			t.Fatalf("round trip with %+v changed the PNG bytes", options)
		}
	}
	scaled, _ := EncodePNG(c, 3)
	back, err := ImportPNG(scaled, ImportOptions{Width: 37})
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := EncodePNG(back, 1); !bytes.Equal(again, first) {
		t.Fatal("a 3x export imported at its original width is the same picture")
	}
}
