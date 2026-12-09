package rig

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

func (tm *Term) ExpectText(text string, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	return tm.WaitFor(text, timeout...)
}

func (tm *Term) ExpectNoText(text string, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	return tm.WaitGone(text, timeout...)
}

func (tm *Term) ExpectLine(y int, text string, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	scr, ok, why := tm.wait(tm.timeout(timeout), func(s *Screen) bool { return s.Line(y) == text })
	if !ok {
		tm.failf("%s waiting for row %d to be %q; it is %q", why, y, text, scr.Line(y))
	}
	return scr
}

func (tm *Term) ExpectCellFg(x, y int, want Color, tolerance ...int) *Screen {
	tm.t.Helper()
	return tm.expectColor("foreground", x, y, want, tolerance, func(c Cell) Color { return c.Fg })
}

func (tm *Term) ExpectCellBg(x, y int, want Color, tolerance ...int) *Screen {
	tm.t.Helper()
	return tm.expectColor("background", x, y, want, tolerance, func(c Cell) Color { return c.Bg })
}

func (tm *Term) expectColor(which string, x, y int, want Color, tolerance []int, get func(Cell) Color) *Screen {
	tm.t.Helper()
	tol := 0
	if len(tolerance) > 0 {
		tol = tolerance[0]
	}
	scr, ok, why := tm.wait(tm.s.timeout, func(s *Screen) bool { return get(s.Cell(x, y)).Near(want, tol) })
	if !ok {
		tm.failf("%s waiting for the %s of cell (%d,%d) to be %s (tolerance %d); the cell is %s",
			why, which, x, y, want, tol, scr.Cell(x, y))
	}
	return scr
}

func (tm *Term) ExpectStyleAt(text string, pred func(Cell) bool, timeout ...time.Duration) *Screen {
	tm.t.Helper()

	bad := func(s *Screen) (Pos, bool, bool) {
		x, y, found := s.Find(text)
		if !found {
			return Pos{}, false, false
		}
		for _, p := range s.cellsOf(x, y, text) {
			if !pred(s.Cell(p.X, p.Y)) {
				return p, true, true
			}
		}
		return Pos{}, true, false
	}
	scr, ok, why := tm.wait(tm.timeout(timeout), func(s *Screen) bool {
		_, found, failed := bad(s)
		return found && !failed
	})
	if !ok {
		p, found, _ := bad(scr)
		if !found {
			tm.failf("%s waiting for text %q with the expected style; the text is not on the screen", why, text)
		}
		tm.failf("%s waiting for text %q to have the expected style; cell (%d,%d) is %s",
			why, text, p.X, p.Y, scr.Cell(p.X, p.Y))
	}
	return scr
}

func (s *Screen) cellsOf(x, y int, text string) []Pos {
	var cells []Pos
	for rest := len(text); rest > 0 && x < s.cols; x++ {
		c := s.Cell(x, y)
		if c.Width == 0 {
			continue
		}
		cells = append(cells, Pos{X: x, Y: y})
		rest -= len(c.Content)
	}
	return cells
}

func (tm *Term) ExpectCursorAt(x, y int, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	scr, ok, why := tm.wait(tm.timeout(timeout), func(s *Screen) bool {
		return s.CursorVisible && s.Cursor == Pos{X: x, Y: y}
	})
	if !ok {
		state := "hidden"
		if scr.CursorVisible {
			state = "visible"
		}
		tm.failf("%s waiting for a visible cursor at (%d,%d); it is at (%d,%d), %s",
			why, x, y, scr.Cursor.X, scr.Cursor.Y, state)
	}
	return scr
}

func (tm *Term) ExpectTitle(title string, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	scr, ok, why := tm.wait(tm.timeout(timeout), func(s *Screen) bool { return s.Title == title })
	if !ok {
		tm.failf("%s waiting for the window title %q; it is %q", why, title, scr.Title)
	}
	return scr
}

func (tm *Term) ExpectClipboard(text string, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	last := func(s *Screen) (string, bool) {
		for i := len(s.Clipboard) - 1; i >= 0; i-- {
			if s.Clipboard[i].Selection == 'c' {
				return s.Clipboard[i].Text, true
			}
		}
		return "", false
	}
	scr, ok, why := tm.wait(tm.timeout(timeout), func(s *Screen) bool {
		got, any := last(s)
		return any && got == text
	})
	if !ok {
		if got, any := last(scr); any {
			tm.failf("%s waiting for the clipboard to be set to %q; the last write was %q", why, text, got)
		}
		tm.failf("%s waiting for the clipboard to be set to %q; the program has written nothing to it", why, text)
	}
	return scr
}

type Mask struct {
	rect    bool
	x, y    int
	w, h    int
	pattern *regexp.Regexp
}

const maskRune = '▒'

func MaskRect(x, y, w, h int) Mask {
	return Mask{rect: true, x: x, y: y, w: w, h: h}
}

func MaskLine(y int) Mask {
	return Mask{rect: true, x: 0, y: y, w: 1 << 20, h: 1}
}

func MaskPattern(expr string) Mask {
	return Mask{pattern: regexp.MustCompile(expr)}
}

func (s *Screen) MaskedText(masks ...Mask) string {
	masked := *s
	masked.cells = append([]Cell(nil), s.cells...)
	for _, m := range masks {
		if !m.rect {
			continue
		}
		for y := max(m.y, 0); y < min(m.y+m.h, s.rows); y++ {
			for x := max(m.x, 0); x < min(m.x+m.w, s.cols); x++ {
				c := &masked.cells[y*s.cols+x]
				c.Content, c.Width = string(maskRune), 1
			}
		}
	}
	lines := masked.Lines()
	for _, m := range masks {
		if m.pattern == nil {
			continue
		}
		for i, line := range lines {
			lines[i] = m.pattern.ReplaceAllStringFunc(line, func(match string) string {
				return strings.Repeat(string(maskRune), utf8.RuneCountInString(match))
			})
		}
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func (tm *Term) goldenPath(name string) string {
	return filepath.Join("testdata", "golden", sanitizePath(tm.t.Name()), sanitizeName(name)+".txt")
}

func (tm *Term) ExpectGolden(name string, masks ...Mask) *Screen {
	tm.t.Helper()
	path := tm.goldenPath(name)

	if Updating() {
		scr := tm.WaitStable(250 * time.Millisecond)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tm.failf("ExpectGolden(%q): %v", name, err)
		}
		if err := os.WriteFile(path, []byte(scr.MaskedText(masks...)+"\n"), 0o644); err != nil {
			tm.failf("ExpectGolden(%q): %v", name, err)
		}
		tm.t.Logf("rig: wrote golden file %s", path)
		return scr
	}

	data, err := os.ReadFile(path)
	if err != nil {
		tm.failf("ExpectGolden(%q): %v\nrun the test with -update to create the golden file", name, err)
	}
	want := strings.TrimRight(string(data), "\n")
	scr, ok, why := tm.wait(tm.s.timeout, func(s *Screen) bool { return s.MaskedText(masks...) == want })
	if !ok {
		tm.failf("%s waiting for the screen to match the golden file %s\n%s\nrun the test with -update if the new screen is right",
			why, path, diffLines(want, scr.MaskedText(masks...)))
	}
	return scr
}

func diffLines(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var b strings.Builder
	for i := 0; i < max(len(w), len(g)); i++ {
		var wl, gl string
		if i < len(w) {
			wl = w[i]
		}
		if i < len(g) {
			gl = g[i]
		}
		if wl != gl {
			fmt.Fprintf(&b, "row %d:\n  want %q\n  got  %q\n", i, wl, gl)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
