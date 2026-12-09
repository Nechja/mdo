package rig

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pixel(img image.Image, x, y int) Color {
	r, g, b, _ := img.At(x, y).RGBA()
	return RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

func cellHas(img image.Image, cx, cy int, want Color, tolerance int) bool {
	for y := cy * cellH; y < (cy+1)*cellH; y++ {
		for x := cx * cellW; x < (cx+1)*cellW; x++ {
			if pixel(img, x, y).Near(want, tolerance) {
				return true
			}
		}
	}
	return false
}

func TestSnapshots(t *testing.T) {
	artifacts := t.TempDir()
	t.Setenv(envSnapshots, "1")
	t.Setenv(envArtifacts, artifacts)
	t.Setenv(envScale, "")

	var txt, html, pngPath, second string
	var logs []string
	f := runFake(t, func(tb *fakeTB) {
		tm := demo(tb, Options{Cols: 80, Rows: 18})
		tm.Type("snap 日本")
		tm.ExpectLine(7, "input: snap 日本")
		txt = tm.SnapshotText("typed")
		html = tm.SnapshotHTML("typed")
		pngPath = tm.SnapshotPNG("typed")
		second = tm.SnapshotText("after/that")
	})
	logs = f.logs
	if f.Failed() {
		t.Fatalf("the snapshot run failed: %s", f.report())
	}

	dir := filepath.Join(artifacts, "TestSnapshots", "fake")
	if txt != filepath.Join(dir, "01-typed.txt") || html != filepath.Join(dir, "01-typed.html") {
		t.Errorf("snapshot paths = %q, %q; want 01-typed.txt and 01-typed.html in %s", txt, html, dir)
	}
	if second != filepath.Join(dir, "02-after_that.txt") {
		t.Errorf("second snapshot path = %q", second)
	}
	data, err := os.ReadFile(txt)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, string(data), "screen 80x18", "  7 │input: snap 日本")

	for _, name := range []string{"final.txt", "final.html", "session.cast"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}

	if findChrome() == "" {
		if pngPath != "" {
			t.Errorf("SnapshotPNG returned %q without Chrome", pngPath)
		}
		mustContain(t, strings.Join(logs, "\n"), "SnapshotPNG(\"typed\") skipped")
		t.Skip("no Chrome on this machine: the PNG is not checked")
	}
	if pngPath != filepath.Join(dir, "01-typed.png") {
		t.Fatalf("SnapshotPNG returned %q; logs: %q", pngPath, logs)
	}
	file, err := os.Open(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close() //nolint:errcheck
	img, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}

	if size := img.Bounds().Size(); size.X != 80*cellW || size.Y != 18*cellH {
		t.Fatalf("PNG is %dx%d, want %dx%d", size.X, size.Y, 80*cellW, 18*cellH)
	}
	white, black := RGB(255, 255, 255), RGB(0, 0, 0)
	corner := func(cx, cy int) Color { return pixel(img, cx*cellW, cy*cellH) }
	checks := []struct {
		what string
		ok   bool
	}{
		{"an empty cell is the default background", corner(60, 12) == black},
		{"FGFG is drawn in its foreground colour", cellHas(img, 0, 5, RGB(255, 0, 128), 12)},
		{"FGFG keeps the default background", corner(0, 5) == black},
		{"BGBG has its background", corner(5, 5) == RGB(0, 64, 255) && corner(8, 5) == RGB(0, 64, 255)},
		{"the background ends with the sample", corner(9, 5) == black},
		{"BOTH has its background", corner(10, 5) == RGB(200, 210, 220)},
		{"BOTH is drawn in its foreground colour", cellHas(img, 10, 5, RGB(10, 20, 30), 12)},
		{"REVR swaps the default colours", corner(35, 5) == white && cellHas(img, 35, 5, black, 12)},
		{"FAIN is dimmed", cellHas(img, 40, 5, RGB(127, 127, 127), 12) && !cellHas(img, 40, 5, white, 40)},
		{"CURL has an underline in its own colour", cellHas(img, 45, 5, RGB(255, 128, 0), 12)},
		{"IDX8 is drawn in palette colour 208", cellHas(img, 55, 5, Hex("#ff8700"), 12)},
		{"the bar cursor is drawn at the cursor cell", pixel(img, 16*cellW, 7*cellH+cellH/2) == white},
		{"no cursor is drawn elsewhere", pixel(img, 20*cellW, 7*cellH+cellH/2) == black},
		{"a wide character covers its two cells", cellHas(img, 12, 7, white, 40) && cellHas(img, 13, 7, white, 40)},
		{"text sits in its own row", cellHas(img, 0, 0, white, 12) && !cellHas(img, 0, 17, white, 200)},
	}
	for _, c := range checks {
		if !c.ok {
			t.Errorf("PNG snapshot: %s: not so in %s", c.what, pngPath)
		}
	}
}

