package links_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func panelOpen(t testing.TB, tm *rig.Term) *rig.Screen {
	t.Helper()
	tm.Press("alt+b")
	tm.WaitFor("LINKED MENTIONS")
	return tm.WaitGone("Searching your notes")
}

func TestBacklinksPanelListsLinkedAndUnlinkedMentions(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Cols: 130})
	s := panelOpen(t, tm)
	for _, want := range []string{"LINKED MENTIONS", "UNLINKED MENTIONS", "日本語ノート", "🌱 Seedlings", "[[Garden]]", "The garden loves it", "Plot.", "  Link"} {
		if !s.Contains(want) {
			t.Errorf("the panel lacks %q:\n%s", want, s.Text())
		}
	}
	th := themeNamed(darkTheme)
	match := colorOf(th.Style(theme.PickerMatch).FG)
	x, y := find(t, s, "The garden loves")
	if c := s.Cell(x+4, y); c.Fg != match || !c.Bold {
		t.Errorf("the unlinked mention is not emphasised: %+v", c)
	}
	if c := s.Cell(x, y); c.Fg == match {
		t.Errorf("the context around the mention is emphasised too: %+v", c)
	}
	tm.SnapshotPNG("panel")
	tm.Press("alt+b")
	tm.WaitGone("LINKED MENTIONS")
	tm.Type("x")
	tm.WaitFor("Garden.md ●")
}

func TestBacklinksToggleFromMenuPaletteAndStatusBar(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	clickMenu(t, tm, "View")
	tm.WaitFor("Backlinks")
	tm.SnapshotPNG("view-menu")
	tm.ClickText("Backlinks")
	tm.WaitFor("LINKED MENTIONS")
	clickMenu(t, tm, "View")
	tm.WaitFor("✓ Backlinks")
	tm.Press("esc")
	tm.WaitGone("✓ Backlinks")
	runPalette(tm, "Backlinks")
	tm.WaitGone("LINKED MENTIONS")
	tm.ClickText("2 backlinks")
	tm.WaitFor("LINKED MENTIONS")
	tm.ClickText("2 backlinks")
	tm.WaitGone("LINKED MENTIONS")
}

func TestBacklinksFollowTheActiveTabAndOpenEntries(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Cols: 130})
	panelOpen(t, tm)
	tm.Press("down")
	tm.Press("enter")
	tm.WaitFor("庭の記録")
	tm.WaitFor("Ln 3, Col 6")
	s := tm.WaitFor("CJK: [[日本語ノート]]")
	if !s.Contains("1 backlink ") {
		t.Fatalf("the status count did not follow the tab:\n%s", s.Text())
	}
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
	s = tm.WaitFor("🌱 Seedlings")
	x, y := find(t, s, "seed in the [[Garden]]")
	tm.Click(x+2, y)
	tm.WaitFor("# 🌱 Seedlings")
	tm.WaitFor("Ln 3, Col 26")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
	x, y = find(t, tm.Screen(), "▪ 日本語ノート")
	tm.Click(x+3, y)
	tm.WaitFor("庭の記録")
	tm.WaitFor("Ln 1, Col 1")
}

func TestBacklinksUpdateWhileTypingInAnUnsavedNote(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Cols: 130})
	panelOpen(t, tm)
	tm.ClickText("# Garden")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("Island.md")
	tm.Press("enter")
	tm.WaitFor("No other note links here yet")
	tm.Press("ctrl+end")
	tm.Type("Visit the [[Garden]] and the allotment.")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
	s := tm.WaitFor("Visit the [[Garden]]")
	if !s.Contains("3 backlinks") || !s.Contains("▪ Island") {
		t.Fatalf("the unsaved note is missing from the panel:\n%s", s.Text())
	}
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Island.md")); strings.Contains(got, "Garden") {
		t.Fatalf("the unsaved edit reached the disk: %q", got)
	}
}

func TestLinkItRewritesAMentionOnDisk(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Cols: 130})
	compost := filepath.Join(tm.Dir(), "Compost.md")
	before := harness.ReadFile(t, compost)
	panelOpen(t, tm)
	tm.Press("end")
	tm.WaitFor("Enter opens · › Link")
	tm.Press("right")
	tm.WaitFor("Enter links this mention")
	focused := colorOf(themeNamed(darkTheme).Style(theme.ButtonFocused).BG)
	tm.WaitForFunc("the Link button to take the focus", func(s *rig.Screen) bool {
		x, y, ok := s.Find("Plot.  Link")
		return ok && s.Cell(x+7, y).Bg == focused
	})
	tm.SnapshotPNG("button-focused")
	tm.Press("left")
	tm.WaitFor("Enter opens · › Link")
	tm.Press("right", "enter")
	tm.WaitFor("Linked the mention in Compost")
	tm.WaitFor("[[Garden|Plot]]")
	want := strings.Replace(before, "so does the Plot.", "so does the [[Garden|Plot]].", 1)
	if got := harness.ReadFile(t, compost); got != want {
		t.Fatalf("Compost.md is %q, want %q", got, want)
	}
	s := tm.WaitFor("3 backlinks")
	x, y := find(t, s, "loves it…  Link")
	tm.Click(x+len("loves it…  Li"), y)
	tm.WaitFor("4 backlinks")
	tm.WaitFor("No unlinked mentions")
	want = strings.Replace(want, "The garden loves", "The [[garden]] loves", 1)
	if got := harness.ReadFile(t, compost); got != want {
		t.Fatalf("Compost.md is %q, want %q", got, want)
	}
}

