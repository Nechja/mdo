package pixels

import (
	"errors"
	"mdoffice/internal/core/theme"
	"slices"
	"strings"
	"testing"
)

const canonicalBlock = `size: 6x4
title: Tiny flag
author: someone
  with a continuation
palette:
  .: transparent
  r: #E40303 red
  o: #FF8C00
  é: #FFED00 bright yellow
---
......
.rrrr.
.oooo.
.éééé.
`

func TestCanonicalBlockRoundTripsByteForByte(t *testing.T) {
	canvas, err := Parse(canonicalBlock)
	if err != nil {
		t.Fatalf("unexpected problems: %v", err)
	}
	if got := Format(canvas); got != canonicalBlock {
		t.Fatalf("round trip changed the block:\n%s", got)
	}
	if canvas.At(1, 3) != 3 || canvas.At(0, 0) != 0 || canvas.At(4, 1) != 1 {
		t.Fatalf("pixels landed on the wrong palette entries")
	}
}

func TestParseDeclaredSizeLargerThanRowsPadsWithTransparent(t *testing.T) {
	canvas, err := Parse("size: 16x8\npalette:\n  .: transparent\n  r: #E40303\n---\n..rr\n.r\n")
	if err != nil {
		t.Fatal(err)
	}
	if canvas.Width() != 16 || canvas.Height() != 8 {
		t.Fatalf("size = %dx%d", canvas.Width(), canvas.Height())
	}
	if canvas.At(1, 1) != 1 || !canvas.IsTransparent(canvas.At(2, 1)) || !canvas.IsTransparent(canvas.At(15, 7)) {
		t.Fatalf("ragged rows were not padded with transparent")
	}
}

func TestParseGrowsBeyondDeclaredSizeInsteadOfDroppingPixels(t *testing.T) {
	canvas, err := Parse("size: 2x1\n---\nrrrr\nbb\n")
	if err != nil {
		t.Fatal(err)
	}
	if canvas.Width() != 4 || canvas.Height() != 2 {
		t.Fatalf("size = %dx%d", canvas.Width(), canvas.Height())
	}
}

func TestParseBareRowsUseDefaultPaletteAndInferSize(t *testing.T) {
	canvas, err := Parse("rr.\n\n b")
	if err != nil {
		t.Fatal(err)
	}
	if canvas.Width() != 3 || canvas.Height() != 3 {
		t.Fatalf("size = %dx%d", canvas.Width(), canvas.Height())
	}
	red, _ := canvas.FindColour(theme.RGB(0xE4, 0x03, 0x03))
	blue, _ := canvas.FindColour(theme.RGB(0x00, 0x4D, 0xFF))
	if canvas.At(0, 0) != red || canvas.At(1, 2) != blue || !canvas.IsTransparent(canvas.At(0, 2)) || !canvas.IsTransparent(canvas.At(1, 1)) {
		t.Fatalf("bare rows parsed incorrectly:\n%s", Format(canvas))
	}
}

func TestParseHeaderWithoutSeparator(t *testing.T) {
	canvas, err := Parse("size: 3x2\npalette:\n  x: #fff\n")
	if err != nil {
		t.Fatal(err)
	}
	if canvas.Width() != 3 || canvas.Height() != 2 || canvas.PaletteSize() != 2 {
		t.Fatalf("got %dx%d with %d colours", canvas.Width(), canvas.Height(), canvas.PaletteSize())
	}
	entry, _ := canvas.Entry(1)
	if entry.Colour != (theme.RGB(0xFF, 0xFF, 0xFF)) || entry.Key != 'x' {
		t.Fatalf("short hex parsed as %+v", entry)
	}
	if first, _ := canvas.Entry(0); !first.Transparent {
		t.Fatalf("a transparent entry must be added when the palette has none")
	}
}

func TestParseReportsLineNumberedProblemsAndStillReturnsDrawing(t *testing.T) {
	body := strings.Join([]string{
		"size: banana",
		"palette:",
		"  .: transparent",
		"  r: #E40303",
		"  r: #000000",
		"  g: #12345",
		"stray line",
		"---",
		"r.r",
		".?r",
	}, "\n")
	canvas, err := Parse(body)
	var problems ParseErrors
	if !errors.As(err, &problems) {
		t.Fatalf("expected ParseErrors, got %v", err)
	}
	type location struct{ line, column int }
	var got []location
	for _, problem := range problems {
		got = append(got, location{problem.Line, problem.Column})
	}
	want := []location{{1, 0}, {5, 0}, {6, 0}, {7, 0}, {10, 2}}
	if !slices.Equal(got, want) {
		t.Fatalf("problem locations = %v, want %v (%v)", got, want, err)
	}
	if canvas.Width() != 3 || canvas.Height() != 2 || canvas.At(2, 1) != 1 || !canvas.IsTransparent(canvas.At(1, 1)) {
		t.Fatalf("best-effort drawing is wrong:\n%s", Format(canvas))
	}
}

