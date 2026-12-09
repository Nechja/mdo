package draw

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

func slowFill(c Canvas, r Rect, glyph string, st Style) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c.Set(x, y, glyph, 1, st)
		}
	}
}

func scribble(rng *rand.Rand, c Canvas, n int) {
	w, h := c.Size()
	glyphs := []string{"a", "界", "b", "🙂", "c"}
	for range n {
		g := glyphs[rng.Intn(len(glyphs))]
		c.Set(rng.Intn(w+2)-1, rng.Intn(h+2)-1, g, TextWidth(g), Style{FG: RGB(uint8(rng.Intn(256)), 0, 0)})
	}
}

func TestFillWithMatchesCellByCellSet(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for trial := range 400 {
		fast, slow := testFrame(13, 7), testFrame(13, 7)
		seed := rng.Int63()
		scribble(rand.New(rand.NewSource(seed)), fast.Canvas(), 40)
		scribble(rand.New(rand.NewSource(seed)), slow.Canvas(), 40)
		clip := Rect{X: rng.Intn(6) - 1, Y: rng.Intn(4) - 1, W: rng.Intn(14), H: rng.Intn(8)}
		r := Rect{X: rng.Intn(10) - 3, Y: rng.Intn(6) - 2, W: rng.Intn(16), H: rng.Intn(9)}
		st := Style{BG: RGB(1, 2, 3), Attr: Bold}
		fast.Canvas().Sub(clip).FillWith(r, "x", st)
		slowFill(slow.Canvas().Sub(clip), r, "x", st)
		if !slices.Equal(fast.cells, slow.cells) {
			t.Fatalf("trial %d clip %+v rect %+v:\nfast %q\nslow %q", trial, clip, r, fast.PlainText(), slow.PlainText())
		}
	}
}

func paintScene(f *Frame, seed int64) {
	c := f.Canvas()
	c.Clear(Style{BG: RGB(9, 9, 9)})
	scribble(rand.New(rand.NewSource(seed)), c, 60)
	c.Sub(Rect{X: 2, Y: 1, W: 6, H: 3}).Fill(Rect{W: 10, H: 10}, Style{BG: RGB(40, 50, 60)})
	c.Text(1, 2, "héllo 界", Style{FG: RGB(200, 100, 50)})
	c.OnMouse(Rect{X: 1, Y: 1, W: 3, H: 2}, func(MouseEvent) {})
	c.Graphic(Rect{X: 9, Y: 3, W: 2, H: 2}, uint32(seed), func() []byte { return []byte{1} })
	c.ShowCursor(3, 3, CursorBlock)
}

func TestReusedFrameRendersLikeAFreshOne(t *testing.T) {
	th := theme.NewRegistry().GetOrDefault("rainbow-dark")
	ic := icons.New(icons.KindUnicode)
	reused := &Frame{}
	sizes := [][2]int{{12, 6}, {20, 9}, {5, 3}, {20, 9}, {0, 4}, {12, 6}}
	for i, size := range sizes {
		reused.Reset(size[0], size[1], th, ic, Style{BG: RGB(9, 9, 9)})
		paintScene(reused, int64(i))
		fresh := NewFrame(size[0], size[1], th, ic)
		paintScene(fresh, int64(i))
		if got, want := reused.String(), fresh.String(); got != want {
			t.Fatalf("size %v: reused frame differs\ngot  %q\nwant %q", size, got, want)
		}
		if reused.Cursor() != fresh.Cursor() || !slices.EqualFunc(reused.Graphics(), fresh.Graphics(), func(a, b Graphic) bool {
			return a.Rect == b.Rect && a.ID == b.ID && a.Hidden == b.Hidden
		}) {
			t.Fatalf("size %v: cursor or graphics differ", size)
		}
		if len(reused.zones) != len(fresh.zones) {
			t.Fatalf("size %v: zones %d, want %d", size, len(reused.zones), len(fresh.zones))
		}
	}
}

