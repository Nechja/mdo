package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestQA2ExternalChangeSaveAsKeepsMineAndReopensTheirs(t *testing.T) {
	t.Parallel()
	tm, file := externalConflict(t)
	dir := filepath.Dir(file)
	tm.ClickText("Save As…")
	tm.WaitFor("Save Your Version As")
	tm.ExpectText("a (mine).md")
	tm.Press("enter")
	tm.WaitGone("Save Your Version As")
	tm.WaitFor("a.md from disk")
	rowContains(tm, tabRow, "a (mine).md "+closeGlyph+"   ▪ a.md "+closeGlyph)
	expectActive(tm, "a (mine).md", "mine one")
	expectFile(t, filepath.Join(dir, "a (mine).md"), "mine one\ntwo\n")
	expectFile(t, file, "theirs\n")
	tm.Press("alt+2")
	expectActive(tm, "a.md", "theirs")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	tm.ExpectNoText("File changed on disk")
	quit(t, tm)
}

func TestQA2ExternalChangeSaveAsRefusesTheChangedFileAndEscReturnsToTheQuestion(t *testing.T) {
	t.Parallel()
	tm, file := externalConflict(t)
	tm.WaitGone("waiting until you stop typing")
	tm.Type("s")
	tm.WaitFor("Save Your Version As")
	tm.Press("ctrl+a")
	tm.Type("a.md")
	tm.Press("enter")
	tm.WaitFor("that file changed on disk")
	tm.ExpectText("Save Your Version As")
	tm.Press("esc")
	tm.WaitGone("Save Your Version As")
	tm.WaitFor("File changed on disk")
	tm.ExpectText("mine one")
	expectFile(t, file, "theirs\n")
	tm.Type("k")
	tm.WaitGone("File changed on disk")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	quit2(t, tm, dontSave)
}

func TestQA2ExternalChangeDialogReplacesAnOlderReloadedStatus(t *testing.T) {
	t.Parallel()
	for _, choice := range []struct{ key, status string }{{"k", "Kept your version of a.md"}, {"r", "Reloaded a.md from disk"}} {
		t.Run(choice.key, func(t *testing.T) {
			t.Parallel()
			dir := vaultWith(t, map[string]string{"a.md": "one\n"})
			file := filepath.Join(dir, "a.md")
			tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff})
			tm.WaitFor("one")
			writeFile(t, file, "two\n")
			tm.Blur()
			tm.Focus()
			tm.WaitFor("Reloaded a.md — changed outside MDO")
			tm.Type("mine ")
			tm.WaitFor("mine two")
			writeFile(t, file, "three\n")
			tm.Blur()
			tm.Focus()
			if s := tm.WaitFor("File changed on disk"); strings.Contains(s.Line(statusRow(tm)), "Reloaded a.md") {
				t.Fatalf("the status bar still reports the earlier reload under the conflict dialog:\n%s", s.Text())
			}
			tm.WaitGone("waiting until you stop typing")
			if choice.key == "r" {
				tm.ClickText("Reload from disk")
			} else {
				tm.Type(choice.key)
			}
			tm.WaitGone("File changed on disk")
			rowContains(tm, statusRow(tm), choice.status)
			if choice.key == "r" {
				quit(t, tm)
				return
			}
			quit2(t, tm, dontSave)
		})
	}
}
