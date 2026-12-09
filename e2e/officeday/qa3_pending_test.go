package officeday_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const onDisk = 15 * time.Second

const shopping = "# Shopping\n\n| Item | Cost |\n|------|-----:|\n| Milk | 2    |\n| Eggs | 3    |\n"

func TestQA3AnOpenCellEditIsNotSilentlyLostWhenTheFileChangesOnDisk(t *testing.T) {
	t.Parallel()
	tm := start(t, day{files: map[string]string{"Shop.md": shopping}, open: "Shop.md"})
	tm.WaitFor("# Shopping")
	tm.Press("ctrl+g")
	tm.Type("5")
	tm.Press("enter")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("250")
	tm.WaitFor("fx 250")
	harness.WriteFile(t, filepath.Join(tm.Dir(), "Shop.md"), strings.Replace(shopping, "Eggs", "Bread", 1))
	tm.WaitFor("File changed on disk", onDisk)
	tm.ClickText("Keep This Version")
	tm.WaitGone("File changed on disk")
	tm.ExpectText("fx 250")
	tm.Press("enter")
	tm.WaitFor("Cell B3")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Shop.md")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Shop.md")); !strings.Contains(got, "| Milk | 250  |") || !strings.Contains(got, "Eggs") {
		t.Fatalf("the open cell edit did not survive the external change:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestQA3AStrokeInProgressIsNotSilentlyLostWhenTheFileChangesOnDisk(t *testing.T) {
	t.Parallel()
	art := "# Art\n\n```pixels\nsize: 8x8\npalette:\n  .: transparent\n  r: #E40303 red\n---\n........\n........\n........\n........\n........\n........\n........\n........\n```\n"
	tm := start(t, day{files: map[string]string{"Art.md": art}, open: "Art.md"})
	tm.WaitFor("```pixels")
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
	g := locate(t, tm)
	x, y := g.cell(1, 1)
	tm.MouseDown(x, y, rig.MouseLeft)
	x2, y2 := g.cell(5, 1)
	tm.MouseMove(x2, y2)
	harness.WriteFile(t, filepath.Join(tm.Dir(), "Art.md"), strings.Replace(art, "# Art", "# Their art", 1))
	tm.WaitFor("File changed on disk", onDisk)
	tm.MouseUp(x2, y2, rig.MouseLeft)
	tm.ClickText("Keep This Version")
	tm.WaitGone("File changed on disk")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Art.md")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Art.md")); !strings.Contains(got, "\n.rrrrr..\n") {
		t.Fatalf("the stroke in progress was lost to the reload:\n%s", got)
	}
	harness.Quit(t, tm)
}
