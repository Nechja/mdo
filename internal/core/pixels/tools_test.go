package pixels

import (
	"mdoffice/internal/core/theme"
	"slices"
	"sort"
	"testing"
)

const (
	testRed   = uint8(6)
	testBlue  = uint8(12)
	testBlack = uint8(1)
)

func sortedPoints(points []Point) []Point {
	sorted := slices.Clone(points)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Y != sorted[j].Y {
			return sorted[i].Y < sorted[j].Y
		}
		return sorted[i].X < sorted[j].X
	})
	return sorted
}

func drawing(t *testing.T, rows ...string) *Canvas {
	t.Helper()
	body := "---\n"
	for _, row := range rows {
		body += row + "\n"
	}
	canvas, err := Parse(body)
	if err != nil {
		t.Fatal(err)
	}
	return canvas
}

func rowsOf(c *Canvas) []string {
	lines := FormatLines(c)
	return lines[len(lines)-c.Height():]
}

func expectRows(t *testing.T, c *Canvas, rows ...string) {
	t.Helper()
	if got := rowsOf(c); !slices.Equal(got, rows) {
		t.Fatalf("drawing is\n%s\nwant\n%s", joinRows(got), joinRows(rows))
	}
}

func joinRows(rows []string) string {
	text := ""
	for _, row := range rows {
		text += row + "\n"
	}
	return text
}

func TestLineCoversKnownPixels(t *testing.T) {
	got := sortedPoints(LinePoints(Point{0, 0}, Point{3, 1}))
	want := []Point{{0, 0}, {1, 0}, {2, 1}, {3, 1}}
	if !slices.Equal(got, want) {
		t.Fatalf("line = %v, want %v", got, want)
	}
	if steep := LinePoints(Point{2, 5}, Point{2, 1}); len(steep) != 5 {
		t.Fatalf("vertical line has %d pixels", len(steep))
	}
}

