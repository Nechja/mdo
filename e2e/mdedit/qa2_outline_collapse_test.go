package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const qa2OutlineDoc = "# Top\n\n## Notes\n\n### a1\n\n## Other\n\n### b1\n\n## Notes\n\n### c1\n\nSetext\n======\n\nbody\n"

func TestQA2OutlineCollapseBelongsToOneHeadingAndSurvivesItsEdits(t *testing.T) {
	t.Parallel()
	for _, l := range []harness.Launch{{}, {Keyboard: rig.KeyboardKitty, Args: []string{"--theme", "paper"}}} {
		e := open(t, qa2OutlineDoc, l)
		e.showOutline()
		e.expectOutline(" ⌄ Top", "   ⌄ Notes", "       a1", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")
		e.Click(3, outlineTop+1)
		e.expectOutline(" ⌄ Top", "   › Notes", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")

		e.Click(e.x+5, e.y+17)
		e.goTo(3, 9)
		e.Type("X")
		e.expectOutline(" ⌄ Top", "   › NotesX", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")
		e.Press("ctrl+z")
		e.expectOutline(" ⌄ Top", "   › Notes", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")

		e.goTo(2, 1)
		e.Paste("## New")
		e.expectOutline(" ⌄ Top", "     New", "   › Notes", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")
		e.Press("ctrl+z")
		e.expectOutline(" ⌄ Top", "   › Notes", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")

		e.ClickText("Filter headings")
		e.Type("a1")
		e.expectOutline(" ⌄ Top", "   ⌄ Notes", "       a1")
		e.Press("esc")
		e.expectOutline(" ⌄ Top", "   › Notes", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")
		e.discard()
	}
}

func TestQA2OutlineHighlightsTheHeadingAtSectionBoundaries(t *testing.T) {
	t.Parallel()
	e := open(t, "intro\n\n"+qa2OutlineDoc, harness.Launch{})
	e.showOutline()
	e.expectOutline(" ⌄ Top", "   ⌄ Notes", "       a1", "   ⌄ Other", "       b1", "   ⌄ Notes", "       c1", "   Setext")
	e.Click(e.x+5, e.y+19)
	for _, stop := range []struct{ line, row int }{
		{3, 0}, {5, 1}, {6, 1}, {8, 2}, {12, 4}, {16, 6}, {17, 7}, {18, 7}, {21, 7},
	} {
		e.goTo(stop.line, 1)
		e.expectCurrentHeading(6, stop.row)
	}
	e.goTo(1, 1)
	e.WaitForFunc("no heading to be current before the first heading", func(s *rig.Screen) bool {
		for y := 0; y < 8; y++ {
			if s.Cell(6, outlineTop+y).Bg == e.bg(theme.CurrentLine) {
				return false
			}
		}
		return true
	})
	e.discard()
}
