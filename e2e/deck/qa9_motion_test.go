package deck

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

var qa9Transitions = []string{"wipe", "fade", "slide-left", "slide-right", "slide-up", "dissolve", "zoom", "typewriter", "matrix", "hack", "glitch", "none"}

func qa9Settled(s *rig.Screen, want string, gone ...string) bool {
	if !s.Contains(want) {
		return false
	}
	for _, g := range gone {
		if s.Contains(g) {
			return false
		}
	}
	return true
}

func TestQA9EveryTransitionArrivesAtTheFinishedSlide(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("# Start here\n\nopening words\n")
	for i, name := range qa9Transitions {
		fmt.Fprintf(&b, "\n---\n<!-- _transition: %s -->\n## Arrival %d\n\nsettled sentence number %d is complete\n", name, i+1, i+1)
	}
	total := len(qa9Transitions) + 1
	tm := start(t, launch{cols: 100, rows: 30, motion: true, files: map[string]string{"t.md": b.String()}})
	tm.WaitFor("# Start here")
	present(tm, total)
	previous := "opening words"
	for i, name := range qa9Transitions {
		tm.Press("right")
		want := fmt.Sprintf("settled sentence number %d is complete", i+1)
		tm.WaitForFunc(name+" reaching its final frame", func(s *rig.Screen) bool {
			return qa9Settled(s, want, previous) && s.Contains(fmt.Sprintf("%d / %d", i+2, total))
		}, 5*time.Second)
		previous = want
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestQA9AKeypressSkipsALongTransitionToItsEnd(t *testing.T) {
	t.Parallel()
	src := "# First\n\nbefore the rain\n\n---\n<!-- _transition: matrix 3s linear -->\n## Second\n\nafter the rain the slide is whole\n"
	tm := start(t, launch{cols: 100, rows: 30, motion: true, files: map[string]string{"m.md": src}})
	tm.WaitFor("# First")
	present(tm, 2)
	tm.Press("right")
	tm.WaitForFunc("the rain still falling", func(s *rig.Screen) bool {
		return s.Contains("2 / 2") && !s.Contains("after the rain the slide is whole")
	})
	began := time.Now()
	tm.Press("down")
	tm.WaitFor("after the rain the slide is whole", 1500*time.Millisecond)
	if time.Since(began) > 2*time.Second {
		t.Fatalf("the keypress did not cut the three second transition short")
	}
	s := tm.Screen()
	if !s.Contains("2 / 2") || s.Contains("before the rain") {
		t.Fatalf("skipping left the wrong slide on screen:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestQA9ReducedMotionCutsEveryTransitionStraightThrough(t *testing.T) {
	t.Parallel()
	src := "# First\n\nleaving now\n\n---\n<!-- _transition: glitch 3s -->\n## Second\n\nalready here\n"
	tm := start(t, launch{cols: 100, rows: 30, files: map[string]string{"r.md": src}})
	tm.WaitFor("# First")
	present(tm, 2)
	tm.Press("right")
	first := tm.WaitFor("2 / 2")
	if !first.Contains("already here") || first.Contains("leaving now") {
		t.Fatalf("reduced motion did not cut straight to the next slide:\n%s", first.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestQA9BuildItemsFadeInAndSettle(t *testing.T) {
	t.Parallel()
	src := "# Builds\n\n---\n<!-- _build: items fade -->\n## Points\n\n- first point lands\n- second point lands\n"
	tm := start(t, launch{cols: 100, rows: 30, motion: true, files: map[string]string{"b.md": src}})
	tm.WaitFor("# Builds")
	present(tm, 2)
	tm.Press("right")
	tm.WaitFor("2 / 2")
	tm.Press("right")
	tm.WaitFor("first point lands")
	tm.Press("right")
	s := tm.WaitFor("second point lands")
	x, y, _ := s.Find("second point lands")
	fx, fy, _ := s.Find("first point lands")
	tm.WaitForFunc("the faded item reaching full colour", func(s *rig.Screen) bool {
		return s.Cell(x, y).Fg == s.Cell(fx, fy).Fg
	})
	tm.Press("esc")
	quit(t, tm)
}

func TestQA9ZerocoolBootsThenShowsANeonTitleAndReducedMotionSkipsTheShow(t *testing.T) {
	t.Parallel()
	src := "---\ntitle: Neon Night\ndeck:\n  style: zerocool\n---\n# Neon Night\n\n## A hacker deck\n\n---\n## Next\n\nplain words\n"
	tm := start(t, launch{cols: 120, rows: 36, motion: true, files: map[string]string{"z.md": src}})
	tm.WaitFor("# Neon Night")
	tm.Press("f5")
	tm.WaitFor("boot loader")
	tm.Press("down")
	s := tm.WaitFor("1 / 2")
	if s.Contains("boot loader") {
		t.Fatalf("a keypress did not skip the boot sequence:\n%s", s.Text())
	}
	corner := s.Cell(1, 1)
	if int(corner.Bg.R)+int(corner.Bg.G)+int(corner.Bg.B) > 60 {
		t.Fatalf("zerocool paper should be near black, got %+v", corner.Bg)
	}
	tm.Press("esc")
	quit(t, tm)

	calm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"z.md": src}})
	calm.WaitFor("# Neon Night")
	calm.Press("f5")
	first := calm.WaitFor("1 / 2")
	if first.Contains("boot loader") {
		t.Fatalf("reduced motion still played the boot sequence:\n%s", first.Text())
	}
	w, _ := first.Size()
	for x := 0; x < w; x++ {
		if first.Cell(x, 20).Bg != first.Cell(x, 21).Bg {
			t.Fatalf("reduced motion still draws scanlines at column %d: %+v vs %+v", x, first.Cell(x, 20).Bg, first.Cell(x, 21).Bg)
		}
	}
	calm.Press("esc")
	quit(t, calm)
}
