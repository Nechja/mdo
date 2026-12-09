package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJEnterOnAnEmptyTaskEndsTheList(t *testing.T) {
	t.Parallel()
	e := open(t, "## Tasks\n\n", harness.Launch{})
	e.Press("down", "down")
	e.Type("- [ ] milk")
	e.Press("enter")
	e.expectRow(3, "- [ ]")
	e.Press("enter")
	e.Type("after")
	e.expectSaved("## Tasks\n\n- [ ] milk\nafter\n")
}

func TestUJEnterOnAToggledEmptyTaskEndsTheList(t *testing.T) {
	t.Parallel()
	e := open(t, "## Tasks\n\n", harness.Launch{})
	e.Press("down", "down", "alt+q")
	e.Type("milk")
	e.Press("enter", "enter")
	e.Type("after")
	e.expectSaved("## Tasks\n\n- [ ] milk\nafter\n")
}
