package draw

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

func testFrame(w, h int) *Frame {
	return NewFrame(w, h, theme.NewRegistry().GetOrDefault("rainbow-dark"), icons.New(icons.KindUnicode))
}

type recorder struct {
	events []string
}

func (r *recorder) handler(name string) MouseHandler {
	return func(e MouseEvent) {
		r.events = append(r.events, fmt.Sprintf("%s:%s@%d,%d", name, actionName(e.Action), e.X, e.Y))
	}
}

func (r *recorder) take() string {
	out := strings.Join(r.events, " ")
	r.events = nil
	return out
}

func actionName(a MouseAction) string {
	return [...]string{"press", "release", "drag", "hover", "wheel", "leave"}[a]
}

func commit(f *Frame) *Zones {
	z := &Zones{}
	f.CommitZones(z)
	return z
}

func press(x, y int) MouseEvent {
	return MouseEvent{X: x, Y: y, Action: MousePress, Button: ButtonLeft}
}

func at(action MouseAction, x, y int) MouseEvent { return MouseEvent{X: x, Y: y, Action: action} }

func TestTopmostZoneWins(t *testing.T) {
	f := testFrame(40, 10)
	c := f.Canvas()
	var rec recorder
	c.OnMouse(Rect{X: 0, Y: 0, W: 40, H: 10}, rec.handler("back"))
	c.OnMouse(Rect{X: 5, Y: 2, W: 10, H: 4}, rec.handler("middle"))
	c.OnMouse(Rect{X: 8, Y: 3, W: 3, H: 1}, rec.handler("front"))
	z := commit(f)
	cases := []struct {
		x, y int
		want string
	}{
		{9, 3, "front:press@1,0"},
		{7, 3, "middle:press@2,1"},
		{11, 3, "middle:press@6,1"},
		{0, 0, "back:press@0,0"},
		{39, 9, "back:press@39,9"},
		{14, 5, "middle:press@9,3"},
		{15, 5, "back:press@15,5"},
	}
	for _, tc := range cases {
		if !z.Dispatch(press(tc.x, tc.y)) {
			t.Fatalf("press at %d,%d was not handled", tc.x, tc.y)
		}
		z.Dispatch(at(MouseRelease, tc.x, tc.y))
		got := strings.Fields(rec.take())
		if len(got) != 2 || got[0] != tc.want {
			t.Errorf("press at %d,%d → %v, want %s", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestPressOutsideAnyZoneIsNotHandled(t *testing.T) {
	f := testFrame(20, 5)
	var rec recorder
	f.Canvas().OnMouse(Rect{X: 2, Y: 1, W: 3, H: 2}, rec.handler("zone"))
	z := commit(f)
	if z.Dispatch(press(10, 3)) || z.Capturing() {
		t.Fatal("a press on empty space must not be handled or captured")
	}
	if z.Dispatch(at(MouseDrag, 3, 1)) || z.Dispatch(at(MouseRelease, 3, 1)) {
		t.Fatal("drag/release without a captured press must not be delivered")
	}
	if got := rec.take(); got != "" {
		t.Fatalf("events = %q", got)
	}
}

func TestZoneCoordinatesAreRelativeToTheZoneInSubCanvases(t *testing.T) {
	f := testFrame(60, 20)
	sub := f.Canvas().Sub(Rect{X: 10, Y: 5, W: 20, H: 10}).Sub(Rect{X: 3, Y: 1, W: 10, H: 5})
	var got MouseEvent
	sub.OnMouse(Rect{X: 2, Y: 1, W: 5, H: 3}, func(e MouseEvent) { got = e })
	z := commit(f)
	if !z.Dispatch(press(17, 8)) {
		t.Fatal("press inside the nested zone was not handled")
	}
	if got.X != 2 || got.Y != 1 || got.ScreenX != 17 || got.ScreenY != 8 {
		t.Fatalf("event = %+v, want zone-relative 2,1 and screen 17,8", got)
	}
	if z.Dispatch(at(MouseRelease, 17, 8)); z.Dispatch(press(14, 8)) {
		t.Fatal("a press left of the zone must miss it")
	}
}

func TestClippedZoneKeepsCoordinatesRelativeToItsUnclippedOrigin(t *testing.T) {
	f := testFrame(60, 20)
	sub := f.Canvas().Sub(Rect{X: 10, Y: 5, W: 20, H: 10})
	var rec recorder
	sub.OnMouse(Rect{X: -3, Y: -2, W: 10, H: 10}, rec.handler("clipped"))
	sub.OnMouse(Rect{X: 15, Y: 8, W: 30, H: 30}, rec.handler("overflow"))
	sub.OnMouse(Rect{X: 40, Y: 0, W: 5, H: 5}, rec.handler("outside"))
	z := commit(f)
	if !z.Dispatch(press(10, 5)) {
		t.Fatal("the visible part of a clipped zone must be clickable")
	}
	z.Dispatch(at(MouseRelease, 10, 5))
	if got := rec.take(); got != "clipped:press@3,2 clipped:release@3,2" {
		t.Fatalf("clipped zone events = %q", got)
	}
	if z.Dispatch(press(8, 4)) {
		t.Fatal("the clipped-away part of a zone must not be clickable")
	}
	if !z.Dispatch(press(29, 14)) {
		t.Fatal("bottom-right visible cell of the overflowing zone")
	}
	z.Dispatch(at(MouseRelease, 29, 14))
	if got := rec.take(); got != "overflow:press@4,1 overflow:release@4,1" {
		t.Fatalf("overflow zone events = %q", got)
	}
	if z.Dispatch(press(30, 14)) || z.Dispatch(press(52, 6)) {
		t.Fatal("zones never extend past the canvas clip")
	}
}

func TestPressCapturesDragAndReleaseEvenOutsideTheZone(t *testing.T) {
	f := testFrame(40, 10)
	c := f.Canvas()
	var rec recorder
	c.OnMouse(Rect{X: 0, Y: 0, W: 40, H: 10}, rec.handler("back"))
	c.OnMouse(Rect{X: 10, Y: 2, W: 5, H: 3}, rec.handler("grip"))
	z := commit(f)
	z.Dispatch(press(11, 3))
	if !z.Capturing() {
		t.Fatal("a handled press captures the mouse")
	}
	if !z.Dispatch(at(MouseDrag, 30, 8)) || !z.Dispatch(at(MouseDrag, 2, 0)) {
		t.Fatal("drags after a press must be delivered")
	}
	next := testFrame(40, 10)
	next.Canvas().OnMouse(Rect{X: 0, Y: 0, W: 40, H: 10}, rec.handler("redrawn"))
	next.CommitZones(z)
	if !z.Dispatch(at(MouseDrag, 39, 9)) || !z.Dispatch(at(MouseRelease, 0, 9)) {
		t.Fatal("the capture must survive a redraw")
	}
	want := "grip:press@1,1 grip:drag@20,6 grip:drag@-8,-2 grip:drag@29,7 grip:release@-10,7"
	if got := rec.take(); got != want {
		t.Fatalf("events = %q\n      want %q", got, want)
	}
	if z.Capturing() || z.Dispatch(at(MouseDrag, 11, 3)) {
		t.Fatal("release ends the capture")
	}
	if got := rec.take(); got != "" {
		t.Fatalf("events after release = %q", got)
	}
}

func TestHoverEntersAndLeavesZones(t *testing.T) {
	f := testFrame(40, 10)
	c := f.Canvas()
	var rec recorder
	c.OnMouse(Rect{X: 0, Y: 0, W: 10, H: 1}, rec.handler("a"))
	c.OnMouse(Rect{X: 10, Y: 0, W: 10, H: 1}, rec.handler("b"))
	z := commit(f)
	steps := []struct {
		x, y    int
		handled bool
		want    string
	}{
		{2, 0, true, "a:hover@2,0"},
		{5, 0, true, "a:hover@5,0"},
		{12, 0, true, "a:leave@12,0 b:hover@2,0"},
		{30, 5, false, "b:leave@20,5"},
		{31, 5, false, ""},
		{9, 0, true, "a:hover@9,0"},
	}
	for i, s := range steps {
		if handled := z.Dispatch(at(MouseHover, s.x, s.y)); handled != s.handled {
			t.Fatalf("step %d: handled = %v", i, handled)
		}
		if got := rec.take(); got != s.want {
			t.Fatalf("step %d: events = %q, want %q", i, got, s.want)
		}
	}
	next := testFrame(40, 10)
	next.Canvas().OnMouse(Rect{X: 0, Y: 0, W: 10, H: 1}, rec.handler("a2"))
	next.CommitZones(z)
	z.Dispatch(at(MouseHover, 8, 0))
	if got := rec.take(); got != "a2:hover@8,0" {
		t.Fatalf("hovering the same rect after a redraw must not leave it, events = %q", got)
	}
}

func TestBlockMouseSwallowsEventsForZonesBelow(t *testing.T) {
	f := testFrame(40, 10)
	c := f.Canvas()
	var rec recorder
	c.OnMouse(Rect{X: 0, Y: 0, W: 40, H: 10}, rec.handler("below"))
	c.BlockMouse(Rect{X: 10, Y: 2, W: 10, H: 5})
	c.OnMouse(Rect{X: 12, Y: 3, W: 2, H: 1}, rec.handler("button"))
	z := commit(f)
	for _, e := range []MouseEvent{press(11, 2), at(MouseRelease, 11, 2), at(MouseHover, 15, 4), {X: 15, Y: 4, Action: MouseWheel, WheelY: 1}} {
		if !z.Dispatch(e) {
			t.Fatalf("%s over the blocked area must count as handled", actionName(e.Action))
		}
	}
	if got := rec.take(); got != "" {
		t.Fatalf("blocked events leaked: %q", got)
	}
	z.Dispatch(press(12, 3))
	z.Dispatch(at(MouseRelease, 12, 3))
	z.Dispatch(MouseEvent{X: 3, Y: 3, Action: MouseWheel, WheelY: -1})
	if got := rec.take(); got != "button:press@0,0 button:release@0,0 below:wheel@3,3" {
		t.Fatalf("events = %q", got)
	}
}

func TestZoneWithNilHandlerMakesAnUnhandledHole(t *testing.T) {
	f := testFrame(20, 5)
	c := f.Canvas()
	var rec recorder
	c.OnMouse(Rect{X: 0, Y: 0, W: 20, H: 5}, rec.handler("below"))
	c.OnMouse(Rect{X: 5, Y: 1, W: 5, H: 2}, nil)
	z := commit(f)
	if z.Dispatch(press(6, 1)) || rec.take() != "" {
		t.Fatal("a nil-handler zone hides the zones below without handling the event")
	}
}

func rowCells(f *Frame, y int) string {
	w, _ := f.Size()
	var b strings.Builder
	for x := 0; x < w; x++ {
		cell := f.CellAt(x, y)
		fmt.Fprintf(&b, "[%s/%d]", cell.Text, cell.Width)
	}
	return b.String()
}

func assertWideCellsConsistent(t *testing.T, f *Frame) {
	t.Helper()
	w, h := f.Size()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cell := f.CellAt(x, y)
			switch cell.Width {
			case 2:
				if x+1 >= w || f.CellAt(x+1, y).Width != 0 {
					t.Fatalf("wide cell at %d,%d has no continuation: %s", x, y, rowCells(f, y))
				}
			case 0:
				if x == 0 || f.CellAt(x-1, y).Width != 2 {
					t.Fatalf("orphan continuation cell at %d,%d: %s", x, y, rowCells(f, y))
				}
			case 1:
				if cell.Text == "" {
					t.Fatalf("empty cell at %d,%d: %s", x, y, rowCells(f, y))
				}
			default:
				t.Fatalf("cell width %d at %d,%d", cell.Width, x, y)
			}
		}
	}
}

func TestWideCharacterAtTheFrameEdgeBecomesASpace(t *testing.T) {
	f := testFrame(5, 1)
	used := f.Canvas().Text(0, 0, "ab日本", Style{})
	if got := f.PlainText(); got != "ab日" {
		t.Fatalf("frame = %q (cells %s)", got, rowCells(f, 0))
	}
	if last := f.CellAt(4, 0); last.Text != " " || last.Width != 1 {
		t.Fatalf("the half-visible wide char must be drawn as one blank cell, got %+v", last)
	}
	if used != 6 {
		t.Fatalf("Text reports the full advance, got %d", used)
	}
	assertWideCellsConsistent(t, f)
}

func TestWideCharacterAtASubCanvasClipEdgeDoesNotSpill(t *testing.T) {
	f := testFrame(8, 1)
	c := f.Canvas()
	c.Text(0, 0, "........", Style{})
	c.Sub(Rect{X: 2, Y: 0, W: 3, H: 1}).Text(0, 0, "a日本", Style{})
	if got := f.PlainText(); got != "..a日..." {
		t.Fatalf("frame = %q", got)
	}
	c.Sub(Rect{X: 2, Y: 0, W: 3, H: 1}).Text(-1, 0, "日本語", Style{})
	if got := f.PlainText(); got != ".. 本..." {
		t.Fatalf("a wide char cut by the left clip edge leaves a blank, frame = %q (cells %s)", got, rowCells(f, 0))
	}
	assertWideCellsConsistent(t, f)
}

func TestOverwritingHalfOfAWideCharacterBlanksTheOtherHalf(t *testing.T) {
	f := testFrame(6, 1)
	c := f.Canvas()
	c.Text(0, 0, "日本語", Style{})
	c.Set(3, 0, "x", 1, Style{})
	if got := rowCells(f, 0); got != "[日/2][/0][ /1][x/1][語/2][/0]" {
		t.Fatalf("overwriting the right half: %s", got)
	}
	c.Set(4, 0, "y", 1, Style{})
	if got := rowCells(f, 0); got != "[日/2][/0][ /1][x/1][y/1][ /1]" {
		t.Fatalf("overwriting the left half: %s", got)
	}
	c.Text(1, 0, "本", Style{})
	if got := rowCells(f, 0); got != "[ /1][本/2][/0][x/1][y/1][ /1]" {
		t.Fatalf("a wide char over the right half of another: %s", got)
	}
	c.Text(0, 0, "語", Style{})
	if got := rowCells(f, 0); got != "[語/2][/0][ /1][x/1][y/1][ /1]" {
		t.Fatalf("a wide char over the left half of another: %s", got)
	}
	assertWideCellsConsistent(t, f)
}

func TestSubCanvasOverwritingAWideCharacterStraddlingItsEdge(t *testing.T) {
	f := testFrame(6, 1)
	c := f.Canvas()
	c.Text(1, 0, "日", Style{})
	c.Text(4, 0, "本", Style{})
	c.Sub(Rect{X: 2, Y: 0, W: 3, H: 1}).Fill(Rect{W: 3, H: 1}, Style{})
	if got := rowCells(f, 0); got != "[ /1][ /1][ /1][ /1][ /1][ /1]" {
		t.Fatalf("filling over halves of wide chars must blank the halves outside the clip too: %s", got)
	}
}

func TestRandomWritesKeepWideCellsConsistent(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	pieces := []string{"a", "日", "本語", "é", "👍", "x y", "한", "…", "ｗ", "é", "👨‍👩‍👧"}
	for round := 0; round < 200; round++ {
		f := testFrame(12, 3)
		for i := 0; i < 40; i++ {
			clip := Rect{X: rng.Intn(12), Y: rng.Intn(3), W: 1 + rng.Intn(12), H: 1 + rng.Intn(3)}
			c := f.Canvas().Sub(clip)
			text := pieces[rng.Intn(len(pieces))] + pieces[rng.Intn(len(pieces))]
			switch rng.Intn(3) {
			case 0:
				c.Text(rng.Intn(14)-2, rng.Intn(3), text, Style{})
			case 1:
				c.TextTruncated(rng.Intn(14)-2, rng.Intn(3), rng.Intn(8), text, Style{})
			default:
				c.Fill(Rect{X: rng.Intn(6), Y: 0, W: rng.Intn(6), H: 2}, Style{})
			}
		}
		assertWideCellsConsistent(t, f)
		for _, line := range strings.Split(f.PlainText(), "\n") {
			if TextWidth(line) > 12 {
				t.Fatalf("row wider than the frame: %q", line)
			}
		}
	}
}

func TestTextReplacesControlAndUnrenderableClusters(t *testing.T) {
	f := testFrame(10, 1)
	used := f.Canvas().Text(0, 0, "a\tb\nc\x00d", Style{})
	if got := f.PlainText(); got != "a b c·d" || used != 7 {
		t.Fatalf("frame = %q used = %d", got, used)
	}
}

func TestScrollbarThumbExtremes(t *testing.T) {
	cases := []struct {
		bar         Scrollbar
		track       int
		start, size int
	}{
		{Scrollbar{Total: 100, Visible: 10, Offset: 0}, 10, 0, 1},
		{Scrollbar{Total: 100, Visible: 10, Offset: 90}, 10, 9, 1},
		{Scrollbar{Total: 100, Visible: 10, Offset: 500}, 10, 9, 1},
		{Scrollbar{Total: 100, Visible: 10, Offset: -5}, 10, 0, 1},
		{Scrollbar{Total: 100000, Visible: 20, Offset: 50000}, 20, 10, 1},
		{Scrollbar{Total: 40, Visible: 20, Offset: 20}, 20, 10, 10},
		{Scrollbar{Total: 21, Visible: 20, Offset: 1}, 20, 1, 19},
		{Scrollbar{Total: 10, Visible: 20, Offset: 0}, 20, 0, 20},
		{Scrollbar{Total: 20, Visible: 20, Offset: 0}, 20, 0, 20},
		{Scrollbar{Total: 50, Visible: 0, Offset: 3}, 7, 0, 7},
		{Scrollbar{Total: 100, Visible: 10, Offset: 50}, 0, 0, 0},
		{Scrollbar{Total: 100, Visible: 10, Offset: 50}, 1, 0, 1},
	}
	for _, tc := range cases {
		start, size := tc.bar.Thumb(tc.track)
		if start != tc.start || size != tc.size {
			t.Errorf("%+v.Thumb(%d) = %d,%d want %d,%d", tc.bar, tc.track, start, size, tc.start, tc.size)
		}
	}
}

func TestScrollbarThumbStaysInsideTrackAndMovesMonotonically(t *testing.T) {
	for _, total := range []int{11, 25, 100, 403, 5000} {
		for _, visible := range []int{1, 5, 10, 24} {
			for _, track := range []int{1, 2, 5, 10, 24, 37} {
				bar := Scrollbar{Total: total, Visible: visible}
				if !bar.Needed() {
					continue
				}
				previous := 0
				for offset := 0; offset <= bar.MaxOffset(); offset++ {
					bar.Offset = offset
					start, size := bar.Thumb(track)
					if size < 1 || start < 0 || start+size > track {
						t.Fatalf("%+v track %d: thumb %d+%d leaves the track", bar, track, start, size)
					}
					if start < previous {
						t.Fatalf("%+v track %d: thumb moved up from %d to %d while scrolling down", bar, track, previous, start)
					}
					previous = start
				}
				bar.Offset = 0
				if start, _ := bar.Thumb(track); start != 0 {
					t.Fatalf("%+v track %d: top offset must put the thumb at the top, got %d", bar, track, start)
				}
				bar.Offset = bar.MaxOffset()
				if start, size := bar.Thumb(track); start+size != track {
					t.Fatalf("%+v track %d: bottom offset must put the thumb at the bottom, got %d+%d", bar, track, start, size)
				}
			}
		}
	}
}

func TestScrollbarOffsetForThumbRoundTrip(t *testing.T) {
	for _, total := range []int{11, 25, 100, 403, 5000} {
		for _, visible := range []int{1, 5, 10, 24} {
			for _, track := range []int{2, 5, 10, 24, 37} {
				bar := Scrollbar{Total: total, Visible: visible}
				if !bar.Needed() {
					continue
				}
				_, size := bar.Thumb(track)
				free := track - size
				if got := bar.OffsetForThumb(track, 0); got != 0 {
					t.Fatalf("%+v track %d: thumb at top → offset %d", bar, track, got)
				}
				if got := bar.OffsetForThumb(track, free); free > 0 && got != bar.MaxOffset() {
					t.Fatalf("%+v track %d: thumb at bottom → offset %d, want %d", bar, track, got, bar.MaxOffset())
				}
				if got := bar.OffsetForThumb(track, -9); got != 0 {
					t.Fatalf("%+v track %d: dragging above the track → %d", bar, track, got)
				}
				if got := bar.OffsetForThumb(track, track+9); free > 0 && got != bar.MaxOffset() {
					t.Fatalf("%+v track %d: dragging below the track → %d", bar, track, got)
				}
				for thumb := 0; thumb <= free; thumb++ {
					offset := bar.OffsetForThumb(track, thumb)
					if offset < 0 || offset > bar.MaxOffset() {
						t.Fatalf("%+v track %d thumb %d: offset %d out of range", bar, track, thumb, offset)
					}
					if bar.MaxOffset() < free {
						continue
					}
					moved := bar
					moved.Offset = offset
					if back, _ := moved.Thumb(track); back != thumb {
						t.Fatalf("%+v track %d: thumb %d → offset %d → thumb %d", bar, track, thumb, offset, back)
					}
				}
			}
		}
	}
}

func TestScrollbarWithoutFreeTrackMapsEverythingToTop(t *testing.T) {
	bar := Scrollbar{Total: 100, Visible: 10, Offset: 40}
	if got := bar.OffsetForThumb(1, 0); got != 0 {
		t.Fatalf("offset = %d", got)
	}
	if got := (Scrollbar{Total: 5, Visible: 10}).OffsetForThumb(10, 4); got != 0 {
		t.Fatalf("a bar that is not needed always maps to 0, got %d", got)
	}
}

func TestScrollbarDrawsAVisibleThumbOverTheSurface(t *testing.T) {
	f := testFrame(10, 10)
	c := f.Canvas()
	surface := c.Style(theme.Sidebar)
	c.Clear(surface)
	bar := Scrollbar{Total: 40, Visible: 10, Offset: 20}
	bar.Draw(c, Rect{X: 9, W: 1, H: 10}, nil)
	start, size := bar.Thumb(10)
	thumbFG := c.Style(theme.ScrollbarThumb).FG
	for y := 0; y < 10; y++ {
		cell := f.CellAt(9, y)
		inThumb := y >= start && y < start+size
		if inThumb && (strings.TrimSpace(cell.Text) == "" || cell.Style.FG != thumbFG) {
			t.Fatalf("row %d must show the thumb glyph in the thumb colour, got %+v", y, cell)
		}
		if !inThumb && strings.TrimSpace(cell.Text) != "" {
			t.Fatalf("row %d is outside the thumb but shows %q", y, cell.Text)
		}
		if cell.Style.BG != surface.BG {
			t.Fatalf("row %d: the scrollbar must keep the surface background, got %+v", y, cell.Style.BG)
		}
	}
	if thumbFG == surface.BG {
		t.Fatal("thumb colour equals the surface: the thumb would be invisible")
	}
	clean := testFrame(10, 10)
	Scrollbar{Total: 5, Visible: 10}.Draw(clean.Canvas(), Rect{X: 9, W: 1, H: 10}, func(int) {})
	if clean.PlainText() != strings.Repeat("\n", 9) {
		t.Fatalf("a bar that is not needed draws nothing, got %q", clean.PlainText())
	}
	if commit(clean).Dispatch(press(9, 3)) {
		t.Fatal("a bar that is not needed registers no mouse zone")
	}
}

func TestScrollbarMousePagesDragsAndWheels(t *testing.T) {
	bar := Scrollbar{Total: 100, Visible: 10, Offset: 40}
	var z Zones
	redraw := func() {
		f := testFrame(4, 10)
		bar.Draw(f.Canvas(), Rect{X: 3, W: 1, H: 10}, func(offset int) { bar.Offset = offset })
		f.CommitZones(&z)
	}
	click := func(y int) {
		redraw()
		z.Dispatch(press(3, y))
		z.Dispatch(at(MouseRelease, 3, y))
	}
	click(9)
	if bar.Offset != 50 {
		t.Fatalf("click below the thumb pages down, offset = %d", bar.Offset)
	}
	click(0)
	click(0)
	if bar.Offset != 30 {
		t.Fatalf("click above the thumb pages up, offset = %d", bar.Offset)
	}
	for range 9 {
		click(0)
	}
	if bar.Offset != 0 {
		t.Fatalf("paging up stops at the top, offset = %d", bar.Offset)
	}
	redraw()
	z.Dispatch(MouseEvent{X: 3, Y: 5, Action: MouseWheel, WheelY: 1})
	if bar.Offset != 3 {
		t.Fatalf("wheel scrolls three lines, offset = %d", bar.Offset)
	}
	redraw()
	z.Dispatch(MouseEvent{X: 3, Y: 5, Action: MouseWheel, WheelY: -1})
	redraw()
	z.Dispatch(MouseEvent{X: 3, Y: 5, Action: MouseWheel, WheelY: -1})
	if bar.Offset != 0 {
		t.Fatalf("wheel clamps at the top, offset = %d", bar.Offset)
	}
	redraw()
	z.Dispatch(press(3, 0))
	z.Dispatch(at(MouseDrag, 3, 30))
	if bar.Offset != 90 {
		t.Fatalf("dragging the thumb past the bottom shows the end, offset = %d", bar.Offset)
	}
	z.Dispatch(at(MouseRelease, 3, 30))
	redraw()
	z.Dispatch(MouseEvent{X: 3, Y: 9, Action: MousePress, Button: ButtonRight})
	if bar.Offset != 90 {
		t.Fatalf("only the left button scrolls, offset = %d", bar.Offset)
	}
}

var sgrPattern = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

func TestFrameStringEmitsStyleOnlyWhenItChanges(t *testing.T) {
	f := testFrame(6, 3)
	c := f.Canvas()
	red := Style{FG: RGB(200, 10, 20)}
	blue := Style{FG: RGB(1, 2, 250), BG: RGB(9, 8, 7), Attr: Bold}
	c.Text(0, 0, "aaaaaa", red)
	c.Text(0, 1, "aa", red)
	c.Text(2, 1, "bb", blue)
	c.Text(4, 1, "cc", red)
	c.Text(0, 2, "日本", blue)
	c.Text(4, 2, "zz", blue)
	out := f.String()
	lines := strings.Split(out, "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines: %q", len(lines), out)
	}
	styleChanges := func(line string) int {
		n := 0
		for _, loc := range sgrPattern.FindAllStringIndex(line, -1) {
			if loc[1] < len(line) {
				n++
			}
		}
		return n
	}
	for i, want := range []int{1, 3, 1} {
		if got := styleChanges(lines[i]); got != want {
			t.Errorf("line %d has %d style changes before text, want %d: %q", i, got, want, lines[i])
		}
	}
	for i, want := range []string{"aaaaaa", "aabbcc", "日本zz"} {
		if got := sgrPattern.ReplaceAllString(lines[i], ""); got != want {
			t.Errorf("line %d text = %q, want %q", i, got, want)
		}
	}
	if !strings.Contains(lines[0], "38;2;200;10;20") || strings.Contains(lines[0], "48;2") {
		t.Errorf("line 0 must carry only the red foreground: %q", lines[0])
	}
	if !strings.Contains(lines[1], "38;2;1;2;250") || !strings.Contains(lines[1], "48;2;9;8;7") {
		t.Errorf("line 1 must carry the blue style: %q", lines[1])
	}
	for i, line := range lines {
		last := sgrPattern.FindAllString(line, -1)
		if final := last[len(last)-1]; !strings.HasSuffix(line, final) || final != "\x1b[0m" {
			t.Errorf("line %d must end with a reset so styles never leak into the next row: %q", i, line)
		}
	}
}

func TestFrameStringSeparatesAttributesFromColours(t *testing.T) {
	f := testFrame(3, 1)
	c := f.Canvas()
	c.Set(0, 0, "a", 1, Style{Attr: Bold | Italic})
	c.Set(1, 0, "b", 1, Style{Underline: UnderlineCurly, UL: RGB(5, 6, 7)})
	c.Set(2, 0, "c", 1, Style{Attr: Strike | Faint | Reverse})
	parts := sgrPattern.FindAllString(f.String(), -1)
	if len(parts) != 4 {
		t.Fatalf("sequences = %q", parts)
	}
	params := func(seq string) []string {
		return strings.Split(strings.TrimSuffix(strings.TrimPrefix(seq, "\x1b["), "m"), ";")
	}
	has := func(seq string, want ...string) bool {
		got := params(seq)
		for _, w := range want {
			found := false
			for _, g := range got {
				found = found || g == w
			}
			if !found {
				return false
			}
		}
		return true
	}
	if !has(parts[0], "0", "1", "3") || has(parts[0], "4:3") {
		t.Errorf("bold italic = %q", parts[0])
	}
	if !has(parts[1], "0", "4:3", "58:2::5:6:7") || has(parts[1], "1") {
		t.Errorf("curly underline must reset bold and carry its colour: %q", parts[1])
	}
	if !has(parts[2], "0", "2", "7", "9") || has(parts[2], "4:3") {
		t.Errorf("strike faint reverse = %q", parts[2])
	}
}

func TestTruncateNeverSplitsWideOrCombinedClusters(t *testing.T) {
	cases := []struct {
		in       string
		max      int
		ellipsis string
		want     string
	}{
		{"hello", 5, "…", "hello"},
		{"hello!", 5, "…", "hell…"},
		{"日本語テキスト", 14, "…", "日本語テキスト"},
		{"日本語テキスト", 13, "…", "日本語テキス…"},
		{"日本語テキスト", 7, "…", "日本語…"},
		{"日本語テキスト", 6, "…", "日本…"},
		{"日本語", 2, "…", "…"},
		{"日本語", 1, "…", ""},
		{"日本語", 0, "…", ""},
		{"a日b本c", 5, "~", "a日b~"},
		{"a日b本c", 4, "~", "a日~"},
		{"café au lait", 5, "…", "café…"},
		{"👨‍👩‍👧 family", 4, "…", "👨‍👩‍👧 …"},
		{"👨‍👩‍👧 family", 2, "…", "…"},
		{"abcdef", 4, "...", "a..."},
		{"abcdef", 3, "...", ""},
	}
	for _, tc := range cases {
		got := Truncate(tc.in, tc.max, tc.ellipsis)
		if got != tc.want {
			t.Errorf("Truncate(%q, %d, %q) = %q, want %q", tc.in, tc.max, tc.ellipsis, got, tc.want)
		}
		if TextWidth(got) > max(tc.max, 0) {
			t.Errorf("Truncate(%q, %d) = %q is %d cells wide", tc.in, tc.max, got, TextWidth(got))
		}
	}
}

func TestTextWidthCountsCells(t *testing.T) {
	cases := map[string]int{"": 0, "abc": 3, "日本語": 6, "é": 1, "👍": 2, "👨‍👩‍👧": 2, "a日b": 4, "ｗ": 2, "…": 1}
	for in, want := range cases {
		if got := TextWidth(in); got != want {
			t.Errorf("TextWidth(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestTextTruncatedWithCJKAndTrailingSpaces(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
		used int
	}{
		{"日本語", 6, "日本語", 6},
		{"日本語", 5, "日本…", 5},
		{"日本語", 4, "日…", 3},
		{"日本語", 3, "日…", 3},
		{"日本語", 2, "…", 1},
		{"日本語", 1, "…", 1},
		{"日本語", 0, "", 0},
		{"日本語", -3, "", 0},
		{"detail text", 8, "detail…", 7},
		{"detail text", 7, "detail…", 7},
		{"detail text", 9, "detail t…", 9},
		{"a   b", 4, "a…", 2},
		{"東京 タワー", 6, "東京…", 5},
		{"東京 タワー", 7, "東京…", 5},
		{"東京 タワー", 8, "東京 タ…", 8},
	}
	for _, tc := range cases {
		f := testFrame(12, 1)
		c := f.Canvas()
		c.Text(0, 0, "############", Style{})
		used := c.TextTruncated(1, 0, tc.max, tc.in, Style{})
		rest := strings.Repeat("#", 12-1-TextWidth(tc.want))
		if got := f.PlainText(); got != "#"+tc.want+rest || used != tc.used {
			t.Errorf("TextTruncated(%q, max %d) drew %q (used %d), want %q (used %d)", tc.in, tc.max, got, used, "#"+tc.want+rest, tc.used)
		}
		assertWideCellsConsistent(t, f)
	}
}

func TestTextCenteredTruncatesInsideItsRect(t *testing.T) {
	f := testFrame(11, 1)
	c := f.Canvas()
	c.TextCentered(Rect{X: 2, W: 7, H: 1}, "日本", Style{})
	if got := f.PlainText(); got != "   日本" {
		t.Fatalf("centred = %q", got)
	}
	f = testFrame(11, 1)
	f.Canvas().TextCentered(Rect{X: 2, W: 7, H: 1}, "Terminal too small", Style{})
	if got := f.PlainText(); got != "  Termin…" {
		t.Fatalf("truncated centre = %q", got)
	}
}

func TestShadowAndRestyleKeepTextAndStayInsideClip(t *testing.T) {
	f := testFrame(8, 4)
	c := f.Canvas()
	base := Style{FG: RGB(200, 200, 200), BG: RGB(50, 50, 50)}
	c.Clear(base)
	c.Text(0, 3, "日本語!!", base)
	shadow := Style{BG: RGB(0, 0, 0)}
	c.Shadow(Rect{X: 1, Y: 1, W: 4, H: 2}, shadow)
	if got := strings.Split(f.PlainText(), "\n")[3]; got != "日本語!!" {
		t.Fatalf("a shadow must not change the text under it, got %q", got)
	}
	for _, p := range [][2]int{{5, 2}, {6, 2}, {3, 3}, {6, 3}} {
		if bg := f.CellAt(p[0], p[1]).Style.BG; bg != shadow.BG {
			t.Errorf("cell %v must be shaded, bg = %+v", p, bg)
		}
	}
	for _, p := range [][2]int{{5, 1}, {0, 3}, {1, 3}, {7, 2}, {2, 1}} {
		if bg := f.CellAt(p[0], p[1]).Style.BG; bg != base.BG {
			t.Errorf("cell %v must not be shaded, bg = %+v", p, bg)
		}
	}
}

func TestRectClampIntoAndIntersect(t *testing.T) {
	bounds := Rect{X: 0, Y: 1, W: 80, H: 22}
	cases := []struct{ in, want Rect }{
		{Rect{X: 70, Y: 20, W: 20, H: 8}, Rect{X: 60, Y: 15, W: 20, H: 8}},
		{Rect{X: -5, Y: -5, W: 10, H: 4}, Rect{X: 0, Y: 1, W: 10, H: 4}},
		{Rect{X: 10, Y: 5, W: 200, H: 100}, Rect{X: 0, Y: 1, W: 80, H: 22}},
		{Rect{X: 30, Y: 10, W: 5, H: 5}, Rect{X: 30, Y: 10, W: 5, H: 5}},
	}
	for _, tc := range cases {
		if got := tc.in.ClampInto(bounds); got != tc.want {
			t.Errorf("%+v.ClampInto = %+v, want %+v", tc.in, got, tc.want)
		}
	}
	if got := (Rect{X: 5, Y: 5, W: 10, H: 10}).Intersect(Rect{X: 20, Y: 0, W: 5, H: 30}); !got.Empty() {
		t.Errorf("disjoint rects intersect as %+v", got)
	}
	if got := (Rect{X: 5, Y: 5, W: 10, H: 10}).Intersect(Rect{X: 10, Y: 0, W: 50, H: 8}); got != (Rect{X: 10, Y: 5, W: 5, H: 3}) {
		t.Errorf("intersection = %+v", got)
	}
}
