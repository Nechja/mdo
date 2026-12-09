package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJToggleTaskChecksCustomStatuses(t *testing.T) {
	t.Parallel()
	e := open(t, "- [/] doing\n- [-] dropped\n- [x] done\n", harness.Launch{})
	e.Press("alt+q")
	e.expectRow(0, "- [x] doing")
	e.Press("down", "alt+q")
	e.expectRow(1, "- [x] dropped")
	e.Press("down", "alt+q")
	e.expectRow(2, "- [ ] done")
	e.expectSaved("- [x] doing\n- [x] dropped\n- [ ] done\n")
}