func TestResetDoesNotDisturbCommittedZones(t *testing.T) {
	f := testFrame(8, 4)
	hit := ""
	f.Canvas().OnMouse(Rect{W: 8, H: 4}, func(MouseEvent) { hit = "first" })
	z := commit(f)
	f.Reset(8, 4, f.theme, f.icons, Style{})
	f.Canvas().OnMouse(Rect{W: 8, H: 4}, func(MouseEvent) { hit = "second" })
	z.Dispatch(MouseEvent{X: 1, Y: 1, Action: MousePress, Button: ButtonLeft})
	if hit != "first" {
		t.Fatalf("committed zones changed after reset: %q", hit)
	}
}

func TestResetClearsCursorAndGraphics(t *testing.T) {
	f := testFrame(10, 5)
	paintScene(f, 3)
	f.Reset(10, 5, f.theme, f.icons, Style{})
	if f.Cursor().Visible || len(f.Graphics()) != 0 || strings.TrimSpace(f.PlainText()) != "" {
		t.Fatalf("reset kept state: cursor %+v graphics %d text %q", f.Cursor(), len(f.Graphics()), f.PlainText())
	}
}

func TestColourSequencesUseDecimalComponents(t *testing.T) {
	var b strings.Builder
	Style{FG: RGB(0, 99, 255), BG: RGB(100, 7, 10), UL: RGB(255, 255, 255), Underline: UnderlineCurly}.writeSGR(&b)
	want := "\x1b[0;4:3;58:2::255:255:255;38;2;0;99;255;48;2;100;7;10m"
	if b.String() != want {
		t.Fatalf("got %q want %q", b.String(), want)
	}
}

func BenchmarkFrameReset(b *testing.B) {
	th := theme.NewRegistry().GetOrDefault("rainbow-dark")
	ic := icons.New(icons.KindUnicode)
	f := &Frame{}
	b.ReportAllocs()
	for b.Loop() {
		f.Reset(200, 60, th, ic, Style{BG: RGB(1, 2, 3)})
	}
}

func BenchmarkNewFrameAndClear(b *testing.B) {
	th := theme.NewRegistry().GetOrDefault("rainbow-dark")
	ic := icons.New(icons.KindUnicode)
	b.ReportAllocs()
	for b.Loop() {
		NewFrame(200, 60, th, ic).Canvas().Clear(Style{BG: RGB(1, 2, 3)})
	}
}

func BenchmarkFillRows(b *testing.B) {
	f := testFrame(200, 60)
	c := f.Canvas().Sub(Rect{X: 30, Y: 2, W: 150, H: 50})
	b.ReportAllocs()
	for b.Loop() {
		for y := range 50 {
			c.Fill(Rect{Y: y, W: 150, H: 1}, Style{BG: RGB(1, 2, 3)})
		}
	}
}

func BenchmarkFillRowsCellByCell(b *testing.B) {
	f := testFrame(200, 60)
	c := f.Canvas().Sub(Rect{X: 30, Y: 2, W: 150, H: 50})
	b.ReportAllocs()
	for b.Loop() {
		for y := range 50 {
			slowFill(c, Rect{Y: y, W: 150, H: 1}, " ", Style{BG: RGB(1, 2, 3)})
		}
	}
}

func TestAResetFrameKeepsNoStyleFromItsLastUse(t *testing.T) {
	f := testFrame(4, 3)
	f.Canvas().Set(3, 1, "┃", 1, Style{FG: RGB(200, 0, 0), BG: RGB(1, 1, 1), Attr: Bold})
	bg := Style{BG: RGB(9, 9, 9)}
	f.Reset(4, 3, nil, icons.Set{}, bg)
	if c := f.CellAt(3, 1); c.Text != " " || c.Style != bg {
		t.Fatalf("a reused frame kept %+v", c)
	}
}