func TestLinkItGoesThroughAnOpenBufferAndUndoes(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Config: bare(darkTheme), Cols: 130, Args: []string{".", "Compost.md", "Garden.md"}})
	tm.WaitFor("# Garden")
	compost := filepath.Join(tm.Dir(), "Compost.md")
	before := harness.ReadFile(t, compost)
	panelOpen(t, tm)
	tm.Press("end", "right", "enter")
	tm.WaitFor("Linked the mention in Compost")
	tm.WaitFor("Compost.md ●")
	if got := harness.ReadFile(t, compost); got != before {
		t.Fatalf("linking through an open buffer wrote the file: %q", got)
	}
	tm.WaitFor("3 backlinks")
	tm.ClickText("Compost.md ●")
	tm.WaitFor("so does the [[Garden|Plot]].")
	tm.Press("ctrl+z")
	tm.WaitFor("so does the Plot.")
	tm.WaitFor("Compost.md ×")
	tm.Press("ctrl+y")
	tm.WaitFor("so does the [[Garden|Plot]].")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Compost.md")
	want := strings.Replace(before, "so does the Plot.", "so does the [[Garden|Plot]].", 1)
	if got := harness.ReadFile(t, compost); got != want {
		t.Fatalf("Compost.md is %q, want %q", got, want)
	}
}

func rightClickTree(t testing.TB, tm *rig.Term, name string) {
	t.Helper()
	x, y := find(t, tm.WaitFor("▪ "+name), "▪ "+name)
	tm.RightClick(x+3, y)
}

func TestIndexFollowsRenamesAndDeletes(t *testing.T) {
	t.Parallel()
	tm := openNote(t, harness.Launch{Config: themed(darkTheme), Cols: 150}, "Garden.md", "# Garden")
	tm.WaitFor("2 backlinks")
	panelOpen(t, tm)
	rightClickTree(t, tm, "🌱 Seedlings.md")
	tm.ClickText("Delete…")
	tm.WaitFor("to the trash?")
	tm.ClickText("Delete  ")
	s := tm.WaitFor("1 backlink ")
	if strings.Contains(s.Text(), "Started from seed") {
		t.Fatalf("the deleted note is still listed:\n%s", s.Text())
	}
	broken := colorOf(themeNamed(darkTheme).Style(theme.MDWikilinkBroken).FG)
	waitCell(tm, "[[🌱 Seedlings]]", 5, "broken after the delete", func(c rig.Cell) bool { return c.Fg == broken })

	rightClickTree(t, tm, "Compost.md")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for Compost.md")
	tm.Type("Humus.md")
	tm.Press("enter")
	tm.WaitFor("Renamed to Humus.md")
	tm.WaitFor("need the [[Humus]] heap")
	waitCell(tm, "[[Humus#Turning the heap]]", 3, "resolved after the rename", func(c rig.Cell) bool { return c.Fg != broken })
	tm.ClickText("[[Humus]]")
	tm.Press("ctrl+]")
	tm.WaitFor("Kitchen scraps become soil")
	s = tm.WaitFor("4 backlinks")
	if !s.Contains("Humus.md") {
		t.Fatalf("the renamed note did not open under its new name:\n%s", s.Text())
	}
}

func TestBacklinksPanelInATinyTerminalAndAcrossResizes(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Cols: 60, Rows: 16, Env: []string{"MDO_ICONS=ascii"}})
	tm.Press("alt+b")
	tm.Resize(100, 30)
	s := tm.WaitFor("UNLINKED MENTIONS")
	tm.WaitFor("so does the Plot.")
	if !s.Contains("LINKED MENTIONS") {
		t.Fatalf("the panel lost its sections:\n%s", s.Text())
	}
	tm.SnapshotPNG("resized")
	tm.Resize(64, 16)
	tm.WaitFor("LINKED MENTIONS")
	tm.SnapshotPNG("tiny")
	tm.Press("end")
	tm.WaitFor("Enter opens")
	tm.Press("enter")
	tm.WaitFor("Turn it weekly")
	tm.Resize(60, 16)
	tm.WaitGone("LINKED MENTIONS")
	tm.ClickText("Plot.")
	tm.Type("x")
	tm.WaitFor("so does the xPlot.")
}
