package links_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func codeVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{
		"docs/Design.md":            "# Design\n\nThe [handler](../internal/api/handler.go) serves it.\nSee internal/ledger/ledger.go:3:6 for totals.\n",
		"internal/api/handler.go":   "package api\n\nfunc Serve() {}\n",
		"internal/ledger/ledger.go": "package ledger\n\n// totals\nfunc Total() int { return 0 }\n",
	})
	return dir
}

func TestFollowingALinkToACodeFileOpensItInsteadOfOfferingANote(t *testing.T) {
	t.Parallel()
	tm := openNote(t, harness.Launch{Dir: codeVault(t), Config: bare(darkTheme)}, "docs/Design.md", "# Design")
	cursorOn(t, tm, "[handler]", 2)
	tm.Press("ctrl+]")
	tm.WaitFor("func Serve() {}")
	tm.ExpectNoText("Create note")
	tm.ExpectTitle("handler.go — " + tm.Folder() + " — MDO")
}

func TestFollowingAPathWithALineNumberOpensThatLine(t *testing.T) {
	t.Parallel()
	tm := openNote(t, harness.Launch{Dir: codeVault(t), Config: bare(darkTheme)}, "docs/Design.md", "# Design")
	cursorOn(t, tm, "ledger/ledger.go", 3)
	tm.Press("ctrl+]")
	tm.WaitFor("func Total() int")
	tm.WaitFor("Ln 3, Col 6")
}

func TestReplaceAcrossTheVaultPreviewsWholeWordsAndUndoesInOpenNotes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{
		"A.md": "Jon met Jonas.\n",
		"B.md": "# B\n\nJon again.\n",
		"C.md": "nothing here\n",
	})
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme)}, "B.md", "Jon again.")
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	tm.Type("Jon")
	tm.WaitFor("Ctrl+R replace in all")
	tm.WaitFor("A")
	tm.Press("ctrl+r")
	tm.WaitFor("Replace “Jon” with")
	tm.Type("John")
	tm.Press("enter")
	tm.WaitFor("Whole words: 2 matches in 2 notes")
	tm.WaitFor("3 matches in 2 notes")
	tm.Press("enter")
	tm.WaitFor("Replace in 2 notes")
	tm.Press("enter")
	tm.WaitFor("Replaced 2 matches in 2 notes")
	tm.WaitFor("John again.")
	tm.WaitForFunc("A.md rewritten on disk", func(*rig.Screen) bool {
		return harness.ReadFile(t, filepath.Join(dir, "A.md")) == "John met Jonas.\n"
	})
	tm.Press("ctrl+z")
	tm.WaitFor("Jon again.")
}

func TestRenamingANoteOffersToReplaceItsUnlinkedMentions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteTree(t, dir, map[string]string{
		"Mira.md":  "# Mira\n",
		"Diary.md": "# Diary\n\nMet Mira today. See [[Mira]].\n",
		"Other.md": "Mira and a miracle.\n",
	})
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme)}, "Diary.md", "Met Mira today")
	cursorOn(t, tm, "[[Mira]]", 3)
	runPalette(tm, "Rename Link Target")
	tm.WaitFor("New name for Mira")
	tm.Press("ctrl+a")
	tm.Type("Mira Okafor")
	tm.Press("enter")
	tm.WaitFor("Also replace 2 unlinked mentions")
	tm.ClickText("Also replace 2 unlinked mentions")
	tm.WaitFor("Replaced 2 mentions in 2 notes")
	tm.WaitFor("Met Mira Okafor today. See [[Mira Okafor]].")
	tm.WaitForFunc("Other.md rewritten on disk", func(*rig.Screen) bool {
		return harness.ReadFile(t, filepath.Join(dir, "Other.md")) == "Mira Okafor and a miracle.\n"
	})
}
