package pixels

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"mdoffice/internal/core/theme"
	"testing"
)

func TestEveryPixelMapsToACellHalfAndBack(t *testing.T) {
	canvas := New(7, 5)
	for zoom := 1; zoom <= 7; zoom++ {
		for scrollX := -3; scrollX <= 4; scrollX++ {
			for scrollY := -3; scrollY <= 4; scrollY++ {
				view := Viewport{X: scrollX, Y: scrollY, Width: 40, Height: 20}
				for y := 0; y < canvas.Height(); y++ {
					for x := 0; x < canvas.Width(); x++ {
						pixel := Point{x, y}
						cellX, cellY, half := PixelToCell(view, zoom, pixel)
						if back := CellToPixel(view, zoom, cellX, cellY, half); back != pixel {
							t.Fatalf("zoom %d scroll %d,%d: pixel %v -> cell %d,%d half %d -> %v", zoom, scrollX, scrollY, pixel, cellX, cellY, half, back)
						}
						cells := PixelCells(view, zoom, pixel)
						if cells.X != cellX || cells.Y != cellY || cells.W != zoom {
							t.Fatalf("zoom %d: PixelCells %+v disagrees with PixelToCell %d,%d", zoom, cells, cellX, cellY)
						}
						covered := 0
						for cy := cells.Y - 1; cy <= cells.Bottom(); cy++ {
							for cx := cells.X - 1; cx <= cells.Right(); cx++ {
								for _, h := range []Half{TopHalf, BottomHalf} {
									hit := CellToPixel(view, zoom, cx, cy, h) == pixel
									if hit {
										covered++
									}
									if hit && !cells.Contains(Point{cx, cy}) {
										t.Fatalf("zoom %d: cell %d,%d shows pixel %v but lies outside %+v", zoom, cx, cy, pixel, cells)
									}
								}
							}
						}
						if covered != zoom*zoom {
							t.Fatalf("zoom %d: pixel %v covers %d cell halves, want %d", zoom, pixel, covered, zoom*zoom)
						}
					}
				}
			}
		}
	}
}

func TestRenderedCellsShowThePixelsTheMappingPromises(t *testing.T) {
	random := rand.New(rand.NewSource(11))
	canvas := noisyCanvas(random, 6, 5)
	options := DefaultRenderOptions()
	options.NoChecker = true
	for zoom := 1; zoom <= 5; zoom++ {
		for _, scroll := range []Point{{0, 0}, {-2, -1}, {3, 2}, {1, -3}} {
			view := Viewport{X: scroll.X, Y: scroll.Y, Width: 23, Height: 11}
			cells := Render(canvas, view, zoom, options)
			if len(cells) != view.Height || len(cells[0]) != view.Width {
				t.Fatalf("render size %dx%d", len(cells[0]), len(cells))
			}
			for cellY, row := range cells {
				for cellX, cell := range row {
					top := expectedColour(canvas, CellToPixel(view, zoom, cellX, cellY, TopHalf))
					bottom := expectedColour(canvas, CellToPixel(view, zoom, cellX, cellY, BottomHalf))
					gotTop, gotBottom := cellHalves(cell)
					if gotTop != top || gotBottom != bottom {
						t.Fatalf("zoom %d scroll %v cell %d,%d = %+v, want top %+v bottom %+v", zoom, scroll, cellX, cellY, cell, top, bottom)
					}
				}
			}
		}
	}
}

func expectedColour(c *Canvas, p Point) CellColour {
	if !c.Contains(p) {
		return CellColour{}
	}
	entry, _ := c.Entry(c.At(p.X, p.Y))
	return CellColour{entry.Colour, !entry.Transparent}
}

func cellHalves(cell Cell) (top, bottom CellColour) {
	switch cell.Rune {
	case '▀':
		return cell.FG, cell.BG
	case '▄':
		return cell.BG, cell.FG
	}
	return cell.BG, cell.BG
}

