package links_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQA5RenamingToANameWithAHashKeepsLinksWorking(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "[[Compost]]", 4)
	runPalette(tm, "Rename Link Target…")
	tm.WaitFor("New name for Compost")
	tm.Press("ctrl+a")
	tm.Type("Compost #2")
	tm.Press("enter")
	tm.WaitFor("Renamed to Compost #2")
	tm.WaitFor("need the [Compost #2](Compost%20%232.md) heap")
	tm.WaitFor("[Compost #2 > Turning the heap](Compost%20%232.md#turning-the-heap)")
	x, y := find(t, tm.Screen(), "[Compost #2](")
	tm.Click(x+3, y, rig.Ctrl)
	tm.WaitFor("Kitchen scraps become soil")
}
