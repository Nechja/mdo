package images

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

var placement = regexp.MustCompile(`a=p,i=(\d+),.*c=(\d+),r=(\d+)`)

func kittyOps(s *rig.Screen, action, id string) int {
	n := 0
	for _, g := range s.Graphics {
		if !strings.Contains(g, "a="+action+",") || !strings.Contains(g+",", "i="+id+",") {
			continue
		}
		if action == "t" && !strings.Contains(g, "m=0") {
			continue
		}
		n++
	}
	return n
}

func TestKittyGraphicsTransmitAPictureOnceAndPlaceItUnderTheLink(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Trip.md": tripNote}, map[string][]byte{"red.png": flag(32, 16)})
	tm := open(t, dir, "Trip.md", harness.Launch{Env: []string{"MDO_GRAPHICS=kitty"}})
	var id string
	s := tm.WaitForFunc("the picture placed by kitty graphics", func(s *rig.Screen) bool {
		for _, g := range s.Graphics {
			if m := placement.FindStringSubmatch(g); m != nil {
				id = m[1]
				return m[2] == "32" && m[3] == "8"
			}
		}
		return false
	})
	if n := kittyOps(s, "t", id); n != 1 {
		t.Fatalf("image %s was transmitted %d times, want once: %q", id, n, s.Graphics)
	}
	if got := lineOf(s, "We went north."); got != lineOf(s, "![red](red.png)")+10 {
		t.Fatalf("the block under the link is not 8 rows tall:\n%s", s.Text())
	}
	if len(halfBlocks(s, rigColor(red), rigColor(red))) > 0 {
		t.Fatal("half blocks are drawn under a kitty graphic")
	}
	placed := kittyOps(s, "p", id)

	tm.Resize(110, 34)
	s = tm.WaitForFunc("a new placement after the resize", func(s *rig.Screen) bool { return kittyOps(s, "p", id) > placed })
	placed = kittyOps(s, "p", id)

	tm.Press("f1")
	s = tm.WaitForFunc("the picture hidden under the palette", func(s *rig.Screen) bool { return kittyOps(s, "d", id) > 0 })
	tm.Press("esc")
	tm.WaitGone("Type a command")

	tm.Press("ctrl+home")
	tm.Press("enter")
	s = tm.WaitForFunc("a new placement after an edit above", func(s *rig.Screen) bool { return kittyOps(s, "p", id) > placed })
	if n := kittyOps(s, "t", id); n != 1 {
		t.Fatalf("image %s was transmitted %d times after resize, palette and edit, want once: %s", id, n, fmt.Sprint(s.Graphics))
	}
	harness.Quit(t, tm)
}
