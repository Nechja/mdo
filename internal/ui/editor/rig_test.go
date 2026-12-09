package editor

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

type bufferLines struct{ buf *buffer.Buffer }

func (s bufferLines) Len() int          { return s.buf.LineCount() }
func (s bufferLines) Line(i int) string { return s.buf.Line(i) }

type rig struct {
	t     *testing.T
	e     *Editor
	buf   *buffer.Buffer
	th    *theme.Theme
	frame *draw.Frame
	zones draw.Zones
	w, h  int
}

func plain(c *Config) {
	c.LineNumbers = false
	c.Wrap = false
}

func wrapped(c *Config) {
	c.LineNumbers = false
	c.Wrap = true
}

func newRig(t *testing.T, text string, w, h int, tweak func(*Config)) *rig {
	t.Helper()
	buf := buffer.NewFromBytes([]byte(text), buffer.Options{})
	md := markdown.NewCache(bufferLines{buf})
	buf.OnChange(func(ch buffer.Change) { md.Invalidate(ch.FirstLine, ch.OldLastLine, ch.NewLastLine) })
	e := New(buf, md)
	cfg := DefaultConfig()
	if tweak != nil {
		tweak(&cfg)
	}
	e.SetConfig(cfg)
	r := &rig{t: t, e: e, buf: buf, th: theme.NewRegistry().GetOrDefault(""), w: w, h: h}
	r.draw()
	return r
}

func (r *rig) draw() {
	r.frame = draw.NewFrame(r.w, r.h, r.th, icons.New("ascii"))
	r.e.Draw(r.frame.Canvas(), true)
	r.frame.CommitZones(&r.zones)
}

func (r *rig) exec(actions ...Action) {
	for _, a := range actions {
		r.e.Exec(a)
	}
	r.draw()
}

func (r *rig) repeat(a Action, n int) {
	for i := 0; i < n; i++ {
		r.e.Exec(a)
	}
	r.draw()
}

func (r *rig) mouse(e draw.MouseEvent) {
	r.zones.Dispatch(e)
	r.draw()
}

func (r *rig) press(x, y, clicks int) {
	r.mouse(draw.MouseEvent{X: x, Y: y, Action: draw.MousePress, Button: draw.ButtonLeft, Clicks: clicks})
}

func (r *rig) dragTo(x, y int) {
	r.mouse(draw.MouseEvent{X: x, Y: y, Action: draw.MouseDrag, Button: draw.ButtonLeft})
}

func (r *rig) release(x, y int) {
	r.mouse(draw.MouseEvent{X: x, Y: y, Action: draw.MouseRelease, Button: draw.ButtonLeft})
}

func (r *rig) click(x, y int) buffer.Pos {
	r.press(x, y, 1)
	r.release(x, y)
	return r.buf.Cursor()
}

func (r *rig) row(y int) string { return strings.Split(r.frame.PlainText(), "\n")[y] }

func (r *rig) style(role theme.Role) draw.Style { return draw.FromTheme(r.th.Style(role)) }

func (r *rig) wantCursor(line, col int) {
	r.t.Helper()
	if got := r.buf.Cursor(); got != (buffer.Pos{Line: line, Col: col}) {
		r.t.Fatalf("cursor = %+v, want {%d %d}", got, line, col)
	}
}

func (r *rig) wantSelection(anchor, head buffer.Pos) {
	r.t.Helper()
	if got := r.buf.Selection(); got.Anchor != anchor || got.Head != head {
		r.t.Fatalf("selection = %+v, want %+v -> %+v", got, anchor, head)
	}
}

func (r *rig) wantScreenCursor(x, y int) {
	r.t.Helper()
	if c := r.frame.Cursor(); !c.Visible || c.X != x || c.Y != y {
		r.t.Fatalf("screen cursor = %+v, want (%d,%d)", c, x, y)
	}
}

func numbered(n int) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %d", i)
	}
	return strings.Join(lines, "\n")
}

func at(line, col int) buffer.Pos { return buffer.Pos{Line: line, Col: col} }
