package rig

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
)

const escGap = 150 * time.Millisecond

func (tm *Term) send(what, data string) {
	tm.t.Helper()
	s := tm.s
	if data == "" {
		return
	}
	deadline := time.NewTimer(s.timeout)
	defer deadline.Stop()
	for {
		s.mu.Lock()
		if !s.raw {
			s.raw = s.isRaw()
		}
		raw, done, changed := s.raw, s.outputDone || s.exited, s.changed
		wait := time.Until(s.lastEsc.Add(escGap))
		s.mu.Unlock()
		if done {
			tm.failf("%s: the program has exited", what)
		}
		if raw {
			if wait > 0 {
				time.Sleep(wait)
			}
			break
		}
		select {
		case <-changed:
		case <-deadline.C:
			tm.failf("%s: the program has not put the terminal into raw mode after %v, so it is not reading keys", what, s.timeout)
		}
	}

	s.mu.Lock()
	if data == "\x1b" {
		s.lastEsc = time.Now()
	}
	s.rec.input(data)
	s.lastInput = time.Now()
	s.mu.Unlock()
	s.in.push(data)
}

func (tm *Term) Type(text string) {
	tm.t.Helper()
	if !utf8.ValidString(text) {
		tm.failf("Type(%q): not valid UTF-8", text)
	}
	for _, r := range text {
		if (r < 0x20 && r != '\n' && r != '\t') || r == 0x7f {
			tm.failf("Type(%q): contains the control character %q; use Press for keys", text, r)
		}
	}
	tm.send(fmt.Sprintf("Type(%q)", text), strings.ReplaceAll(text, "\n", "\r"))
}

func (tm *Term) Press(keys ...string) {
	tm.t.Helper()
	for _, key := range keys {
		seq, err := encodeKey(key, tm.keyState())
		if err != nil {
			tm.failf("Press: %v", err)
		}
		tm.send(fmt.Sprintf("Press(%q)", key), seq)
	}
}

func (tm *Term) keyState() keyState {
	s := tm.s
	s.mu.Lock()
	defer s.mu.Unlock()
	return keyState{
		kitty:      len(s.kitty) > 0 && s.kitty[len(s.kitty)-1]&1 != 0,
		cursorKeys: s.modes[ansi.ModeCursorKeys.Mode()],
	}
}

func (tm *Term) Paste(text string) {
	tm.t.Helper()
	what := fmt.Sprintf("Paste(%q)", text)
	if tm.Screen().BracketedPaste {

		text = strings.ReplaceAll(text, ansi.BracketedPasteEnd, "")
		tm.send(what, ansi.BracketedPasteStart+text+ansi.BracketedPasteEnd)
		return
	}
	tm.send(what, strings.ReplaceAll(text, "\n", "\r"))
}

func (tm *Term) SendRaw(data string) {
	tm.t.Helper()
	tm.send(fmt.Sprintf("SendRaw(%q)", data), data)
}

func (tm *Term) Focus() {
	tm.t.Helper()
	tm.focus("Focus", ansi.Focus)
}

func (tm *Term) Blur() {
	tm.t.Helper()
	tm.focus("Blur", ansi.Blur)
}

func (tm *Term) focus(what, seq string) {
	tm.t.Helper()
	if _, ok, _ := tm.wait(tm.s.timeout, func(s *Screen) bool { return s.FocusEvents }); !ok {
		tm.failf("%s: the program has not enabled focus reporting (mode 1004)", what)
	}
	tm.send(what, seq)
}

func (tm *Term) Resize(cols, rows int) {
	tm.t.Helper()
	if cols <= 0 || rows <= 0 {
		tm.failf("Resize(%d, %d): the size must be positive", cols, rows)
	}
	s := tm.s
	s.mu.Lock()

	s.em.Resize(cols, rows)
	s.cols, s.rows = cols, rows
	s.rec.resize(cols, rows)
	s.seq++
	s.notifyLocked()
	s.mu.Unlock()
	if err := pty.Setsize(s.ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}); err != nil {
		tm.failf("Resize(%d, %d): %v", cols, rows, err)
	}
}