func TestHalfBlocksWithOddHeightAndTransparency(t *testing.T) {
	canvas := drawing(t, "r.", "..", "bb")
	red, blue := theme.RGB(0xE4, 0x03, 0x03), theme.RGB(0x00, 0x4D, 0xFF)
	light, dark := theme.RGB(200, 200, 200), theme.RGB(100, 100, 100)
	options := RenderOptions{CheckerLight: light, CheckerDark: dark}
	columns, rows := ZoomedSize(2, 3, 1)
	if columns != 2 || rows != 2 {
		t.Fatalf("zoomed size %dx%d", columns, rows)
	}
	cells := Render(canvas, Viewport{Width: 3, Height: 3}, 1, options)
	want := [][]Cell{
		{{'▀', CellColour{red, true}, CellColour{dark, true}}, {'▀', CellColour{dark, true}, CellColour{light, true}}, {Rune: ' '}},
		{{'▀', CellColour{blue, true}, CellColour{}}, {'▀', CellColour{blue, true}, CellColour{}}, {Rune: ' '}},
		{{Rune: ' '}, {Rune: ' '}, {Rune: ' '}},
	}
	for y := range want {
		for x := range want[y] {
			if cells[y][x] != want[y][x] {
				t.Errorf("zoom 1 cell %d,%d = %+v, want %+v", x, y, cells[y][x], want[y][x])
			}
		}
	}
	options.NoChecker = true
	shifted := Render(canvas, Viewport{Y: -1, Width: 2, Height: 2}, 1, options)
	if shifted[0][0] != (Cell{'▄', CellColour{red, true}, CellColour{}}) {
		t.Errorf("pixel under an empty half = %+v", shifted[0][0])
	}
	if shifted[1][0] != (Cell{'▄', CellColour{blue, true}, CellColour{}}) || shifted[0][1] != (Cell{Rune: ' '}) {
		t.Errorf("transparent without checker = %+v / %+v", shifted[1][0], shifted[0][1])
	}
	options.NoChecker = false
	doubled := Render(canvas, Viewport{Width: 4, Height: 3}, 2, options)
	if doubled[0][0] != (Cell{' ', CellColour{}, CellColour{red, true}}) || doubled[0][1] != doubled[0][0] {
		t.Errorf("zoom 2 must fill two whole cells per pixel, got %+v %+v", doubled[0][0], doubled[0][1])
	}
	if doubled[0][2] != (Cell{' ', CellColour{}, CellColour{dark, true}}) || doubled[1][0] != doubled[0][2] || doubled[1][2] != (Cell{' ', CellColour{}, CellColour{light, true}}) {
		t.Errorf("checkerboard at zoom 2 is wrong: %+v %+v %+v", doubled[0][2], doubled[1][0], doubled[1][2])
	}
	tripled := Render(canvas, Viewport{Width: 6, Height: 5}, 3, options)
	if tripled[1][0] != (Cell{'▀', CellColour{red, true}, CellColour{dark, true}}) {
		t.Errorf("zoom 3 boundary cell = %+v", tripled[1][0])
	}
	if tripled[4][5] != (Cell{'▀', CellColour{blue, true}, CellColour{}}) {
		t.Errorf("zoom 3 last half row = %+v", tripled[4][5])
	}
}

func TestOverlays(t *testing.T) {
	canvas := drawing(t, "rrrr", "rrrr", "rrrr", "rrrr")
	red := theme.RGB(0xE4, 0x03, 0x03)
	options := DefaultRenderOptions()
	options.Selection = Rect{1, 1, 2, 2}
	plain := Render(canvas, Viewport{Width: 8, Height: 4}, 2, RenderOptions{})
	marked := Render(canvas, Viewport{Width: 8, Height: 4}, 2, options)
	for y := range marked {
		for x := range marked[y] {
			inside := x >= 2 && x < 6 && y >= 1 && y < 3
			if (marked[y][x] != plain[y][x]) != inside {
				t.Fatalf("marquee touched cell %d,%d unexpectedly (inside=%v): %+v", x, y, inside, marked[y][x])
			}
		}
	}
	options.MarqueePhase = 2
	if marching := Render(canvas, Viewport{Width: 8, Height: 4}, 2, options); marching[1][2] == marked[1][2] {
		t.Fatal("marquee phase does not animate the ants")
	}
	preview := Shape{Kind: LineShape, From: Point{0, 0}, To: Point{3, 3}, Brush: Brush{Size: 1}}.Mask(canvas.Bounds())
	withPreview := Render(canvas, Viewport{Width: 4, Height: 2}, 1, RenderOptions{Preview: preview, PreviewColour: testBlue})
	blue := theme.RGB(0x00, 0x4D, 0xFF)
	if withPreview[0][0] != (Cell{'▀', CellColour{blue, true}, CellColour{red, true}}) || withPreview[1][3] != (Cell{'▀', CellColour{red, true}, CellColour{blue, true}}) {
		t.Fatalf("preview not drawn: %+v %+v", withPreview[0][0], withPreview[1][3])
	}
	if canvas.At(0, 0) != testRed {
		t.Fatal("preview rendering modified the canvas")
	}
	hover := Render(canvas, Viewport{Width: 4, Height: 2}, 1, RenderOptions{ShowHover: true, Hover: Point{2, 1}, CursorColour: theme.RGB(255, 255, 255)})
	if hover[0][2].BG.RGB == red || hover[0][2].FG.RGB != red || hover[0][1] != plainCell(red) {
		t.Fatalf("hover highlight wrong: %+v %+v", hover[0][2], hover[0][1])
	}
	grid := Render(canvas, Viewport{Width: 16, Height: 8}, 4, RenderOptions{Grid: true})
	if grid[0][1].Rune != '▀' || grid[0][1].BG.RGB != red || grid[0][1].FG.RGB == red || grid[1][1] != plainCell(red) || grid[1][4].BG.RGB == red {
		t.Fatalf("grid lines wrong: %+v %+v %+v", grid[0][1], grid[1][1], grid[1][4])
	}
	if coarse := Render(canvas, Viewport{Width: 8, Height: 4}, 2, RenderOptions{Grid: true}); coarse[0][0] != plainCell(red) {
		t.Fatal("grid must stay hidden below GridMinZoom")
	}
	axis := Render(canvas, Viewport{Width: 8, Height: 4}, 2, RenderOptions{Symmetry: Symmetry{Horizontal: true}, AxisColour: theme.RGB(0, 255, 0)})
	for x, cell := range axis[0] {
		if (cell != plainCell(red)) != (x == 3 || x == 4) {
			t.Fatalf("symmetry axis at column %d: %+v", x, cell)
		}
	}
}