func TestParseRejectsOversizedCanvasWithoutAllocatingIt(t *testing.T) {
	canvas, err := Parse("size: 999999x999999\n---\nr\n")
	if err == nil {
		t.Fatal("expected a size problem")
	}
	if canvas.Width() != MaxSide || canvas.Height() != MaxSide {
		t.Fatalf("size = %dx%d", canvas.Width(), canvas.Height())
	}
}

func TestAddedColoursGetDistinctKeysUpToThePaletteLimit(t *testing.T) {
	canvas := New(2, 2)
	for canvas.PaletteSize() < MaxPaletteSize {
		n := canvas.PaletteSize()
		if _, ok := canvas.AddColour(theme.RGB(uint8(n), uint8(n*7), uint8(n*13))); !ok {
			t.Fatalf("could not add colour %d", n)
		}
	}
	if _, ok := canvas.AddColour(theme.RGB(1, 2, 3)); ok {
		t.Fatal("palette accepted more than its limit")
	}
	seen := map[rune]bool{}
	for _, entry := range canvas.Palette() {
		if seen[entry.Key] || !ValidKey(entry.Key) {
			t.Fatalf("key %q is duplicated or invalid", entry.Key)
		}
		seen[entry.Key] = true
	}
	canvas.Set(1, 1, 200)
	reparsed, err := Parse(Format(canvas))
	if err != nil || !reparsed.Equal(canvas) {
		t.Fatalf("full palette does not survive a round trip: %v", err)
	}
}

func TestFindBlocksIgnoresPixelsFencesNestedInOtherCode(t *testing.T) {
	lines := strings.Split(strings.Join([]string{
		"# Doc",
		"~~~markdown",
		"```pixels",
		"size: 1x1",
		"```",
		"~~~",
		"  ```pixels",
		"  size: 2x1",
		"  ---",
		"  rr",
		"  ```",
		"text",
		"````pixels wide",
		"---",
		"```",
		"b",
	}, "\n"), "\n")
	blocks := FindBlocks(lines)
	if len(blocks) != 2 {
		t.Fatalf("found %d blocks: %+v", len(blocks), blocks)
	}
	first, second := blocks[0], blocks[1]
	if first.Start != 6 || first.End != 10 || !first.Closed || first.Indent != 2 {
		t.Fatalf("first block = %+v", first)
	}
	if second.Start != 12 || second.End != 15 || second.Closed {
		t.Fatalf("a shorter fence must not close a longer one: %+v", second)
	}
	if body := first.Body(lines); !slices.Equal(body, []string{"size: 2x1", "---", "rr"}) {
		t.Fatalf("body = %q", body)
	}
	replaced := ReplaceBlock(lines, second, []string{"x"})
	if tail := replaced[12:]; !slices.Equal(tail, []string{"````pixels wide", "x", "````"}) {
		t.Fatalf("unclosed block replaced as %q", tail)
	}
	replaced = ReplaceBlock(lines, first, []string{"new", "body", "here", "now"})
	if !slices.Equal(replaced[6:12], []string{"  ```pixels", "  new", "  body", "  here", "  now", "  ```"}) || replaced[12] != "text" {
		t.Fatalf("in-place replacement produced %q", replaced)
	}
}

