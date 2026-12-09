package find_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestPreserveCaseAdaptsEachReplacementAndIsOneUndoStep(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.openReplace()
	f.Type("cat")
	f.cursorInField("cat")
	f.keepCase(false)
	f.Press("alt+p")
	f.status("Preserve Case on")
	f.keepCase(true)
	f.Press("enter")
	f.WaitFor("The quick brown cat jumps")
	f.Press("enter")
	f.WaitFor("A cat is not a Fox")
	f.Press("enter")
	f.WaitFor("A cat is not a Cat")
	f.WaitFor("1 of 6")
	f.Press("ctrl+z")
	f.WaitFor("A cat is not a Fox")
	f.Press("ctrl+y")
	f.WaitFor("A cat is not a Cat")
	f.Press("alt+a")
	f.WaitFor("Replaced 6 occurrences")
	f.WaitFor("No results")
	want := strings.NewReplacer("fox", "cat", "Fox", "Cat").Replace(note)
	f.Press("ctrl+z")
	f.WaitFor("A cat is not a Cat, but foxes are foxy.")
	f.WaitFor("6 found")
	f.Press("ctrl+y")
	f.WaitFor("but cates are caty.")
	f.save(want)

	x, y := f.locate(f.Screen(), "AB")
	f.Click(x+2, y)
	f.keepCase(false)
	f.MouseMove(x, y)
	f.status("Preserve Case (Alt+P)")
	f.Click(x-1, y)
	f.keepCase(true)
	f.Click(x-2, y)
	f.keepCase(true)
}

func TestPreserveCaseKeepsUpperCaseAndWorksWithRegexGroups(t *testing.T) {
	t.Parallel()
	f := open(t, "Color colors COLOR\ncolor\n", setup{})
	f.search("col(o)r")
	f.Press("alt+r")
	f.WaitFor("1 of 4")
	f.openReplace()
	f.Type("col$1ur")
	f.Press("alt+p")
	f.keepCase(true)
	f.Press("alt+a")
	f.WaitFor("Replaced 4 occurrences")
	f.save("Colour colours COLOUR\ncolour\n")
}

func TestRegexReplacementUnderstandsNewlineAndTabEscapes(t *testing.T) {
	t.Parallel()
	f := open(t, "one, two, three\nfour, five\n", setup{})
	f.search(", ")
	f.WaitFor("1 of 3")
	f.openReplace()
	f.Type(`\n`)
	f.Press("alt+a")
	f.WaitFor(`one\ntwo\nthree`)
	f.Press("ctrl+z")
	f.WaitFor("one, two, three")
	f.Press("alt+r")
	f.pressed(".*")
	f.Press("enter")
	f.WaitForFunc("the first separator to become a line break", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(f.y), " 1 one  ") && strings.Contains(s.Line(f.y+1), " 2 two, three")
	})
	f.WaitFor("1 of 2")
	f.Press("alt+a")
	f.WaitFor("Replaced 2 occurrences")
	f.save("one\ntwo\nthree\nfour\nfive\n")
	f.Press("ctrl+z")
	f.WaitFor("two, three")
	f.Press("ctrl+z")
	f.WaitFor("one, two, three")
	f.ExpectText("four, five")
}

func TestEscLeavesTheMatchSelectedSoTypingReplacesIt(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.search("brown")
	f.WaitFor("1 of 1")
	f.Press("esc")
	f.barClosed()
	f.status("5 selected")
	f.span(2, 10, 15, theme.Selection)
	f.Type("red")
	f.WaitFor("The quick red fox jumps")
	f.status("Ln 3, Col 14")
	f.Press("ctrl+z")
	f.WaitFor("The quick brown fox jumps")
}

func TestReplaceAllDoesNotCoverTheBarWithAToastWhenItIsDockedAtTheBottom(t *testing.T) {
	t.Parallel()
	wide := strings.Repeat("lorem ipsum ", 5) + "filler\n"
	f := open(t, wide+wide+wide+note, setup{})
	f.search("filler")
	f.WaitFor("1 of 3")
	_, rows := f.Screen().Size()
	docked := f.WaitForFunc("the bar to dock at the bottom, away from the match it would cover", func(s *rig.Screen) bool {
		_, y, ok := s.Find(barMarker)
		return ok && y > rows-8
	})
	_, barY, _ := docked.Find(barMarker)
	f.openReplace()
	f.Type("x")
	f.Press("alt+a")
	s := f.status("Replaced 3 occurrences")
	if s.Contains("✓ Replaced") {
		t.Fatalf("a toast was raised next to the bar docked at row %d:\n%s", barY, s.Text())
	}
	f.WaitFor("lorem ipsum x")
}

func (f *findRig) keepCase(on bool) *rig.Screen {
	f.t.Helper()
	accent := f.bg(theme.StatusAccent)
	return f.WaitForFunc("the preserve-case toggle to be in the expected state", func(s *rig.Screen) bool {
		_, barY, ok := s.Find(barMarker)
		if !ok {
			return false
		}
		for _, hit := range s.FindAll("AB") {
			if hit.Y == barY+1 {
				return s.Cell(hit.X, hit.Y).Bg.Near(accent, 2) == on
			}
		}
		return false
	})
}
