package deck

import (
	"regexp"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

var kittyPlacement = regexp.MustCompile(`^Ga=p,i=(\d+),p=1,c=(\d+),r=(\d+)`)

func kittyEscapes(s *rig.Screen, prefix string) []string {
	var out []string
	for _, g := range s.Graphics {
		if strings.HasPrefix(g, prefix) {
			out = append(out, g)
		}
	}
	return out
}

func kittyPlacements(s *rig.Screen) [][]string {
	var out [][]string
	for _, g := range s.Graphics {
		if m := kittyPlacement.FindStringSubmatch(g); m != nil {
			out = append(out, m)
		}
	}
	return out
}

func kittyTransmits(s *rig.Screen, id string) int {
	return len(kittyEscapes(s, "Ga=t,f=100,t=d,i="+id+","))
}

func TestQA10KittyShowsSlidePicturesFullResolutionOnceAndHidesThemUnderThePalette(t *testing.T) {
	t.Parallel()
	source := "## Picture\n\n![Halves](halves.png)\n\n---\n## Words\n\nno picture here\n"
	tm := start(t, launch{cols: 120, rows: 36, env: []string{"MDO_GRAPHICS=kitty"}, files: map[string]string{"pics.md": source, "halves.png": qa9Picture(t)}, open: "pics.md"})
	tm.WaitFor("## Picture")
	written := len(kittyPlacements(tm.WaitForFunc("the Write preview to place its picture", func(s *rig.Screen) bool { return len(kittyPlacements(s)) > 0 })))
	present(tm, 2)
	s := tm.WaitForFunc("the slide picture to be placed", func(s *rig.Screen) bool { return len(kittyPlacements(s)) > written })
	place := kittyPlacements(s)[written]
	id := place[1]
	if kittyTransmits(s, id) != 1 {
		t.Fatalf("the picture should be sent once before it is placed: %q", s.Graphics)
	}
	if place[2] == "0" || place[3] == "0" || len(place[2]) < 2 {
		t.Fatalf("the picture should cover a wide block of cells: %q", place[0])
	}
	if l, r := qa9PictureSpan(s); l >= 0 {
		t.Fatalf("half-block picture cells were drawn under a kitty picture at columns %d-%d", l, r)
	}

	tm.Press("right")
	tm.WaitFor("2 / 2")
	s = tm.WaitForFunc("the picture to be removed on the next slide", func(s *rig.Screen) bool {
		return len(kittyEscapes(s, "Ga=d,d=i,i="+id+",")) > 0
	})
	tm.Press("left")
	tm.WaitFor("1 / 2")
	s = tm.WaitForFunc("the picture to come back", func(s *rig.Screen) bool {
		n := 0
		for _, p := range kittyPlacements(s) {
			if p[1] == id {
				n++
			}
		}
		return n >= 2
	})
	if kittyTransmits(s, id) != 1 {
		t.Fatalf("coming back to the slide should re-place the picture, not send it again: %q", s.Graphics)
	}

	deletes := len(kittyEscapes(s, "Ga=d,d=i,i="+id+","))
	tm.Press("g")
	tm.WaitFor("Slide title or number")
	tm.WaitForFunc("the picture to hide under the slide picker", func(s *rig.Screen) bool {
		return len(kittyEscapes(s, "Ga=d,d=i,i="+id+",")) > deletes
	})
	tm.Press("esc")
	tm.WaitGone("Slide title or number")

	before := len(kittyPlacements(s))
	tm.Resize(100, 30)
	s = tm.WaitForFunc("the picture to be placed again after a resize", func(s *rig.Screen) bool {
		return len(kittyPlacements(s)) > before && kittyPlacements(s)[len(kittyPlacements(s))-1][0] != place[0]
	})
	last := kittyPlacements(s)[len(kittyPlacements(s))-1]
	if last[2] == place[2] && last[3] == place[3] {
		t.Fatalf("a smaller window should give the picture a smaller block: before %q after %q", place[0], last[0])
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestQA10WithoutTerminalGraphicsSlidePicturesStayHalfBlocks(t *testing.T) {
	t.Parallel()
	source := "## Picture\n\n![Halves](halves.png)\n"
	tm := start(t, launch{cols: 120, rows: 36, env: []string{"MDO_GRAPHICS=off"}, files: map[string]string{"pics.md": source, "halves.png": qa9Picture(t)}, open: "pics.md"})
	tm.WaitFor("## Picture")
	present(tm, 1)
	s := qa9PictureShown(tm)
	if l, r := qa9PictureSpan(s); l < 0 || r-l < 40 || len(kittyEscapes(s, "Ga=")) > 0 {
		t.Fatalf("without graphics the picture should be half-block cells and send no escapes: %q\n%s", s.Graphics, s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}
