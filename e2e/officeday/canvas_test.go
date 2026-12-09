package officeday_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

type geometry struct {
	x0, y0 int
	zoom   int
	viewX  int
	viewY  int
}

func zoomOf(t testing.TB, s *rig.Screen) int {
	t.Helper()
	_, rows := s.Size()
	status := s.Line(rows - 1)
	at := strings.Index(status, "Zoom ")
	if at < 0 {
		t.Fatalf("no zoom in the status bar %q", status)
	}
	zoom := 0
	for _, r := range strings.TrimLeft(status[at+len("Zoom "):], "×x") {
		if r < '0' || r > '9' {
			break
		}
		zoom = zoom*10 + int(r-'0')
	}
	if zoom == 0 {
		t.Fatalf("zoom is not settled in %q", status)
	}
	return zoom
}

func locate(t testing.TB, tm *rig.Term) geometry {
	t.Helper()
	s := tm.WaitForFunc("a settled zoom", func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.Contains(s.Line(rows-1), "Zoom ") && !strings.Contains(s.Line(rows-1), "Zoom ×0")
	})
	g := geometry{zoom: zoomOf(t, s)}
	bx, by := find(t, s, "Write ")
	g.viewX, g.viewY = bx-4, by
	cols, rows := s.Size()
	left := g.viewX + 20
	g.x0, g.y0 = -1, -1
	for x := left; x < cols; x++ {
		if s.Cell(x, g.viewY+2).Content == "0" && (x == left || s.Cell(x-1, g.viewY+2).Content == " ") {
			g.x0 = x
			break
		}
	}
	for y := g.viewY + 3; y < rows-1; y++ {
		if s.Cell(g.viewX+18, y).Content == "0" && s.Cell(g.viewX+17, y).Content == " " {
			g.y0 = y
			break
		}
	}
	if g.x0 < 0 || g.y0 < 0 {
		t.Fatalf("pixel 0,0 is not on the rulers:\n%s", s.Text())
	}
	return g
}

func (g geometry) cell(x, y int) (int, int) {
	return g.x0 + x*g.zoom + g.zoom/2, g.y0 + y*g.zoom/2 + (g.zoom/2-1)/2
}

func (g geometry) probe(x, y int) (int, int) {
	return g.x0 + x*g.zoom + 1, g.y0 + y*g.zoom/2 + g.zoom/2 - 1
}

func dragPixels(tm *rig.Term, g geometry, button rig.MouseButton, x1, y1, x2, y2 int, mods ...rig.Mod) {
	ax, ay := g.cell(x1, y1)
	bx, by := g.cell(x2, y2)
	tm.DragButton(button, ax, ay, bx, by, mods...)
}

func clickPixel(tm *rig.Term, g geometry, x, y int) {
	cx, cy := g.cell(x, y)
	tm.Click(cx, cy)
}

func expectPixel(t testing.TB, tm *rig.Term, g geometry, x, y int, want rig.Color) {
	t.Helper()
	tm.MouseMove(g.viewX+40, g.viewY)
	cx, cy := g.probe(x, y)
	tm.ExpectCellBg(cx, cy, want)
}