type MouseButton int

const (
	MouseLeft MouseButton = iota
	MouseMiddle
	MouseRight
)

func (b MouseButton) String() string {
	switch b {
	case MouseLeft:
		return "left"
	case MouseMiddle:
		return "middle"
	case MouseRight:
		return "right"
	}
	return fmt.Sprintf("MouseButton(%d)", int(b))
}

const (
	sgrMotion     = 32
	sgrNoButton   = 3
	sgrWheelUp    = 64
	sgrWheelDown  = 65
	sgrWheelLeft  = 66
	sgrWheelRight = 67
)

func joinMods(mods []Mod) Mod {
	var m Mod
	for _, mod := range mods {
		m |= mod
	}
	return m
}

func sgrMouse(code int, mods Mod, x, y int, release bool) string {
	if mods&Shift != 0 {
		code += 4
	}
	if mods&Alt != 0 {
		code += 8
	}
	if mods&Ctrl != 0 {
		code += 16
	}
	final := 'M'
	if release {
		final = 'm'
	}
	return fmt.Sprintf("\x1b[<%d;%d;%d%c", code, x+1, y+1, final)
}

func (tm *Term) mouse(what string, need MouseMode, x, y int) *Screen {
	tm.t.Helper()
	scr, ok, _ := tm.wait(tm.s.timeout, func(s *Screen) bool { return s.Mouse >= need && s.MouseSGR })
	if !ok {
		switch {
		case scr.Mouse == MouseOff:
			tm.failf("%s: the program has not enabled mouse reporting, so a terminal would not send it mouse events (set View.MouseMode)", what)
		case !scr.MouseSGR:
			tm.failf("%s: the program enabled mouse reporting without the SGR encoding (mode 1006), the only one the rig sends", what)
		default:
			tm.failf("%s: needs mouse mode %s, but the program has only enabled %s", what, need, scr.Mouse)
		}
	}
	if x < 0 || y < 0 || x >= scr.cols || y >= scr.rows {
		tm.failf("%s: (%d,%d) is outside the %dx%d screen", what, x, y, scr.cols, scr.rows)
	}
	return scr
}

func (tm *Term) MouseDown(x, y int, button MouseButton, mods ...Mod) {
	tm.t.Helper()
	what := fmt.Sprintf("MouseDown(%d, %d, %s)", x, y, button)
	tm.mouse(what, MouseClicks, x, y)
	tm.send(what, sgrMouse(int(button), joinMods(mods), x, y, false))
}

func (tm *Term) MouseUp(x, y int, button MouseButton, mods ...Mod) {
	tm.t.Helper()
	what := fmt.Sprintf("MouseUp(%d, %d, %s)", x, y, button)
	tm.mouse(what, MouseClicks, x, y)
	tm.send(what, sgrMouse(int(button), joinMods(mods), x, y, true))
}

func (tm *Term) click(what string, x, y int, button MouseButton, times int, mods []Mod) {
	tm.t.Helper()
	tm.mouse(what, MouseClicks, x, y)
	m := joinMods(mods)
	var b strings.Builder
	for i := 0; i < times; i++ {
		b.WriteString(sgrMouse(int(button), m, x, y, false))
		b.WriteString(sgrMouse(int(button), m, x, y, true))
	}
	tm.send(what, b.String())
}

func (tm *Term) Click(x, y int, mods ...Mod) {
	tm.t.Helper()
	tm.click(fmt.Sprintf("Click(%d, %d)", x, y), x, y, MouseLeft, 1, mods)
}

func (tm *Term) RightClick(x, y int, mods ...Mod) {
	tm.t.Helper()
	tm.click(fmt.Sprintf("RightClick(%d, %d)", x, y), x, y, MouseRight, 1, mods)
}

func (tm *Term) MiddleClick(x, y int, mods ...Mod) {
	tm.t.Helper()
	tm.click(fmt.Sprintf("MiddleClick(%d, %d)", x, y), x, y, MouseMiddle, 1, mods)
}

