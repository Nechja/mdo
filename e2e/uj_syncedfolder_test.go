package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJOlderCopySyncedOverAnAutosavedFileKeepsBothEdits(t *testing.T) {
	t.Parallel()
	chapter := "# One\n\nShe left at dawn.\n\nThe road was long.\n"
	dir := vaultWith(t, map[string]string{"c.md": chapter})
	file := filepath.Join(dir, "c.md")
	tm := start(t, launch{dir: dir, args: []string{"c.md"}, cols: 160, rows: 30, env: noGit})
	tm.WaitFor("She left at dawn.")
	tm.Press("down", "down", "end")
	tm.Type(" Rain followed her.")
	waitFileContains(t, file, "Rain followed her.")
	writeFile(t, file, strings.Replace(chapter, "long.", "long and dry.", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("Merged a change from outside", slowWait)
	waitFileContains(t, file, "The road was long and dry.")
	waitFileContains(t, file, "She left at dawn. Rain followed her.")
	tm.WaitFor("long and dry.")
	tm.WaitFor("Rain followed her.")
	quit(t, tm)
}

func TestUJCtrlSDuringACellEditNeverOverwritesAnOutsideChange(t *testing.T) {
	t.Parallel()
	shop := "# Shop\n\n| Item | Cost |\n|------|-----:|\n| Milk | 2    |\n| Eggs | 3    |\n"
	dir := vaultWith(t, map[string]string{"Shop.md": shop})
	file := filepath.Join(dir, "Shop.md")
	tm := start(t, launch{dir: dir, args: []string{"Shop.md"}, config: autosaveOff})
	tm.WaitFor("# Shop")
	tm.Press("ctrl+g")
	tm.Type("5")
	tm.Press("enter")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("25")
	tm.WaitFor("fx 25")
	writeFile(t, file, strings.Replace(shop, "Eggs", "Bread", 1))
	tm.Blur()
	tm.Focus()
	tm.Press("ctrl+s")
	tm.WaitFor("File changed on disk", slowWait)
	if got := readFile(t, file); !strings.Contains(got, "Bread") {
		t.Fatalf("save overwrote the outside change:\n%s", got)
	}
	tm.WaitGone("waiting until you stop typing")
	tm.ClickText("Merge Both")
	tm.WaitGone("File changed on disk")
	tm.WaitFor("Merged your changes")
	tm.Press("esc")
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool {
		got := readFile(t, file)
		return strings.Contains(got, "25") && strings.Contains(got, "Bread")
	})
	quit(t, tm)
}

func TestUJVersionPickerOffersBackupAsAFooterNotARow(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"trip.md": "# Trip\n\nPack light.\n"})
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 140, rows: 30, config: autosaveOff})
	tm.WaitFor("Pack light.")
	tm.Press("ctrl+end", "up")
	tm.Type(" Bring maps.")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved trip.md")
	runCompare(tm, "previous version", "Compare with Previous Version")
	s := tm.WaitFor("Ctrl+B Also back up with git")
	for range 6 {
		tm.Press("down")
	}
	tm.Press("enter")
	s = tm.WaitFor("→ Now")
	if s.Contains("Back up this folder") {
		t.Fatalf("Down/Enter opened the backup offer:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("→ Now")
	runCompare(tm, "previous version", "Compare with Previous Version")
	tm.WaitFor("Ctrl+B Also back up with git")
	tm.Press("ctrl+b")
	tm.WaitGone("Ctrl+B Also back up with git")
	tm.WaitFor("Set Up Backup")
	quitDiscardingAll(t, tm)
}