func TestSnapshotsAreOffByDefault(t *testing.T) {
	artifacts := t.TempDir()
	t.Setenv(envSnapshots, "")
	t.Setenv(envArtifacts, artifacts)

	tm := demo(t, Options{})
	if a, b, c := tm.SnapshotText("x"), tm.SnapshotHTML("x"), tm.SnapshotPNG("x"); a != "" || b != "" || c != "" {
		t.Errorf("snapshots were written without %s: %q %q %q", envSnapshots, a, b, c)
	}
	tm.Close()
	if entries, _ := os.ReadDir(artifacts); len(entries) != 0 {
		t.Errorf("the artifacts directory is not empty: %v", entries)
	}
}

func TestHTML(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Cols: 70, Rows: 16})
	tm.Type("<b>&")
	page := tm.ExpectLine(7, "input: <b>&").HTML("a <title>")

	mustContain(t, page,
		"<title>a &lt;title&gt;</title>",
		"#screen{width:630px;height:288px;",
		"color:#ff0080;background:#000000;",
		"color:#ffffff;background:#0040ff;",
		"color:#000000;background:#ffffff;",
		"color:#7f7f7f;background:#000000;",
		"font-weight:bold;", "font-style:italic;",
		"text-decoration-line:underline;text-decoration-style:wavy;text-decoration-color:#ff8000;",
		"text-decoration-line:line-through;",
		"text-decoration-line:underline line-through;",
		"width:18px;",
		"box-shadow:inset 2px 0 0 #ffffff;",
		"&lt;</span>", "&amp;</span>",
		"cursor (11,7) bar",
	)

	row := strings.Split(page, "\n")[strings.Count(page[:strings.Index(page, "日")], "\n")]
	if n := strings.Count(row, "<span"); n != 70-4 {
		t.Errorf("the row with wide characters has %d spans, want %d", n, 70-4)
	}
}

func TestGolden(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Cols: 72, Rows: 14})
	tm.Type("golden")

	tm.ExpectGolden("typed", MaskLine(12), MaskLine(13), MaskPattern(`n=\d+`))

	if Updating() {
		return
	}
	f := runFake(t, func(tb *fakeTB) {
		tm.With(tb).ExpectGolden("no such golden file")
	})
	mustContain(t, f.fatal, "no such file", "-update")
}

func TestGoldenMismatch(t *testing.T) {
	t.Parallel()
	if Updating() {
		t.Skip("golden files are being rewritten")
	}
	f := runFake(t, func(tb *fakeTB) {
		tm := demo(tb, Options{Cols: 72, Rows: 14, Timeout: 300 * time.Millisecond})
		tm.Type("changed")
		tm.ExpectLine(7, "input: changed")

		tm.t = &renamedTB{TB: tb, name: "TestGolden"}
		tm.ExpectGolden("typed", MaskLine(12), MaskLine(13), MaskPattern(`n=\d+`))
	})
	mustContain(t, f.fatal,
		"waiting for the screen to match the golden file testdata/golden/TestGolden/typed.txt",
		"row 2:\n  want \"key: n text=\\\"n\\\" ▒▒▒\"\n  got  \"key: d text=\\\"d\\\" ▒▒▒\"",
		"row 7:\n  want \"input: golden\"\n  got  \"input: changed\"",
		"-update",
	)
	if strings.Contains(f.fatal, "row 0:") || strings.Contains(f.fatal, "row 12:") {
		t.Errorf("rows that match or are masked are in the diff:\n%s", f.fatal)
	}
}

type renamedTB struct {
	testing.TB
	name string
}

func (r *renamedTB) Name() string { return r.name }

func TestMasks(t *testing.T) {
	t.Parallel()
	tm := demo(t, Options{Cols: 40, Rows: 6})
	scr := tm.Screen()

	got := scr.MaskedText(MaskRect(2, 0, 3, 2), MaskPattern(`n=\d+`), MaskRect(38, 5, 10, 10))
	want := strings.Join([]string{
		"RI▒▒▒EMO",
		"si▒▒▒ 40x6",
		`key:  text="" ▒▒▒`,
		"mouse:  ▒▒▒",
		`paste: "" ▒▒▒`,
		"FGFG BGBG BOTH BOLD ITAL UNDR STRK REV▒▒",
	}, "\n")
	if got != want {
		t.Errorf("MaskedText:\n%s\nwant:\n%s", got, want)
	}
	if scr.MaskedText() != scr.Text() {
		t.Error("MaskedText without masks differs from Text")
	}

	if scr.Line(0) != "RIG DEMO" {
		t.Errorf("the screen was changed by masking: %q", scr.Line(0))
	}
}
