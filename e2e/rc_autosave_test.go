package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

const autosaveFailed = "Could not autosave"

func autosaveLogFailures(home string) int {
	data, _ := os.ReadFile(filepath.Join(qa3StateDir(home), "mdo.log"))
	return strings.Count(string(data), "autosave ")
}

func tabClean(tm *rig.Term, name string) {
	tm.WaitForFunc(name+" tab without the unsaved dot", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(tabRow), name) && !strings.Contains(s.Line(tabRow), dirtyGlyph)
	})
}

func TestAutosaveIsOnByDefaultAndWritesAfterTypingPauses(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	expectActive(tm, "a.md", "alpha")
	tm.Type("XY")
	qa3Eventually(t, "a.md autosaved", func() bool { return readFile(t, filepath.Join(dir, "a.md")) == "XYalpha\n" })
	tabClean(tm, "a.md")
	tm.Type("Z")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("quit with a pending autosave exited %d", code)
	}
	if got := readFile(t, filepath.Join(dir, "a.md")); got != "XYZalpha\n" {
		t.Fatalf("quitting before the delay lost the last edit: %q", got)
	}
}

func TestAutosaveClosingATabSavesInsteadOfAsking(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, config: "[autosave]\ndelay_ms = 600000\n"})
	expectActive(tm, "b.md", "bravo")
	tm.Type("Q")
	rowContains(tm, tabRow, "b.md "+dirtyGlyph)
	tm.Press("ctrl+w")
	expectActive(tm, "a.md", "alpha")
	tm.ExpectNoText("Save changes")
	if got := readFile(t, filepath.Join(dir, "b.md")); got != "Qbravo\n" {
		t.Fatalf("b.md = %q", got)
	}
	quit(t, tm)
}

func TestAutosaveNeverOverwritesAFileChangedOnDisk(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: "[autosave]\ndelay_ms = 2000\n"})
	expectActive(tm, "a.md", "alpha")
	tm.Type("mine ")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	writeFile(t, filepath.Join(dir, "a.md"), "theirs\n")
	tm.WaitFor("File changed on disk")
	if got := readFile(t, filepath.Join(dir, "a.md")); got != "theirs\n" {
		t.Fatalf("autosave overwrote the external change: %q", got)
	}
	tm.Close()
}

func TestAutosaveFailureOnAReadOnlyFileToastsOnce(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root can write read-only files")
	}
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"locked.md": "locked\n"})
	path := filepath.Join(dir, "locked.md")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	tm := start(t, launch{home: home, dir: dir, args: []string{"locked.md"}, config: "[autosave]\ndelay_ms = 250\n"})
	expectActive(tm, "locked.md", "locked")
	tm.Type("a")
	tm.WaitFor(autosaveFailed)
	if n := len(tm.Screen().FindAll(autosaveFailed)); n != 1 {
		t.Fatalf("%d failure toasts", n)
	}
	deadline := time.Now().Add(slowWait)
	for attempts := autosaveLogFailures(home); tm.Screen().Contains(autosaveFailed); {
		if time.Now().After(deadline) {
			t.Fatal("the failure toast keeps coming back while autosave retries")
		}
		qa3Eventually(t, "another autosave attempt", func() bool {
			return autosaveLogFailures(home) > attempts || !tm.Screen().Contains(autosaveFailed)
		})
		attempts = autosaveLogFailures(home)
		tm.Type("b")
	}
	rowContains(tm, tabRow, "locked.md "+dirtyGlyph)
	if got := readFile(t, path); got != "locked\n" {
		t.Fatalf("read-only file changed: %q", got)
	}
	tm.Close()
}

