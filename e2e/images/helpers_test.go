package images

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const (
	lightConfig = "theme = \"rainbow-light\"\n[ui]\n"
	asciiConfig = "[ui]\nicons = \"ascii\"\n"
)

var (
	red  = color.NRGBA{0xE4, 0x03, 0x03, 0xFF}
	blue = color.NRGBA{0x00, 0x4D, 0xFF, 0xFF}
)

func rigColor(c color.NRGBA) rig.Color { return rig.RGB(c.R, c.G, c.B) }

func flag(w, h int) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := red
			if y >= h/2 {
				c = blue
			}
			m.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func ball(w, h int) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy, r := float64(w)/2, float64(h)/2, float64(min(w, h))/2
	for y := range h {
		for x := range w {
			dx, dy := (float64(x)+0.5-cx)/r, (float64(y)+0.5-cy)/r
			if dx*dx+dy*dy > 1 {
				continue
			}
			m.SetNRGBA(x, y, color.NRGBA{uint8(255 * x / w), uint8(200 * y / h), 0xC0, 0xFF})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func writeBytes(t testing.TB, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func vault(t testing.TB, notes map[string]string, pictures map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range notes {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	for name, data := range pictures {
		writeBytes(t, filepath.Join(dir, name), data)
	}
	return dir
}

func open(t testing.TB, dir, note string, l harness.Launch) *rig.Term {
	t.Helper()
	l.Dir = dir
	l.Args = append([]string{".", note}, l.Args...)
	if l.Cols == 0 {
		l.Cols, l.Rows = 120, 36
	}
	tm := harness.Start(t, l)
	tm.WaitFor(filepath.Base(note))
	return tm
}

type spot struct{ x, y int }

func halfBlocks(s *rig.Screen, top, bottom rig.Color) []spot {
	var out []spot
	cols, rows := s.Size()
	for y := range rows {
		for x := range cols {
			c := s.Cell(x, y)
			if c.Content == "▀" && c.Fg == top && c.Bg == bottom {
				out = append(out, spot{x, y})
			}
		}
	}
	return out
}

func waitForPicture(t testing.TB, tm *rig.Term, top, bottom rig.Color, cells int) (*rig.Screen, []spot) {
	t.Helper()
	var found []spot
	s := tm.WaitForFunc("the picture drawn in half blocks", func(s *rig.Screen) bool {
		found = halfBlocks(s, top, bottom)
		return len(found) >= cells
	})
	return s, found
}

func runCommand(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("Type a command")
}

func readFile(t testing.TB, path string) string { return harness.ReadFile(t, path) }

func lineOf(s *rig.Screen, text string) int {
	_, rows := s.Size()
	for y := range rows {
		if strings.Contains(s.Line(y), text) {
			return y
		}
	}
	return -1
}
