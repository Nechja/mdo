package links_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const popupEdge = "╰─"

func island(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	if l.Config == "" {
		l.Config = bare(darkTheme)
	}
	tm := openNote(t, l, "Island.md", "# Island")
	tm.WaitFor("0 backlinks")
	tm.Press("ctrl+end")
	return tm
}

func lastLine(tm *rig.Term, want string) {
	tm.WaitForFunc("line 4 to read "+want, func(s *rig.Screen) bool {
		return strings.TrimSpace(s.Line(5)) == "4 "+want
	})
}

func TestLinkCompletionFiltersAndInsertsTheShortestLink(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("See [[")
	s := tm.WaitFor(popupEdge)
	if rows := len(s.FindAll("▪ ")); rows != 11 {
		t.Errorf("want ten suggestions under the tab's icon, found %d:\n%s", rows-1, s.Text())
	}
	tm.SnapshotPNG("popup")
	tm.Type("comp")
	tm.WaitForFunc("the list to narrow to Compost", func(s *rig.Screen) bool {
		return len(s.FindAll("▪ ")) == 2 && s.Contains("▪ Compost")
	})
	tm.Press("enter")
	lastLine(tm, "See [[Compost]]")
	tm.WaitFor("Ln 4, Col 16")
	tm.Type(" and [[budg")
	tm.WaitFor("projects/Budget")
	tm.Press("tab")
	lastLine(tm, "See [[Compost]] and [[Budget]]")
	tm.Press("ctrl+z")
	lastLine(tm, "See [[Compost]] and [[budg]]")
	tm.Press("ctrl+y")
	lastLine(tm, "See [[Compost]] and [[Budget]]")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Island.md")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Island.md")); got != "# Island\n\nNothing links here.\nSee [[Compost]] and [[Budget]]\n" {
		t.Fatalf("saved %q", got)
	}
}

func TestLinkCompletionDisambiguatesAliasesAndUnicode(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("[[proj not")
	tm.WaitFor("projects/Notes")
	tm.Press("enter")
	lastLine(tm, "[[projects/Notes]]")
	tm.Type(" [[allot")
	tm.WaitFor("alias of Garden")
	tm.Press("enter")
	lastLine(tm, "[[projects/Notes]] [[Garden|Allotment]]")
	tm.Type(" [[日本")
	tm.WaitFor("日本語ノート")
	tm.Press("enter")
	lastLine(tm, "[[projects/Notes]] [[Garden|Allotment]] [[日本語ノート]]")
	tm.Type(" [[seedl")
	tm.WaitFor("🌱 Seedlings")
	tm.Press("enter")
	lastLine(tm, "[[projects/Notes]] [[Garden|Allotment]] [[日本語ノート]] [[🌱 Seedlings]]")
}

func TestLinkCompletionSwitchesToHeadingsAndStopsAtThePipe(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("[[Compost#")
	s := tm.WaitFor("Turning the heap")
	if !s.Contains("Ratios") || !s.Contains("H2") {
		t.Fatalf("heading completion is incomplete:\n%s", s.Text())
	}
	tm.SnapshotPNG("headings")
	tm.Type("rat")
	tm.WaitGone("Turning the heap")
	tm.Press("enter")
	lastLine(tm, "[[Compost#Ratios]]")
	tm.Type(" [[Garden|")
	tm.WaitGone("alias of")
	tm.Type("the plot")
	tm.ExpectNoText("alias of")
	tm.Press("enter")
	tm.WaitFor("Ln 5, Col 1")
	if line := strings.TrimSpace(tm.Screen().Line(5)); line != "4 [[Compost#Ratios]] [[Garden|the plot" {
		t.Fatalf("typing an alias was disturbed: %q", line)
	}
}

func TestLinkCompletionHandlesExistingClosingBracketsAndEscape(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("[[]] tail")
	for range len("]] tail") {
		tm.Press("left")
	}
	tm.WaitFor("Ln 4, Col 3")
	tm.Type("gar")
	tm.WaitFor("Garden")
	tm.Press("enter")
	lastLine(tm, "[[Garden]] tail")
	tm.WaitFor("Ln 4, Col 11")
	tm.Press("end")
	tm.Type(" [[]")
	tm.Press("left")
	tm.Type("isl")
	lastLine(tm, "[[Garden]] tail [[isl]]")
	tm.WaitFor(popupEdge)
	tm.Press("esc")
	tm.WaitGone(popupEdge)
	tm.Press("backspace", "backspace", "backspace")
	lastLine(tm, "[[Garden]] tail [[]]")
	tm.Type("[")
	tm.WaitFor(popupEdge)
	lastLine(tm, "[[Garden]] tail [[[]]]")
	tm.Press("esc")
	tm.WaitGone(popupEdge)
	tm.Type("zz")
	tm.ExpectNoText(popupEdge)
	lastLine(tm, "[[Garden]] tail [[[zz]]]")
}

func TestLinkCompletionEscapeKeepsTheTypedText(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("[[comp")
	tm.WaitFor("Compost")
	tm.Press("esc")
	lastLine(tm, "[[comp]]")
	tm.Type("o")
	lastLine(tm, "[[compo]]")
	tm.Press("end")
	tm.Press("enter")
	tm.WaitFor("Ln 5, Col 1")
	tm.Type("`[[code")
	tm.ExpectNoText(popupEdge)
	tm.Press("enter")
	tm.Type("[[zzzz")
	tm.Press("backspace", "backspace", "backspace", "backspace")
	tm.Type("g")
	tm.WaitFor("Garden")
}

func TestTagCompletionOffersExistingTags(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("Remember #")
	s := tm.WaitFor("outdoors/soil")
	for _, want := range []string{"todo", "demo", "office", "3 notes"} {
		if !s.Contains(want) {
			t.Errorf("the tag popup lacks %q:\n%s", want, s.Text())
		}
	}
	tm.SnapshotPNG("tags")
	tm.Type("out")
	tm.WaitGone("demo")
	tm.Press("down")
	tm.Press("enter")
	lastLine(tm, "Remember #outdoors/soil")
	tm.Press("ctrl+z")
	lastLine(tm, "Remember #out")
	tm.Press("enter")
	tm.Type("#")
	tm.ExpectNoText("outdoors/soil")
	tm.Type(" Heading with C#")
	tm.ExpectNoText("outdoors/soil")
}
