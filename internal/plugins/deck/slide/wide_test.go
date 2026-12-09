package slide

import "testing"

func TestTheCellAfterAWideCharacterIsItsContinuation(t *testing.T) {
	_, page := render(t, "## Title\n\n- 中文 item\n", 0, 60, 16)
	if page.Painted() {
		t.Fatal("a plain slide should not be painted")
	}
	for y := 0; y < page.Height; y++ {
		for x := 0; x < page.Width; x++ {
			cell, ok := page.Cell(x, y, 0, 0)
			if !ok || cell.Width != 2 {
				continue
			}
			next, ok := page.Cell(x+1, y, 0, 0)
			if !ok || next.Width != 0 {
				t.Fatalf("the cell after %q is %+v ok=%v, want a continuation so nothing paints over it", cell.Text, next, ok)
			}
			return
		}
	}
	t.Fatal("no wide character was rendered")
}
