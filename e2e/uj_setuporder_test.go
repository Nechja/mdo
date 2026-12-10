package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJSetupAmbiguousDailyDatesOfferBothOrders(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for _, day := range []string{"12-01-2026", "12-02-2026", "12-03-2026", "12-04-2026"} {
		writeFile(t, filepath.Join(dir, "Daily", day+".md"), "# "+day+"\n")
	}
	writeFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44, env: []string{"LC_ALL=en_US.UTF-8"}})
	tm.WaitFor("Set Up This Folder…")
	tm.ClickText("Set Up This Folder…")
	tm.WaitFor("Daily notes in Daily/ (MM-DD-YYYY, or DD-MM-YYYY)")
	tm.WaitFor("Set Up (MM-DD-YYYY)")
	tm.ClickText("Set Up (DD-MM-YYYY)")
	tm.WaitForFunc(".mdo written with the order picked", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), `format = "DD-MM-YYYY"`)
	})
	quit(t, tm)
}
