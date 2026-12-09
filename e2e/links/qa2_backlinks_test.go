package links_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const qa2Multi = "Garden here, the garden there, and GARDEN again.\n"

func qa2MultiVault(t testing.TB, extra string) string {
	t.Helper()
	dir := linksVault(t)
	harness.WriteFile(t, filepath.Join(dir, "Multi.md"), qa2Multi+extra)
	return dir
}

func qa2FirstMultiMention(t testing.TB, tm *rig.Term) {
	t.Helper()
	tm.Press("alt+b")
	tm.WaitFor("LINKED MENTIONS")
	tm.WaitGone("Searching your notes")
	tm.Press("end", "up", "up")
	tm.Press("right")
	tm.WaitFor("Enter links this mention")
}

func TestQA2LinkingTwoMentionsOnOneLineInAnOpenNoteLinksBoth(t *testing.T) {
	t.Parallel()
	dir := qa2MultiVault(t, "")
	tm := start(t, harness.Launch{Dir: dir, Cols: 130, Config: bare(lightTheme), Args: []string{".", "Multi.md", "Garden.md"}})
	tm.WaitFor("# Garden")
	qa2FirstMultiMention(t, tm)
	tm.Press("enter", "enter")
	tm.WaitFor("Multi.md ●")
	tm.ClickText("Multi.md ●")
	tm.WaitFor("[[Garden]] here, the [[garden]] there, and GARDEN again.")
	tm.ExpectNoText("Could not link")
	tm.Press("ctrl+z")
	tm.WaitFor("[[Garden]] here, the garden there, and GARDEN again.")
}

func TestQA2LinkingTwoMentionsOnOneLineOnDiskKeepsBothEdits(t *testing.T) {
	t.Parallel()
	dir := qa2MultiVault(t, "")
	tm := start(t, harness.Launch{Dir: dir, Cols: 130, Config: bare(darkTheme), Args: []string{".", "Garden.md"}})
	tm.WaitFor("# Garden")
	qa2FirstMultiMention(t, tm)
	tm.Press("enter", "enter", "enter")
	path := filepath.Join(dir, "Multi.md")
	want := "[[Garden]] here, the [[garden]] there, and [[GARDEN]] again.\n"
	tm.WaitForFunc("Multi.md on disk to hold all three links", func(*rig.Screen) bool { return harness.ReadFile(t, path) == want })
	tm.ExpectNoText("Could not link")
}

func TestQA2UnlinkedMentionsLeaveTagsMathAndCommentsAlone(t *testing.T) {
	t.Parallel()
	dir := linksVault(t)
	harness.WriteFile(t, filepath.Join(dir, "Multi.md"), "#garden and $garden$ and <!-- garden --> and %%garden%%\nthe garden\n")
	tm := start(t, harness.Launch{Dir: dir, Cols: 130, Config: bare(darkTheme), Args: []string{".", "Garden.md"}})
	tm.WaitFor("# Garden")
	tm.Press("alt+b")
	tm.WaitFor("LINKED MENTIONS")
	s := tm.WaitGone("Searching your notes")
	_, y := find(t, s, "UNLINKED MENTIONS")
	if row := strings.TrimRight(s.Line(y), " │▐"); !strings.HasSuffix(row, " 3") {
		t.Fatalf("want 3 unlinked mentions (2 in Compost, 1 in Multi), got %q:\n%s", row, s.Text())
	}
	tm.ExpectText("the garden")
	tm.ExpectNoText("#garden and")
}