func plainCell(colour RGB) Cell { return Cell{' ', CellColour{}, CellColour{colour, true}} }

func TestThumbnailFitsAndKeepsTheBigPicture(t *testing.T) {
	canvas := New(64, 32)
	canvas.DrawShape(Shape{Kind: RectangleShape, From: Point{0, 0}, To: Point{31, 31}, Filled: true}, testRed)
	canvas.DrawShape(Shape{Kind: RectangleShape, From: Point{32, 0}, To: Point{63, 15}, Filled: true}, testBlue)
	thumb := Thumbnail(canvas, 10, 6)
	if len(thumb) != 3 || len(thumb[0]) != 10 {
		t.Fatalf("thumbnail is %dx%d, want 10x3 to keep the 2:1 aspect", len(thumb[0]), len(thumb))
	}
	red, blue := theme.RGB(0xE4, 0x03, 0x03), theme.RGB(0x00, 0x4D, 0xFF)
	if thumb[0][0] != plainCell(red) || thumb[2][4] != (Cell{'▀', CellColour{red, true}, CellColour{}}) {
		t.Fatalf("left half: %+v %+v", thumb[0][0], thumb[2][4])
	}
	if thumb[0][9] != plainCell(blue) || thumb[2][9] != (Cell{Rune: ' '}) {
		t.Fatalf("right half: %+v %+v", thumb[0][9], thumb[2][9])
	}
	small := drawing(t, "rb", "..")
	enlarged := Thumbnail(small, 9, 3)
	if len(enlarged) != 3 || len(enlarged[0]) != 6 {
		t.Fatalf("small drawing enlarged to %dx%d, want 6x3", len(enlarged[0]), len(enlarged))
	}
	if enlarged[0][2] != plainCell(red) || enlarged[1][3] != (Cell{'▀', CellColour{blue, true}, CellColour{}}) || enlarged[2][0] != (Cell{Rune: ' '}) {
		t.Fatalf("enlarged cells: %+v %+v %+v", enlarged[0][2], enlarged[1][3], enlarged[2][0])
	}
	tall := New(3, 200)
	if strip := Thumbnail(tall, 40, 5); len(strip) != 5 || len(strip[0]) != 1 {
		t.Fatalf("tall drawing thumbnail is %dx%d", len(strip[0]), len(strip))
	}
}

func TestPNGRoundTripIsLossless(t *testing.T) {
	random := rand.New(rand.NewSource(5))
	original := noisyCanvas(random, 13, 9)
	data, err := EncodePNG(original, 1)
	if err != nil {
		t.Fatal(err)
	}
	samePalette, err := ImportPNG(data, ImportOptions{Palette: original.Palette()})
	if err != nil || !samePalette.Equal(original) {
		t.Fatalf("import with the canvas palette is not identical: %v", err)
	}
	generated, err := ImportPNG(data, ImportOptions{MaxColours: 64})
	if err != nil {
		t.Fatal(err)
	}
	if generated.PaletteSize() != original.PaletteSize() {
		t.Fatalf("generated palette has %d entries, want %d", generated.PaletteSize(), original.PaletteSize())
	}
	for i, want := range colourGrid(original) {
		if got := colourGrid(generated)[i]; got != want {
			t.Fatalf("pixel %d is %+v after round trip, want %+v", i, got, want)
		}
	}
	scaled, err := EncodePNG(original, 3)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(scaled))
	if err != nil || decoded.Bounds().Dx() != 39 || decoded.Bounds().Dy() != 27 {
		t.Fatalf("scaled export is %v (%v)", decoded.Bounds(), err)
	}
	if _, _, _, alpha := decoded.At(0, 0).RGBA(); (alpha == 0) != original.IsTransparent(original.At(0, 0)) {
		t.Fatal("transparency was not preserved in the PNG")
	}
	shrunk, err := ImportPNG(scaled, ImportOptions{Width: 13, Palette: original.Palette()})
	if err != nil || !shrunk.Equal(original) {
		t.Fatalf("scaled export does not shrink back to the original: %v", err)
	}
}

func gradientPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			alpha := uint8(255)
			if x < width/4 && y < height/4 {
				alpha = 10
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / width), uint8(y * 255 / height), uint8((x + y) % 256), alpha})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	return encoded.Bytes()
}

func TestImportQuantisesToAtMostTheRequestedColours(t *testing.T) {
	data := gradientPNG(t, 80, 60)
	for _, limit := range []int{1, 2, 5, 16, 255, 100000} {
		canvas, err := ImportPNG(data, ImportOptions{MaxColours: limit, Width: 40})
		if err != nil {
			t.Fatal(err)
		}
		if canvas.Width() != 40 || canvas.Height() != 30 {
			t.Fatalf("resized to %dx%d", canvas.Width(), canvas.Height())
		}
		opaque := 0
		for i, used := range canvas.ColourUsage() {
			if entry, _ := canvas.Entry(uint8(i)); !entry.Transparent && used > 0 {
				opaque++
			}
		}
		if opaque > min(limit, 255) || canvas.PaletteSize() > min(limit, 255)+1 {
			t.Fatalf("limit %d produced %d colours (palette %d)", limit, opaque, canvas.PaletteSize())
		}
		if limit >= 5 && opaque < limit*3/5 && limit <= 255 {
			t.Fatalf("limit %d only used %d colours on a full gradient", limit, opaque)
		}
		if !canvas.IsTransparent(canvas.At(2, 2)) || canvas.IsTransparent(canvas.At(30, 20)) {
			t.Fatal("alpha threshold misapplied")
		}
		if reparsed, err := Parse(Format(canvas)); err != nil || !reparsed.Equal(canvas) {
			t.Fatalf("imported drawing does not round trip as text: %v", err)
		}
	}
}

func TestImportMatchesToGivenPaletteByNearestColour(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.SetNRGBA(0, 0, color.NRGBA{0xF0, 0x10, 0x10, 0xFF})
	img.SetNRGBA(1, 0, color.NRGBA{0x10, 0x40, 0xF0, 0xFF})
	img.SetNRGBA(2, 0, color.NRGBA{0xFF, 0xFF, 0xFF, 0x00})
	canvas, err := ImportImage(img, ImportOptions{Palette: DefaultPalette()})
	if err != nil {
		t.Fatal(err)
	}
	expectRows(t, canvas, "rb.")
}

func TestImportRejectsGarbageAndOversizedImages(t *testing.T) {
	if _, err := ImportPNG([]byte("not a png"), ImportOptions{}); err == nil {
		t.Fatal("garbage accepted")
	}
	header := gradientPNG(t, 4, 4)
	oversized := bytes.Clone(header)
	oversized[16], oversized[17] = 0x7F, 0xFF
	if _, err := ImportPNG(oversized, ImportOptions{}); err == nil {
		t.Fatal("oversized image accepted")
	}
	if _, err := ImportPNG(header[:len(header)/2], ImportOptions{}); err == nil {
		t.Fatal("truncated image accepted")
	}
}

func TestQuantiseSeparatesDominantColours(t *testing.T) {
	var pixels []RGB
	for i := 0; i < 300; i++ {
		pixels = append(pixels, theme.RGB(uint8(250-i%6), uint8(i%5), uint8(i%4)))
		pixels = append(pixels, theme.RGB(uint8(i%5), uint8(i%6), uint8(250-i%4)))
	}
	palette := Quantise(pixels, 2)
	if len(palette) != 2 {
		t.Fatalf("got %d colours", len(palette))
	}
	reddish, bluish := palette[0], palette[1]
	if reddish.R < reddish.B {
		reddish, bluish = bluish, reddish
	}
	if reddish.R < 240 || reddish.B > 10 || bluish.B < 240 || bluish.R > 10 {
		t.Fatalf("clusters were merged: %v", palette)
	}
}
