package deck

import (
	"strings"
	"testing"
)

func TestUJEnterAfterANewSlideTitleStartsTheBody(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{cols: 120, rows: 36})
	tm.Press("ctrl+end")
	tm.Press("alt+shift+n")
	tm.WaitFor("Added slide 4")
	tm.Type("Results")
	tm.Press("enter")
	tm.Type("Yield rose.")
	save(tm, opsName)
	got := readOps(t, tm)
	if !strings.HasSuffix(got, "## Results\n\nYield rose.\n") && !strings.HasSuffix(got, "## Results\nYield rose.\n") {
		t.Fatalf("got %q", got)
	}
	if strings.Contains(got, "## Results\n\n\n") {
		t.Fatalf("Enter added an extra blank line: %q", got)
	}
	quit(t, tm)
}
