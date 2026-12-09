package deck

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func numberedSlides(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if i > 1 {
			b.WriteString("\n---\n\n")
		}
		fmt.Fprintf(&b, "## Slide number %03d\n\nbody %03d\n", i, i)
	}
	return b.String()
}

func TestQA2ThreeHundredSlideOverviewScrollsByWheel(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"many.md": numberedSlides(300)}})
	tm.WaitFor("## Slide number 001")
	present(tm, 300)
	tm.Type("o")
	s := tm.WaitFor("1 of 300")
	x, y := find(t, s, "1 Slide number 001")
	for i := 0; i < 200; i++ {
		tm.Wheel(x, y, 1)
	}
	s = tm.WaitFor("300 Slide number 300", 10*time.Second)
	if !s.Contains("1 of 300") || s.Contains("Slide number 001") {
		t.Fatalf("the wheel scrolls the grid without moving the selection:\n%s", s.Text())
	}
	for i := 0; i < 200; i++ {
		tm.Wheel(x, y, -1)
	}
	tm.WaitFor("1 Slide number 001", 10*time.Second)
	tm.Press("end")
	tm.WaitFor("300 of 300")
	tm.Press("enter")
	tm.WaitFor("300 / 300")
	tm.Press("esc")
	tm.WaitFor("Slide 300/300")
	quit(t, tm)
}