func TestLineIsTheSameInBothDirections(t *testing.T) {
	for ax := -3; ax <= 9; ax += 2 {
		for ay := -4; ay <= 9; ay += 3 {
			for bx := -2; bx <= 9; bx++ {
				for by := -2; by <= 9; by++ {
					a, b := Point{ax, ay}, Point{bx, by}
					forward, backward := sortedPoints(LinePoints(a, b)), sortedPoints(LinePoints(b, a))
					if !slices.Equal(forward, backward) {
						t.Fatalf("line %v-%v differs by direction", a, b)
					}
					if len(forward) != max(abs(bx-ax), abs(by-ay))+1 {
						t.Fatalf("line %v-%v has %d pixels", a, b, len(forward))
					}
				}
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestRectangleOutlineAndFill(t *testing.T) {
	canvas := drawing(t, "......", "......", "......", "......")
	changed := canvas.DrawShape(Shape{Kind: RectangleShape, From: Point{4, 3}, To: Point{1, 1}, Brush: Brush{Size: 1}}, 6)
	expectRows(t, canvas, "......", ".rrrr.", ".r..r.", ".rrrr.")
	if changed != (Rect{1, 1, 4, 3}) {
		t.Fatalf("changed = %+v", changed)
	}
	canvas.DrawShape(Shape{Kind: RectangleShape, From: Point{0, 0}, To: Point{2, 1}, Filled: true}, 12)
	expectRows(t, canvas, "bbb...", "bbbrr.", ".r..r.", ".rrrr.")
}

func TestShapeDraggedOutsideCanvasIsClipped(t *testing.T) {
	canvas := drawing(t, "....", "....", "....")
	changed := canvas.DrawShape(Shape{Kind: RectangleShape, From: Point{-900000, -5}, To: Point{2, 1}, Brush: Brush{Size: 1}}, 6)
	expectRows(t, canvas, "..r.", "rrr.", "....")
	if changed != (Rect{0, 0, 3, 2}) {
		t.Fatalf("changed = %+v", changed)
	}
	if huge := canvas.DrawShape(Shape{Kind: EllipseShape, From: Point{-1 << 40, -1 << 40}, To: Point{1 << 40, 1 << 40}, Filled: true}, 6); huge != (Rect{0, 0, 4, 3}) {
		t.Fatalf("huge ellipse changed %+v", huge)
	}
}

func TestEllipseKnownSmallCases(t *testing.T) {
	cases := []struct {
		w, h   int
		filled bool
		rows   []string
	}{
		{1, 1, false, []string{"r"}},
		{2, 2, false, []string{"rr", "rr"}},
		{3, 3, false, []string{".r.", "r.r", ".r."}},
		{4, 4, false, []string{".rr.", "r..r", "r..r", ".rr."}},
		{4, 4, true, []string{".rr.", "rrrr", "rrrr", ".rr."}},
		{5, 5, false, []string{".rrr.", "r...r", "r...r", "r...r", ".rrr."}},
		{6, 3, false, []string{".rrrr.", "r....r", ".rrrr."}},
		{7, 4, true, []string{".rrrrr.", "rrrrrrr", "rrrrrrr", ".rrrrr."}},
		{2, 8, true, []string{"rr", "rr", "rr", "rr", "rr", "rr", "rr", "rr"}},
		{8, 8, false, []string{"..rrrr..", ".r....r.", "r......r", "r......r", "r......r", "r......r", ".r....r.", "..rrrr.."}},
	}
	for _, tc := range cases {
		canvas := NewWithPalette(tc.w, tc.h, []PaletteEntry{{Key: '.', Transparent: true}, {Key: 'r', Colour: theme.RGB(255, 0, 0)}})
		canvas.DrawShape(Shape{Kind: EllipseShape, From: Point{0, 0}, To: Point{tc.w - 1, tc.h - 1}, Filled: tc.filled, Brush: Brush{Size: 1}}, 1)
		if got := rowsOf(canvas); !slices.Equal(got, tc.rows) {
			t.Errorf("%dx%d filled=%v:\n%s", tc.w, tc.h, tc.filled, joinRows(got))
		}
	}
}

func TestEllipseIsSymmetricAndTouchesItsBox(t *testing.T) {
	for w := 1; w <= 23; w++ {
		for h := 1; h <= 23; h++ {
			for _, filled := range []bool{false, true} {
				clip := Rect{0, 0, w + 4, h + 4}
				shape := Shape{Kind: EllipseShape, From: Point{w + 1, 2}, To: Point{2, h + 1}, Filled: filled, Brush: Brush{Size: 1}}
				mask := shape.Mask(clip)
				if mask.Extent() != (Rect{2, 2, w, h}) {
					t.Fatalf("%dx%d filled=%v extent %+v", w, h, filled, mask.Extent())
				}
				for _, p := range mask.Points() {
					mirroredX, mirroredY := Point{w + 3 - p.X, p.Y}, Point{p.X, h + 3 - p.Y}
					if !mask.Has(mirroredX) || !mask.Has(mirroredY) {
						t.Fatalf("%dx%d filled=%v is asymmetric at %v", w, h, filled, p)
					}
				}
				if !filled {
					solid := Shape{Kind: EllipseShape, From: shape.From, To: shape.To, Filled: true}.Mask(clip)
					for _, p := range mask.Points() {
						if !solid.Has(p) {
							t.Fatalf("%dx%d outline pixel %v lies outside the filled ellipse", w, h, p)
						}
					}
				}
			}
		}
	}
}

func TestPreviewMaskMatchesWhatDrawingCommits(t *testing.T) {
	canvas := New(12, 9)
	shape := Shape{Kind: EllipseShape, From: Point{1, 1}, To: Point{9, 7}, Brush: Brush{Size: 2, Shape: RoundBrush}, Symmetry: Symmetry{Horizontal: true}}
	preview := shape.Mask(canvas.Bounds())
	untouched := canvas.Clone()
	if !canvas.Equal(untouched) {
		t.Fatal("computing a preview changed the canvas")
	}
	changed := canvas.DrawShape(shape, testRed)
	if changed != preview.Extent() {
		t.Fatalf("changed %+v, preview extent %+v", changed, preview.Extent())
	}
	for y := 0; y < 9; y++ {
		for x := 0; x < 12; x++ {
			if (canvas.At(x, y) == testRed) != preview.Has(Point{x, y}) {
				t.Fatalf("preview and drawing disagree at %d,%d", x, y)
			}
		}
	}
}

func TestBrushFootprints(t *testing.T) {
	counts := map[Brush]int{
		{1, SquareBrush}: 1, {2, SquareBrush}: 4, {3, SquareBrush}: 9, {4, SquareBrush}: 16,
		{1, RoundBrush}: 1, {2, RoundBrush}: 4, {3, RoundBrush}: 5, {4, RoundBrush}: 12,
		{0, SquareBrush}: 1, {99, SquareBrush}: 16,
	}
	for brush, want := range counts {
		canvas := New(9, 9)
		canvas.DrawStroke(Point{4, 4}, Point{4, 4}, brush, Symmetry{}, testRed)
		if got := canvas.ColourUsage()[testRed]; got != want {
			t.Errorf("brush %+v paints %d pixels, want %d", brush, got, want)
		}
	}
	canvas := drawing(t, ".....", ".....", ".....", ".....", ".....")
	canvas.DrawStroke(Point{2, 2}, Point{2, 2}, Brush{3, RoundBrush}, Symmetry{}, testRed)
	expectRows(t, canvas, ".....", "..r..", ".rrr.", "..r..", ".....")
	canvas.EraseStroke(Point{0, 2}, Point{4, 2}, Brush{1, SquareBrush}, Symmetry{})
	expectRows(t, canvas, ".....", "..r..", ".....", "..r..", ".....")
}

func TestThickStrokeCoversEveryStampAlongTheLine(t *testing.T) {
	canvas := drawing(t, "......", "......", "......", "......")
	changed := canvas.DrawStroke(Point{1, 1}, Point{4, 1}, Brush{2, SquareBrush}, Symmetry{}, testRed)
	expectRows(t, canvas, "......", ".rrrrr", ".rrrrr", "......")
	if changed != (Rect{1, 1, 5, 2}) {
		t.Fatalf("changed = %+v", changed)
	}
}

func TestMirrorDrawing(t *testing.T) {
	canvas := drawing(t, "......", "......", "......", "......", "......")
	changed := canvas.DrawStroke(Point{0, 0}, Point{1, 1}, Brush{Size: 1}, Symmetry{Horizontal: true}, testRed)
	expectRows(t, canvas, "r....r", ".r..r.", "......", "......", "......")
	if changed != (Rect{0, 0, 6, 2}) {
		t.Fatalf("changed = %+v", changed)
	}
	canvas.DrawStroke(Point{2, 0}, Point{2, 0}, Brush{Size: 1}, Symmetry{Horizontal: true, Vertical: true}, testBlue)
	expectRows(t, canvas, "r.bb.r", ".r..r.", "......", "......", "..bb..")
	canvas.DrawStroke(Point{0, 1}, Point{0, 1}, Brush{Size: 1}, Symmetry{Vertical: true}, testBlue)
	expectRows(t, canvas, "r.bb.r", "br..r.", "......", "b.....", "..bb..")
}

func TestFloodFillStopsAtDiagonalWallUnlessDiagonalIsEnabled(t *testing.T) {
	wall := []string{"....k", "...k.", "..k..", ".k...", "k...."}
	canvas := drawing(t, wall...)
	changed := canvas.FloodFill(Point{0, 0}, testRed, FillOptions{})
	expectRows(t, canvas, "rrrrk", "rrrk.", "rrk..", "rk...", "k....")
	if changed != (Rect{0, 0, 4, 4}) {
		t.Fatalf("changed = %+v", changed)
	}
	canvas = drawing(t, wall...)
	canvas.FloodFill(Point{0, 0}, testRed, FillOptions{Diagonal: true})
	expectRows(t, canvas, "rrrrk", "rrrkr", "rrkrr", "rkrrr", "krrrr")
}

func TestFloodFillGlobalReplacesDisconnectedAreasOnly(t *testing.T) {
	canvas := drawing(t, "b.k.b", "..k..", "kkkkk", "b.k.r")
	canvas.FloodFill(Point{0, 0}, testRed, FillOptions{Global: true})
	expectRows(t, canvas, "r.k.r", "..k..", "kkkkk", "r.k.r")
	canvas.FloodFill(Point{1, 0}, testBlue, FillOptions{})
	expectRows(t, canvas, "rbk.r", "bbk..", "kkkkk", "r.k.r")
	if again := canvas.FloodFill(Point{1, 0}, testBlue, FillOptions{}); !again.Empty() {
		t.Fatalf("filling with the same colour reported a change: %+v", again)
	}
	if outside := canvas.FloodFill(Point{-1, 9}, testBlue, FillOptions{Global: true}); !outside.Empty() {
		t.Fatalf("fill outside the canvas changed %+v", outside)
	}
}

func TestResizeAnchorsPlaceOldContent(t *testing.T) {
	want := map[Anchor]Point{
		AnchorTopLeft: {0, 0}, AnchorTop: {1, 0}, AnchorTopRight: {3, 0},
		AnchorLeft: {0, 1}, AnchorCentre: {1, 1}, AnchorRight: {3, 1},
		AnchorBottomLeft: {0, 2}, AnchorBottom: {1, 2}, AnchorBottomRight: {3, 2},
	}
	for anchor, origin := range want {
		canvas := drawing(t, "rb", "ky")
		canvas.Resize(5, 4, anchor)
		if canvas.Width() != 5 || canvas.Height() != 4 {
			t.Fatalf("size = %dx%d", canvas.Width(), canvas.Height())
		}
		if canvas.At(origin.X, origin.Y) != testRed || canvas.At(origin.X+1, origin.Y+1) != 8 || canvas.ColourUsage()[canvas.TransparentIndex()] != 16 {
			t.Errorf("anchor %d:\n%s", anchor, joinRows(rowsOf(canvas)))
		}
		canvas.Resize(2, 2, anchor)
		expectRows(t, canvas, "rb", "ky")
	}
}

func TestShrinkKeepsTheAnchoredPart(t *testing.T) {
	canvas := drawing(t, "rrbb", "rrbb", "kkyy", "kkyy")
	canvas.Resize(2, 2, AnchorBottomRight)
	expectRows(t, canvas, "yy", "yy")
	canvas = drawing(t, "r...", ".bk.", ".yg.", "....")
	canvas.Resize(2, 2, AnchorCentre)
	expectRows(t, canvas, "bk", "yg")
}

func TestCropScaleShift(t *testing.T) {
	canvas := drawing(t, ".....", "..rb.", "..k..", ".....")
	canvas.CropToContent()
	expectRows(t, canvas, "rb", "k.")
	canvas.ScaleDouble()
	expectRows(t, canvas, "rrbb", "rrbb", "kk..", "kk..")
	canvas.ScaleHalf()
	expectRows(t, canvas, "rb", "k.")
	odd := drawing(t, "rbk", "ygw", "kkk")
	odd.ScaleHalf()
	expectRows(t, odd, "rk", "kk")
	wrapped := drawing(t, "rb.", "...", "..k")
	wrapped.Shift(1, -1, true)
	expectRows(t, wrapped, "...", "k..", ".rb")
	wrapped.Shift(-1, 1, true)
	expectRows(t, wrapped, "rb.", "...", "..k")
	wrapped.Shift(2, 1, false)
	expectRows(t, wrapped, "...", "..r", "...")
}

func TestCanvasRotateAndFlip(t *testing.T) {
	canvas := drawing(t, "rb.", "k..")
	canvas.Rotate(true)
	expectRows(t, canvas, "kr", ".b", "..")
	canvas.Rotate(false)
	expectRows(t, canvas, "rb.", "k..")
	canvas.FlipHorizontal()
	expectRows(t, canvas, ".br", "..k")
	canvas.FlipVertical()
	expectRows(t, canvas, "..k", ".br")
}

func TestPaletteEditsKeepThePictureConsistent(t *testing.T) {
	canvas := drawing(t, "rb", "k.")
	before := colourGrid(canvas)
	canvas.SwapPaletteEntries(testRed, testBlue)
	if !slices.Equal(colourGrid(canvas), before) {
		t.Fatal("reordering the palette changed the picture")
	}
	if entry, _ := canvas.Entry(testRed); entry.Key != 'b' {
		t.Fatalf("entries were not swapped: %+v", entry)
	}
	canvas.SwapPaletteEntries(testRed, testBlue)
	canvas.ExchangeColours(testRed, testBlue)
	expectRows(t, canvas, "br", "k.")
	canvas.ReplaceColour(testBlack, testRed)
	expectRows(t, canvas, "br", "r.")
	if !canvas.RemoveColour(testBlack) {
		t.Fatal("could not remove black")
	}
	expectRows(t, canvas, "br", "r.")
	if canvas.At(1, 0) != testRed-1 {
		t.Fatal("indices above the removed entry must shift down")
	}
	if canvas.RemoveColour(canvas.TransparentIndex()) {
		t.Fatal("the only transparent entry must not be removable")
	}
}

func colourGrid(c *Canvas) []CellColour {
	grid := make([]CellColour, 0, c.Width()*c.Height())
	for y := 0; y < c.Height(); y++ {
		for x := 0; x < c.Width(); x++ {
			entry, _ := c.Entry(c.At(x, y))
			grid = append(grid, CellColour{entry.Colour, !entry.Transparent})
		}
	}
	return grid
}

func TestRemapPaletteToFlagUsesNearestPerceptualMatch(t *testing.T) {
	canvas := drawing(t, "wcm.", "bkry")
	trans := FlagPalettes()[2]
	if trans.Name != "Trans" {
		t.Fatalf("unexpected palette order: %s", trans.Name)
	}
	canvas.RemapPalette(trans.Colours)
	if canvas.PaletteSize() != 4 {
		t.Fatalf("palette has %d entries", canvas.PaletteSize())
	}
	blue, pink, white := theme.RGB(0x5B, 0xCE, 0xFA), theme.RGB(0xF5, 0xA9, 0xB8), theme.RGB(0xFF, 0xFF, 0xFF)
	got := colourGrid(canvas)
	want := []CellColour{{white, true}, {blue, true}, {pink, true}, {}, {blue, true}, {blue, true}, {pink, true}, {white, true}}
	for i := range want {
		if i == 5 {
			continue
		}
		if got[i] != want[i] {
			t.Errorf("pixel %d became %+v, want %+v", i, got[i], want[i])
		}
	}
	if reparsed, err := Parse(Format(canvas)); err != nil || !reparsed.Equal(canvas) {
		t.Fatalf("remapped drawing does not round trip: %v", err)
	}
	keys := map[rune]bool{}
	for _, entry := range canvas.Palette() {
		keys[entry.Key] = true
	}
	if !keys['w'] || !keys['c'] || !keys['m'] {
		t.Fatalf("exact matches should keep their keys, got %v", keys)
	}
}

func TestHexParsing(t *testing.T) {
	valid := map[string]RGB{"#E40303": theme.RGB(0xE4, 0x03, 0x03), "abc": theme.RGB(0xAA, 0xBB, 0xCC), " #00ff7f ": theme.RGB(0x00, 0xFF, 0x7F)}
	for text, want := range valid {
		got, err := ParseHex(text)
		if err != nil || got != want {
			t.Errorf("ParseHex(%q) = %v, %v", text, got, err)
		}
	}
	for _, text := range []string{"", "#", "#12", "#1234", "#12345", "#1234567", "#GGGGGG", "##fff", "red"} {
		if _, err := ParseHex(text); err == nil {
			t.Errorf("ParseHex(%q) should fail", text)
		}
	}
	if Hex(theme.RGB(0x0A, 0xB0, 0xFF)) != "#0AB0FF" {
		t.Error("Hex must be upper case with leading zeros")
	}
}
