package e2e

import (
	"fmt"
	"strings"
	"testing"
)

func TestQA2SideDrawersLeaveTheDocumentReadable(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{60, 16}, {50, 12}, {40, 10}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{args: []string{"projects/Slides.md"}, cols: size[0], rows: size[1]})
			tm.WaitFor("# Deck demo")
			tm.Press("ctrl+e")
			s := tm.WaitFor("▤ Files")
			if !strings.Contains(s.Line(dockHeaderRow), "1 # Deck") {
				t.Fatalf("the Files drawer hides the document text:\n%s", s.Text())
			}
			tm.Press("esc")
			tm.ExpectNoText("▤ Files")
			tm.Resize(size[0]+1, size[1])
			tm.WaitFor("# Deck demo")
			tm.Press("ctrl+e")
			s = tm.WaitFor("▤ Files")
			if !strings.Contains(s.Line(dockHeaderRow), "1 # Deck") {
				t.Fatalf("after a resize the Files drawer hides the document text:\n%s", s.Text())
			}
			quit(t, tm)
		})
	}
}
