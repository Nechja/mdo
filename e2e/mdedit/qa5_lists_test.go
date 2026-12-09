package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA5TypingTheSameBulletAfterAContinuedItemIsSwallowedAndUndoable(t *testing.T) {
	t.Parallel()
	e := open(t, "- a", harness.Launch{})
	e.Press("ctrl+end", "enter")
	e.expectRows("- a", "-")
	e.Type("- ")
	e.at(2, 3)
	e.expectRows("- a", "-")
	e.Type("b")
	e.expectRows("- a", "- b")
	e.Press("ctrl+z")
	e.expectRows("- a", "-")
	e.at(2, 3)
	e.Press("ctrl+z")
	e.expectRows("- a", "- -")
	e.at(2, 5)
	e.Type("c")
	e.expectSaved("- a\n- - c")
	e.quit()
}

func TestQA5EachKindOfListMarkerIsNotDoubledWhenTypedAgain(t *testing.T) {
	t.Parallel()
	cases := []struct{ doc, typed, want string }{
		{"* a", "* b", "* a\n* b"},
		{"* a", "- b", "* a\n* b"},
		{"1. a", "2. b", "1. a\n2. b"},
		{"1. a", "1. b", "1. a\n2. b"},
		{"- [ ] a", "- [ ] b", "- [ ] a\n- [ ] b"},
		{"- [x] a", "- [ ] b", "- [x] a\n- [ ] b"},
		{"> - a", "- b", "> - a\n> - b"},
		{"- [ ] a", "- b", "- [ ] a\n- [ ] - b"},
		{"1. a", "1) b", "1. a\n2. 1) b"},
		{"- a", "-x", "- a\n- -x"},
	}
	for _, c := range cases {
		t.Run(c.doc+" then "+c.typed, func(t *testing.T) {
			t.Parallel()
			e := open(t, c.doc, harness.Launch{})
			e.Press("ctrl+end", "enter")
			e.Type(c.typed)
			e.expectSaved(c.want)
			e.quit()
		})
	}
}

func TestQA5AMarkerTypedAfterMovingAwayAndBackIsKept(t *testing.T) {
	t.Parallel()
	e := open(t, "- a", harness.Launch{})
	e.Press("ctrl+end", "enter")
	e.expectRows("- a", "-")
	e.Press("up", "down", "end")
	e.Type("- b")
	e.expectSaved("- a\n- - b")
	e.quit()
}

func TestQA5AListCommandOnAnEmptyLineStartsAList(t *testing.T) {
	t.Parallel()
	e := open(t, "Intro\n\n", harness.Launch{})
	e.Press("ctrl+end")
	e.menu("Format", "Task List")
	e.expectRows("Intro", "", "- [ ]")
	e.at(3, 7)
	e.Type("pack bags")
	e.Press("enter")
	e.Type("buy snacks")
	e.Press("enter", "enter")
	e.palette("Numbered List")
	e.at(5, 4)
	e.Type("first")
	e.Press("enter")
	e.Type("second")
	e.Press("enter", "enter")
	e.menu("Format", "Bullet List")
	e.Type("dot")
	e.expectSaved("Intro\n\n- [ ] pack bags\n- [ ] buy snacks\n1. first\n2. second\n- dot\n")
	e.Press("ctrl+z")
	e.expectRows("Intro", "", "- [ ] pack bags", "- [ ] buy snacks", "1. first", "2. second", "-")
	e.quit()
}
