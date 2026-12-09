package e2e

import "testing"

func TestSmokeOpenTypeSave(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.SnapshotPNG("opened")
	tm.Press("ctrl+end")
	tm.Type("typed here")
	tm.ExpectText("typed here")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved README.md")
	tm.SnapshotPNG("saved")
	quit(t, tm)
}