func TestFencedBlockIsFoundAndParsesBack(t *testing.T) {
	canvas := New(5, 3)
	canvas.DrawStroke(Point{0, 0}, Point{4, 2}, Brush{Size: 1}, Symmetry{}, 6)
	lines := slices.Concat([]string{"intro"}, FencedBlock(canvas), []string{"outro"})
	blocks := FindBlocks(lines)
	if len(blocks) != 1 {
		t.Fatalf("found %d blocks", len(blocks))
	}
	parsed, err := ParseLines(blocks[0].Body(lines))
	if err != nil || !parsed.Equal(canvas) {
		t.Fatalf("fenced block did not parse back: %v", err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add(canonicalBlock)
	f.Add("size: 3x3\npalette:\n  -: #fff\n  :: #000\n---\n---\n:::\n")
	f.Add("rr\n  bb\n")
	f.Add("size: 0x-1\npalette: inline\n\t#: none\n```\n")
	f.Add("weird: yes\n  ```\n  more\nsize: 4 × 2\n---\n\xff\xfe")
	f.Fuzz(func(t *testing.T, body string) {
		canvas, _ := Parse(body)
		if canvas == nil {
			t.Fatal("no drawing returned")
		}
		text := Format(canvas)
		again, err := Parse(text)
		if err != nil {
			t.Fatalf("formatted block has problems: %v\n%q", err, text)
		}
		if !again.Equal(canvas) || Format(again) != text {
			t.Fatalf("formatted block is not stable:\n%q", text)
		}
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(strings.TrimLeft(line, " \t"), "```") {
				t.Fatalf("formatted block would close its own fence: %q", line)
			}
		}
		FindBlocks(strings.Split(body, "\n"))
	})
}

func TestFormatLinesKeepingRewritesOnlyWhatTheCanvasChanged(t *testing.T) {
	written := []string{
		"licence: CC0", "", "size: 3X2 ", "palette:", "\t.: none", "  r:  #e40303   red", "  r: #00FF00 twice",
		"author: someone", "  with a continuation", "-----", "r.r ", ".r.", "",
	}
	canvas, err := ParseLines(written)
	if problems, ok := err.(ParseErrors); !ok || len(problems) != 1 {
		t.Fatalf("the fixture should have exactly one problem, got %v", err)
	}
	kept := FormatLinesKeeping(canvas, written)
	want := []string{
		"licence: CC0", "", "size: 3X2 ", "palette:", "\t.: none", "  r:  #e40303   red",
		"author: someone", "  with a continuation", "-----", "r.r ", ".r.",
	}
	if !slices.Equal(kept, want) {
		t.Fatalf("an unchanged canvas rewrote more than the broken line and the trailing blank:\n%q", kept)
	}
	if again, err := ParseLines(kept); err != nil || !again.Equal(canvas) {
		t.Fatalf("the kept text does not parse back to the same canvas: %v", err)
	}
	canvas.Resize(2, 3, AnchorTopLeft)
	added, _ := canvas.AddColour(theme.RGB(0, 0, 0xFF))
	canvas.Set(1, 2, added)
	key := string(canvas.Palette()[added].Key)
	want = []string{
		"licence: CC0", "", "size: 2x3", "palette:", "\t.: none", "  r:  #e40303   red", "  " + key + ": #0000FF",
		"author: someone", "  with a continuation", "-----", "r.", ".r", "." + key,
	}
	if kept := FormatLinesKeeping(canvas, written); !slices.Equal(kept, want) {
		t.Fatalf("resizing and adding a colour moved or reformatted other header lines:\n%q", kept)
	}
	bare := []string{"r.r"}
	loose, _ := ParseLines(bare)
	if kept := FormatLinesKeeping(loose, bare); !slices.Equal(kept, FormatLines(loose)) {
		t.Fatalf("a body without a separator must be written canonically:\n%q", kept)
	}
	sizeless := []string{"palette:", "  .: transparent", "---", ".."}
	guessed, _ := ParseLines(sizeless)
	if kept := FormatLinesKeeping(guessed, sizeless); kept[0] != "size: 2x1" || !slices.Equal(kept[1:], sizeless) {
		t.Fatalf("a missing size line must be added at the top and nothing else touched:\n%q", kept)
	}
}

func TestFitSizeKeepsTheShapeInsideTheBox(t *testing.T) {
	cases := []struct{ sw, sh, w, h, wantW, wantH int }{
		{24, 8, 8, 6, 8, 3},
		{8, 24, 8, 6, 2, 6},
		{640, 480, 256, 256, 256, 192},
		{4, 4, 16, 8, 8, 8},
		{1000, 1, 10, 10, 10, 1},
		{16, 16, 16, 16, 16, 16},
		{2000, 300, 256, 38, 256, 38},
	}
	for _, tc := range cases {
		if w, h := FitSize(tc.sw, tc.sh, tc.w, tc.h); w != tc.wantW || h != tc.wantH {
			t.Errorf("FitSize(%d, %d, %d, %d) = %dx%d, want %dx%d", tc.sw, tc.sh, tc.w, tc.h, w, h, tc.wantW, tc.wantH)
		}
	}
}

func TestFitSizeAcceptsItsOwnAnswerUnchanged(t *testing.T) {
	for sw := 1; sw <= 300; sw += 7 {
		for sh := 1; sh <= 300; sh += 11 {
			for _, box := range [][2]int{{256, 256}, {32, 32}, {64, 16}, {10, 200}} {
				w, h := FitSize(sw, sh, box[0], box[1])
				if w > box[0] || h > box[1] {
					t.Fatalf("FitSize(%d, %d, %v) = %dx%d spills out of the box", sw, sh, box, w, h)
				}
				if again, againH := FitSize(sw, sh, w, h); again != w || againH != h {
					t.Fatalf("FitSize(%d, %d, %v) = %dx%d, but fitting that again gives %dx%d", sw, sh, box, w, h, again, againH)
				}
			}
		}
	}
}