func (tm *Term) DoubleClick(x, y int, mods ...Mod) {
	tm.t.Helper()
	tm.click(fmt.Sprintf("DoubleClick(%d, %d)", x, y), x, y, MouseLeft, 2, mods)
}

func (tm *Term) TripleClick(x, y int, mods ...Mod) {
	tm.t.Helper()
	tm.click(fmt.Sprintf("TripleClick(%d, %d)", x, y), x, y, MouseLeft, 3, mods)
}

func (tm *Term) ClickText(text string, mods ...Mod) {
	tm.t.Helper()
	scr := tm.WaitFor(text)
	x, y, _ := scr.Find(text)
	tm.click(fmt.Sprintf("ClickText(%q) at (%d,%d)", text, x, y), x, y, MouseLeft, 1, mods)
}

func (tm *Term) Drag(x1, y1, x2, y2 int, mods ...Mod) {
	tm.t.Helper()
	tm.DragButton(MouseLeft, x1, y1, x2, y2, mods...)
}

func (tm *Term) DragButton(button MouseButton, x1, y1, x2, y2 int, mods ...Mod) {
	tm.t.Helper()
	what := fmt.Sprintf("Drag(%d, %d, %d, %d)", x1, y1, x2, y2)
	scr := tm.mouse(what, MouseClicks, x1, y1)
	tm.mouse(what, MouseClicks, x2, y2)
	m := joinMods(mods)

	var b strings.Builder
	b.WriteString(sgrMouse(int(button), m, x1, y1, false))

	if scr.Mouse >= MouseCellMotion {
		for _, p := range linePoints(x1, y1, x2, y2) {
			b.WriteString(sgrMouse(int(button)+sgrMotion, m, p.X, p.Y, false))
		}
	}
	b.WriteString(sgrMouse(int(button), m, x2, y2, true))
	tm.send(what, b.String())
}

func linePoints(x1, y1, x2, y2 int) []Pos {
	dx, dy := x2-x1, y2-y1
	steps := max(abs(dx), abs(dy))
	points := make([]Pos, 0, steps)
	last := Pos{X: x1, Y: y1}
	for i := 1; i <= steps; i++ {

		p := Pos{
			X: x1 + (2*dx*i+sign(dx)*steps)/(2*steps),
			Y: y1 + (2*dy*i+sign(dy)*steps)/(2*steps),
		}
		if p != last {
			points = append(points, p)
			last = p
		}
	}
	return points
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func sign(v int) int {
	switch {
	case v < 0:
		return -1
	case v > 0:
		return 1
	}
	return 0
}

func (tm *Term) MouseMove(x, y int, mods ...Mod) {
	tm.t.Helper()
	what := fmt.Sprintf("MouseMove(%d, %d)", x, y)
	tm.mouse(what, MouseAllMotion, x, y)
	tm.send(what, sgrMouse(sgrNoButton+sgrMotion, joinMods(mods), x, y, false))
}

func (tm *Term) Wheel(x, y, dy int, mods ...Mod) {
	tm.t.Helper()
	tm.wheel(fmt.Sprintf("Wheel(%d, %d, %d)", x, y, dy), x, y, dy, sgrWheelUp, sgrWheelDown, mods)
}

func (tm *Term) WheelH(x, y, dx int, mods ...Mod) {
	tm.t.Helper()
	tm.wheel(fmt.Sprintf("WheelH(%d, %d, %d)", x, y, dx), x, y, dx, sgrWheelLeft, sgrWheelRight, mods)
}

func (tm *Term) wheel(what string, x, y, n, negative, positive int, mods []Mod) {
	tm.t.Helper()
	tm.mouse(what, MouseClicks, x, y)
	code := positive
	if n < 0 {
		code, n = negative, -n
	}
	seq := sgrMouse(code, joinMods(mods), x, y, false)
	tm.send(what, strings.Repeat(seq, n))
}
