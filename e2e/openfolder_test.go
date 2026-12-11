package e2e

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

func folderSnapshot(t testing.TB, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(p)
		out[rel] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func twoFolders(t testing.TB) (home, alpha, bravo string) {
	t.Helper()
	home = t.TempDir()
	alpha = filepath.Join(home, "alpha")
	bravo = filepath.Join(home, "bravo")
	writeFile(t, filepath.Join(alpha, "apple.md"), "apple pie\n")
	writeFile(t, filepath.Join(alpha, "notes", "pear.md"), "pear tart\n")
	writeFile(t, filepath.Join(bravo, "banana.md"), "banana bread\n")
	writeFile(t, filepath.Join(bravo, "cherry.md"), "cherry jam\n")
	return home, alpha, bravo
}

func openFolderPrompt(tm *rig.Term) {
	paletteQuery(tm, "open folder")
	tm.Press("enter")
	tm.WaitFor("Tab completes")
}

func eraseTyped(tm *rig.Term, n int) {
	for range n {
		tm.Press("backspace")
	}
}

func TestOpenFolderSwitchesAndKeepsUnsavedEdits(t *testing.T) {
	t.Parallel()
	home, alpha, bravo := twoFolders(t)
	tm := start(t, launch{home: home, dir: alpha, args: []string{"apple.md"}, config: autosaveOff})
	tm.WaitFor("apple pie")
	tm.Type("XY")
	rowContains(tm, tabRow, "apple.md "+dirtyGlyph)
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("loose plum idea")
	tm.WaitFor("loose plum idea")
	clickOnRow(t, tm, tabRow, "apple.md")
	tm.WaitFor("XYapple pie")
	config := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))
	beforeA, beforeB := folderSnapshot(t, alpha), folderSnapshot(t, bravo)

	openFolderPrompt(tm)
	tm.Type("~/bra")
	tm.Press("tab")
	tm.WaitFor("~/bravo/")
	tm.Press("enter")
	tm.WaitFor("banana.md")
	tm.WaitFor("cherry.md")
	tm.ExpectTitle("bravo — MDO")
	tm.ExpectNoText("loose plum idea")
	tm.ExpectNoText("Untitled-1")
	expectFile(t, filepath.Join(alpha, "apple.md"), "apple pie\n")

	paletteQuery(tm, "typed in bravo")
	tm.Press("esc")
	tm.WaitGone(palettePrompt)

	tm.ClickText("File")
	tm.WaitFor("Open Recent")
	tm.ClickText("Open Recent")
	tm.WaitFor("~/alpha")
	tm.WaitFor("More…")
	tm.ClickText("~/alpha")

	tm.WaitFor("Recover unsaved changes?")
	tm.ExpectText("apple.md")
	tm.Press("enter")
	tm.WaitFor("Restored unsaved changes to apple.md")
	rowContains(tm, tabRow, "Untitled")
	tm.WaitFor("loose plum idea")
	clickOnRow(t, tm, tabRow, "apple.md")
	tm.WaitFor("XYapple pie")
	rowContains(tm, tabRow, "apple.md "+dirtyGlyph)
	tm.ExpectTitle("● apple.md — alpha — MDO")
	expectFile(t, filepath.Join(alpha, "apple.md"), "apple pie\n")

	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText("Don't Save")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if after := folderSnapshot(t, alpha); !maps.Equal(after, beforeA) {
		t.Fatalf("alpha changed:\n%v\n%v", beforeA, after)
	}
	if after := folderSnapshot(t, bravo); !maps.Equal(after, beforeB) {
		t.Fatalf("bravo changed:\n%v\n%v", beforeB, after)
	}
	if got := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml")); got != config {
		t.Fatalf("config.toml changed:\n%s", got)
	}
}

func TestOpenFolderWelcomeListsRecentFolders(t *testing.T) {
	t.Parallel()
	home, alpha, bravo := twoFolders(t)
	tm := start(t, launch{home: home, dir: alpha, config: autosaveOff})
	tm.WaitFor("apple.md")
	openFolderPrompt(tm)
	tm.Type(bravo)
	tm.Press("enter")
	tm.WaitFor("banana.md")
	tm.WaitFor("Recent")
	s := tm.WaitFor("~/alpha")
	if _, y, ok := s.Find("~/alpha"); !ok || !strings.Contains(s.Line(y), "alpha  ~/alpha") {
		t.Fatalf("the welcome row names the folder before its path:\n%s", s.Text())
	}
	tm.WaitStable(250 * time.Millisecond)
	tm.ClickText("~/alpha")
	tm.WaitFor("apple.md")
	tm.ExpectTitle("alpha — MDO")
	s = tm.WaitFor("~/bravo")
	if s.Contains("alpha  ~/alpha") || !s.Contains("bravo  ~/bravo") {
		t.Fatalf("the open folder is not listed as recent:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestOpenFolderRefusesHomeAFileAndAMissingFolder(t *testing.T) {
	t.Parallel()
	home, alpha, _ := twoFolders(t)
	tm := start(t, launch{home: home, dir: alpha, config: autosaveOff})
	tm.WaitFor("apple.md")
	openFolderPrompt(tm)
	tm.Type("~/")
	tm.Press("enter")
	tm.WaitFor("not your whole home folder")
	eraseTyped(tm, 2)
	tm.Type("~/alpha/apple.md")
	tm.Press("enter")
	tm.WaitFor("is a file, not a folder")
	eraseTyped(tm, len("~/alpha/apple.md"))
	tm.Type("~/nowhere")
	tm.Press("enter")
	tm.WaitFor("does not exist")
	tm.Press("esc")
	tm.WaitGone("Tab completes")
	tm.ExpectTitle("alpha — MDO")
	expectNoFile(t, filepath.Join(home, ".mdo"))
	expectNoFile(t, filepath.Join(home, "nowhere"))
	quit(t, tm)
}
