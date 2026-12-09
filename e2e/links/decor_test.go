package links_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func cellAfter(t testing.TB, s *rig.Screen, anchor string, offset int) rig.Cell {
	t.Helper()
	x, y := find(t, s, anchor)
	return s.Cell(x+offset, y)
}

func assertLinkStyles(t *testing.T, themeID string) {
	th := themeNamed(themeID)
	broken := colorOf(th.Style(theme.MDWikilinkBroken).FG)
	wiki := colorOf(th.Style(theme.MDWikilink).FG)
	tag := colorOf(th.Style(theme.MDTag).FG)
	tm := openNote(t, harness.Launch{Config: bare(themeID)}, "Garden.md", "# Garden")
	s := tm.WaitFor("2 backlinks")

	if c := cellAfter(t, s, "[[Compost]]", 2); c.Fg != wiki || c.Underlined() {
		t.Errorf("resolved wikilink is %+v, want plain %v", c, wiki)
	}
	if c := cellAfter(t, s, "[[Greenhouse]]", 2); c.Fg != broken || c.Underline != rig.UnderlineDashed {
		t.Errorf("broken wikilink is %+v, want dashed %v", c, broken)
	}
	if c := cellAfter(t, s, "[[Greenhouse]]", 0); c.Fg == broken {
		t.Errorf("the brackets of a broken link carry the broken colour: %+v", c)
	}
	if c := cellAfter(t, s, "(Compost.md)", 1); c.Fg != wiki {
		t.Errorf("markdown link to a note is %+v, want %v", c, wiki)
	}
	if c := cellAfter(t, s, "(Missing.md)", 1); c.Fg != broken || c.Underline != rig.UnderlineDashed {
		t.Errorf("markdown link to a missing note is %+v, want dashed %v", c, broken)
	}
	if c := cellAfter(t, s, "#No such heading", 1); c.Fg != broken || c.Underline != rig.UnderlineDashed {
		t.Errorf("missing heading anchor is %+v, want dashed %v", c, broken)
	}
	if c := cellAfter(t, s, "#Turning the heap", 1); c.Fg != wiki || c.Underlined() {
		t.Errorf("existing heading anchor is %+v, want plain %v", c, wiki)
	}
	if c := cellAfter(t, s, "#todo", 1); c.Fg != tag {
		t.Errorf("tag is %+v, want %v", c, tag)
	}
	for _, code := range []string{"[[Not A Link]]", "[[Also Not A Link]]"} {
		if c := cellAfter(t, s, code, 2); c.Fg == broken || c.Fg == wiki || c.Underlined() {
			t.Errorf("%s inside code is styled as a link: %+v", code, c)
		}
	}
	for _, name := range []string{"[[日本語ノート]]", "[[🌱 Seedlings]]", "[[Notes]]", "[[projects/Notes]]"} {
		if c := cellAfter(t, s, name, 2); c.Fg == broken {
			t.Errorf("%s should resolve but is styled broken", name)
		}
	}
	tm.SnapshotPNG("decorations")
}

func TestDecorationsMarkResolvedBrokenAndCodeInADarkTheme(t *testing.T) {
	t.Parallel()
	assertLinkStyles(t, darkTheme)
}

func TestDecorationsMarkResolvedBrokenAndCodeInALightTheme(t *testing.T) {
	t.Parallel()
	assertLinkStyles(t, lightTheme)
}

func TestDecorationsFollowTypingAndUndo(t *testing.T) {
	t.Parallel()
	th := themeNamed(darkTheme)
	broken := colorOf(th.Style(theme.MDWikilinkBroken).FG)
	tm := openNote(t, harness.Launch{Config: bare(darkTheme)}, "Island.md", "# Island")
	tm.Press("ctrl+end")
	tm.Type("To [[Atlantis]] and [[Compost]].")
	tm.ExpectStyleAt("Atlantis", func(c rig.Cell) bool { return c.Fg == broken && c.Underline == rig.UnderlineDashed })
	tm.ExpectStyleAt("Compost", func(c rig.Cell) bool { return c.Fg != broken && !c.Underlined() })
	tm.Press("ctrl+z")
	tm.WaitGone("]].")
	tm.Press("ctrl+z")
	tm.WaitGone("Compost")
	tm.ExpectStyleAt("Atlantis", func(c rig.Cell) bool { return c.Fg == broken })
	tm.Press("ctrl+y")
	tm.ExpectStyleAt("Compost", func(c rig.Cell) bool { return c.Fg != broken && !c.Underlined() })
}

func TestUnsavedBufferFeedsTheIndex(t *testing.T) {
	t.Parallel()
	th := themeNamed(darkTheme)
	broken := colorOf(th.Style(theme.MDWikilinkBroken).FG)
	tm := openNote(t, harness.Launch{Config: bare(darkTheme)}, "Island.md", "# Island")
	tm.WaitFor("0 backlinks")
	tm.Press("ctrl+end")
	tm.Type("## Lagoon")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("Compost.md")
	tm.Press("enter")
	tm.WaitFor("# Compost")
	tm.Press("ctrl+end")
	tm.Type("Swim in [[Island#Lagoon]] not [[Island#Reef]].")
	tm.ExpectStyleAt("#Lagoon", func(c rig.Cell) bool { return c.Fg != broken && !c.Underlined() })
	tm.ExpectStyleAt("#Reef", func(c rig.Cell) bool { return c.Fg == broken && c.Underline == rig.UnderlineDashed })
	tm.Press("alt+,")
	tm.WaitFor("# Island")
	tm.WaitFor("2 backlinks")
	if got := harness.ReadFile(t, tm.Dir()+"/Compost.md"); len(got) == 0 || containsText(got, "Lagoon") {
		t.Fatalf("the unsaved link reached the disk:\n%s", got)
	}
}