func TestAutosaveFailureToastOffersSaveAsByKeyAndClick(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root can write read-only files")
	}
	dir := vaultWith(t, map[string]string{"locked.md": "locked\n", "sealed.md": "sealed\n", "other.md": "other\n"})
	for _, name := range []string{"locked.md", "sealed.md"} {
		if err := os.Chmod(filepath.Join(dir, name), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	const action, saveAsLabel = "Save As…  Alt+Shift+A", "File name, relative to the notes folder"
	tm := start(t, launch{dir: dir, args: []string{"locked.md", "sealed.md", "other.md"}, config: "[autosave]\ndelay_ms = 250\n"})
	expectActive(tm, "other.md", "other")
	tm.Press("alt+1")
	expectActive(tm, "locked.md", "locked")
	tm.Type("a")
	tm.WaitFor(action)
	tm.Press("alt+3")
	expectActive(tm, "other.md", "other")
	tm.Press("alt+shift+a")
	tm.WaitFor(saveAsLabel)
	tm.WaitGone(action)
	expectActive(tm, "locked.md", "alocked")
	tm.Press("esc")
	tm.WaitGone(saveAsLabel)

	tm.Press("alt+2")
	expectActive(tm, "sealed.md", "sealed")
	tm.Type("b")
	s := tm.WaitFor(action)
	x, y, _ := s.Find(action)
	tm.Click(x+2, y)
	tm.WaitFor(saveAsLabel)
	tm.Press("ctrl+a")
	tm.Type("unsealed.md")
	tm.Press("enter")
	qa3Eventually(t, "the copy written elsewhere", func() bool {
		data, err := os.ReadFile(filepath.Join(dir, "unsealed.md"))
		return err == nil && string(data) == "bsealed\n"
	})
	tm.Close()
}

func TestAutosaveAfterKeepingMyVersionWaitsForAnExplicitSave(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, config: "[autosave]\nmode = \"on-focus-change\"\n"})
	expectActive(tm, "b.md", "bravo")
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	tm.Type("mine ")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	writeFile(t, filepath.Join(dir, "a.md"), "theirs\n")
	tm.WaitFor("Keep This Version")
	tm.ClickText("Keep This Version")
	tm.WaitGone("File changed on disk")
	tm.Type("more ")
	tm.ExpectText("mine more alpha")
	tm.Press("alt+2")
	expectActive(tm, "b.md", "bravo")
	tm.Type("bee ")
	tm.ExpectText("bee bravo")
	tm.Press("alt+1")
	qa3Eventually(t, "b.md autosaved when leaving it", func() bool { return readFile(t, filepath.Join(dir, "b.md")) == "bee bravo\n" })
	if got := readFile(t, filepath.Join(dir, "a.md")); got != "theirs\n" {
		t.Fatalf("autosave overwrote the file changed on disk after the dialog closed: %q", got)
	}
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	tm.Press("ctrl+s")
	qa3Eventually(t, "an explicit save writes my version", func() bool {
		return readFile(t, filepath.Join(dir, "a.md")) == "mine more alpha\n"
	})
	quit(t, tm)
}

func TestAutosaveOnFocusChangeCloseAllTabsNeverHangs(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n", "c.md": "charlie\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md", "c.md"}, config: "[autosave]\nmode = \"on-focus-change\"\n"})
	expectActive(tm, "c.md", "charlie")
	tm.Press("alt+2")
	expectActive(tm, "b.md", "bravo")
	tm.Type("B")
	rowContains(tm, tabRow, "b.md "+dirtyGlyph)
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	qa2RunCommand(tm, "Close All Tabs")
	tm.WaitFor("Start")
	if got := readFile(t, filepath.Join(dir, "b.md")); got != "Bbravo\n" {
		t.Fatalf("b.md = %q", got)
	}
	quit(t, tm)
}

func TestAutosaveWaitsForAnOpenCellEditToCommit(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"projects/Budget.md"}, config: "[autosave]\ndelay_ms = 1000\n"})
	path := filepath.Join(tm.Dir(), "projects", "Budget.md")
	original := readFile(t, path)
	tm.WaitFor("Budget")
	tm.Press("ctrl+g")
	tm.Type("7")
	tm.Press("enter")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Type("Mar")
	tm.Press("enter")
	tm.Type("Apr")
	tm.WaitFor("fx Apr")
	tm.WaitStable(1500*time.Millisecond, 5*time.Second)
	if got := readFile(t, path); got != original {
		t.Fatalf("autosave wrote while a cell was still being edited:\n%s", got)
	}
	tm.Press("enter")
	qa3Eventually(t, "both cells autosaved after the commit", func() bool {
		got := readFile(t, path)
		return strings.Contains(got, "| Mar ") && strings.Contains(got, "| Apr ")
	})
	quit(t, tm)
}
