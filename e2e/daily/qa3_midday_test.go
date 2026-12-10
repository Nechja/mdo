package daily_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func quickOpen(tm *rig.Term, query, row string) {
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type(query)
	tm.WaitFor(row)
	tm.Press("enter")
	tm.WaitGone("Quick Open")
}

func TestQA3FileTreeFollowsTheNoteOpenedFromWelcomeSoRenameHitsIt(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Dir: realVault(t)})
	tm.WaitFor("README.md")
	quickOpen(tm, "garden note 130", "garden/garden note 130.md")
	tm.WaitFor("# Garden note 130")
	tm.Press("ctrl+e")
	tm.WaitFor("▪ garden note 130.md")
	tm.Press("f2")
	tm.WaitFor("New name for garden note 130.md")
	tm.Press("esc")
	tm.WaitGone("New name for")
	tm.Press("delete")
	tm.WaitFor("Move garden note 130.md to the trash?")
	tm.Press("esc")
	tm.WaitGone("to the trash?")
	if _, err := os.Stat(filepath.Join(tm.Dir(), "garden", "garden note 130.md")); err != nil {
		t.Fatal(err)
	}
}

func TestQA3DeletedNoteGoesToTheTrashAndComesBackWithItsBacklinks(t *testing.T) {
	t.Parallel()
	dir := realVault(t)
	linker := filepath.Join(dir, "ideas", "archive", "2024", "ideas note 129.md")
	before := harness.ReadFile(t, linker)
	if !strings.Contains(before, "[[garden note 130]]") {
		t.Fatalf("the fixture does not link the note:\n%s", before)
	}
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"garden/garden note 130.md"}})
	tm.WaitFor("# Garden note 130")
	waitStatus(tm, "3 backlinks")
	tm.Press("ctrl+e")
	tm.WaitFor("▪ garden note 130.md")
	tm.Press("delete")
	tm.WaitFor("Move garden note 130.md to the trash?")
	tm.ClickText("  Delete  ")
	tm.WaitGone("# Garden note 130")
	waitStatus(tm, "Moved garden note 130.md to the trash")
	note := filepath.Join(dir, "garden", "garden note 130.md")
	if _, err := os.Stat(note); !os.IsNotExist(err) {
		t.Fatalf("the note is still in the vault: %v", err)
	}
	if after := harness.ReadFile(t, linker); after != before {
		t.Fatalf("deleting rewrote a note that links to it:\n%s", after)
	}
	palette(tm, "Restore from Trash")
	tm.WaitFor("garden/garden note 130.md")
	tm.Press("enter")
	tm.WaitFor("# Garden note 130")
	waitStatus(tm, "3 backlinks")
	if after := harness.ReadFile(t, linker); after != before {
		t.Fatalf("restoring rewrote a note that links to it:\n%s", after)
	}
	if _, err := os.Stat(note); err != nil {
		t.Fatalf("the note was not restored: %v", err)
	}
	if s := tm.Screen().Text(); strings.Contains(s, ".trash") {
		t.Fatalf("the trash folder shows in the vault:\n%s", s)
	}
}

func TestQA3SearchingASentenceShowsTheLineWithThatSentenceFirst(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Dir: realVault(t)})
	tm.WaitFor("README.md")
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	tm.Type("Paragraph 2 about rust")
	s := tm.WaitFor("lines in")
	_, y, ok := s.Find("▪ rust note")
	if !ok {
		t.Fatalf("no rust note is listed:\n%s", s.Text())
	}
	_, hit, ok := s.Find("13  Paragraph 2 about rust")
	if !ok || hit <= y || hit > y+4 {
		t.Fatalf("the line with the sentence is not among the hits under the note:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	waitStatus(tm, "Col 1")
	if !strings.Contains(tm.Screen().Text(), "Paragraph 2 about rust") {
		t.Fatalf("enter did not reveal the matching line:\n%s", tm.Screen().Text())
	}
}
