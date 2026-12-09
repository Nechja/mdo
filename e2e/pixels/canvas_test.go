package pixels

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	px "mdoffice/internal/core/pixels"
)

func sized(size string, rows ...string) string {
	return artHeader + "```pixels\nsize: " + size + "\n" + paletteLines + strings.Join(rows, "\n") + "\n```\n" + artFooter
}

func TestResizeCanvasDialogByKeyboardAndMouse(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.Press("S")
	tm.WaitFor("Resize Canvas")
	tm.WaitFor("pixels, now 8×6")
	tm.WaitFor("the top left")
	tm.Type("0")
	tm.WaitFor("Each side is a number from 1 to 256")
	tm.Press("enter")
	tm.WaitFor("Resize Canvas")
	tm.Press("ctrl+a")
	tm.Type("10")
	tm.Press("tab")
	tm.Type("4")
	tm.Press("enter")
	tm.WaitGone("Resize Canvas")
	tm.WaitFor("10×4 px")
	expectFile(t, tm, sized("10x4",
		"..........",
		".rr.......",
		".rr.......",
		"....gg....",
	))
	tm.Press("ctrl+z")
	tm.WaitFor("8×6 px")
	expectFile(t, tm, artNote)

	clickMenu(t, tm, "Pixels")
	tm.ClickText("Canvas")
	tm.ClickText("Resize Canvas…")
	s := tm.WaitFor("The picture stays at")
	tm.SnapshotPNG("resize")
	x, y := find(t, s, "Anchor")
	tm.Click(x+12, y+1)
	tm.WaitFor("the centre")
	wx, wy := find(t, s, "Width")
	tm.Click(wx+9, wy)
	tm.Press("ctrl+a")
	tm.Type("10")
	tm.Click(wx+9, wy+1)
	tm.Press("ctrl+a")
	tm.Type("8")
	tm.Press("tab", "right", "down", "left", "up")
	tm.WaitFor("the centre")
	tm.Press("enter")
	tm.WaitFor("10×8 px")
	expectFile(t, tm, sized("10x8",
		"..........",
		"..........",
		"..rr......",
		"..rr......",
		".....gg...",
		".....gg...",
		"..........",
		"..........",
	))

	tm.Press("S")
	tm.WaitFor("Resize Canvas")
	tm.Type("3")
	tm.Press("esc")
	tm.WaitGone("Resize Canvas")
	tm.WaitFor("10×8 px")
	harness.Quit(t, tm)
}

func TestCanvasTransformsByKeyMenuAndPalette(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.Press("K")
	tm.WaitFor("5×4 px")
	cropped := sized("5x4", "rr...", "rr...", "...gg", "...gg")
	expectFile(t, tm, cropped)

	clickMenu(t, tm, "Pixels")
	tm.ClickText("Canvas")
	tm.ClickText("Scale 2×")
	tm.WaitFor("10×8 px")
	expectFile(t, tm, sized("10x8",
		"rrrr......", "rrrr......", "rrrr......", "rrrr......",
		"......gggg", "......gggg", "......gggg", "......gggg",
	))
	runFromPalette(tm, "Scale ½")
	tm.WaitFor("5×4 px")
	expectFile(t, tm, cropped)

	tm.Press("H")
	expectFile(t, tm, sized("5x4", "...rr", "...rr", "gg...", "gg..."))
	tm.Press("V")
	expectFile(t, tm, sized("5x4", "gg...", "gg...", "...rr", "...rr"))
	tm.Press("R")
	tm.WaitFor("4×5 px")
	expectFile(t, tm, sized("4x5", "..gg", "..gg", "....", "rr..", "rr.."))
	tm.Press("L")
	tm.WaitFor("5×4 px")

	tm.Press("alt+right")
	expectFile(t, tm, sized("5x4", ".gg..", ".gg..", "r...r", "r...r"))
	tm.Press("alt+up")
	expectFile(t, tm, sized("5x4", ".gg..", "r...r", "r...r", ".gg.."))
	tm.Press("alt+left", "alt+down")
	expectFile(t, tm, sized("5x4", "gg...", "gg...", "...rr", "...rr"))

	runFromPalette(tm, "Clear Canvas")
	expectFile(t, tm, sized("5x4", ".....", ".....", ".....", "....."))
	tm.Press("K")
	tm.WaitFor("The canvas is empty, nothing to crop to")
	for i := 0; i < 12; i++ {
		tm.Press("ctrl+z")
	}
	tm.WaitFor("8×6 px")
	expectFile(t, tm, artNote)
	harness.Quit(t, tm)
}

func TestExportPNGWritesNextToTheDocument(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	tm.Press("O")
	tm.WaitFor("Scale: how many image pixels per drawing pixel")
	tm.Press("ctrl+a")
	tm.Type("0")
	tm.WaitFor("A whole number from 1 to 64")
	tm.Press("ctrl+a")
	tm.Type("4")
	tm.Press("enter")
	tm.WaitFor("Exported Art.png")
	data, err := os.ReadFile(filepath.Join(tm.Dir(), "Art.png"))
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if size := img.Bounds().Size(); size.X != 32 || size.Y != 24 {
		t.Fatalf("the exported image is %v, want 32x24", size)
	}
	r, g, b, a := img.At(5, 5).RGBA()
	if r>>8 != 0xE4 || g>>8 != 0x03 || b>>8 != 0x03 || a>>8 != 0xFF {
		t.Fatalf("the red pixel was exported as %x %x %x %x", r>>8, g>>8, b>>8, a>>8)
	}
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("a transparent pixel was exported opaque")
	}
	if got := harness.ReadFile(t, artPath(tm)); got != artNote {
		t.Fatalf("exporting changed the document:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestImportPNGReplacesTheDrawingInOneUndoStep(t *testing.T) {
	t.Parallel()
	source := px.NewWithPalette(4, 4, []px.PaletteEntry{{Key: 'x', Colour: px.RGB{R: 0xFF, G: 0x80}}, {Key: 'y', Colour: px.RGB{B: 0xC0}}})
	for i := 0; i < 4; i++ {
		source.Set(i, i, 1)
		source.Set(3-i, i, 2)
	}
	data, err := px.EncodePNG(source, 2)
	if err != nil {
		t.Fatal(err)
	}
	dir := vaultWith(t, map[string]string{"Art.md": artNote})
	if err := os.WriteFile(filepath.Join(dir, "sprite.png"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Art.md"}})
	tm.WaitFor("```pixels")
	tm.Press("alt+u")
	tm.WaitFor("8×6 px")
	tm.Press("I")
	tm.WaitFor("Path of a PNG, relative to the notes folder")
	tm.Type("missing.png")
	tm.WaitFor("No such file")
	tm.Press("ctrl+a")
	tm.Type("sprite.png")
	tm.Press("enter")
	tm.WaitFor("Target size in pixels")
	tm.Press("ctrl+a")
	tm.Type("4x4")
	tm.Press("enter")
	tm.WaitFor("The most colours the palette may get")
	tm.Press("enter")
	tm.WaitFor("Imported sprite.png as 4×4 · 2 colours")
	tm.WaitFor("4×4 px")
	want, err := px.ImportPNG(data, px.ImportOptions{Width: 4, Height: 4, MaxColours: 16})
	if err != nil {
		t.Fatal(err)
	}
	expectFile(t, tm, noteWith(want))
	tm.Press("ctrl+z")
	tm.WaitFor("8×6 px")
	expectFile(t, tm, artNote)

	tm.Press("I")
	tm.WaitFor("Path of a PNG")
	tm.Press("esc")
	tm.WaitGone("Path of a PNG")
	harness.Quit(t, tm)
}
