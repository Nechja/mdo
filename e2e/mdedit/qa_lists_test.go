package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestQAListEnterOnAnEmptyNestedItemOutdentsOneLevelAtATime(t *testing.T) {
	t.Parallel()
	e := open(t, "- a\n  - b\n    - c", harness.Launch{})
	e.Press("ctrl+end", "enter")
	e.expectRows("- a", "  - b", "    - c", "    -")
	e.at(4, 7)
	e.Press("enter")
	e.expectRows("- a", "  - b", "    - c", "  -")
	e.at(4, 5)
	e.Press("enter")
	e.expectRows("- a", "  - b", "    - c", "-")
	e.at(4, 3)
	e.Press("enter")
	e.expectRows("- a", "  - b", "    - c", "")
	e.at(4, 1)
	e.Press("ctrl+z")
	e.expectRows("- a", "  - b", "    - c", "-")
	e.Press("ctrl+z")
	e.expectRows("- a", "  - b", "    - c", "  -")
	e.at(4, 5)
	e.Type("d")
	e.expectSaved("- a\n  - b\n    - c\n  - d")
	e.quit()
}

func TestQAListEnterOnAnEmptyNestedOrderedItemJoinsTheParentNumbering(t *testing.T) {
	t.Parallel()
	e := open(t, "1. a\n2. b\n   1. c\n", harness.Launch{})
	e.goTo(3, 8)
	e.Press("enter")
	e.expectRows("1. a", "2. b", "   1. c", "   2.")
	e.Press("enter")
	e.expectRows("1. a", "2. b", "   1. c", "3.")
	e.at(4, 4)
	e.Press("enter")
	e.expectRows("1. a", "2. b", "   1. c", "")
	e.discard()
}

func TestQAListTabKeepsTheCaretOnItsCharacterAndASelectionOnItsLines(t *testing.T) {
	t.Parallel()
	e := open(t, "1. one\n2. two\n3. three\n4. four\n", harness.Launch{})
	e.Press("down", "tab")
	e.expectRows("1. one", "   1. two", "2. three", "3. four")
	e.at(2, 4)
	e.Press("down", "tab")
	e.expectRows("1. one", "   1. two", "   2. three", "2. four")
	e.at(3, 7)
	e.Press("shift+tab")
	e.expectRows("1. one", "   1. two", "2. three", "3. four")
	e.at(3, 4)
	e.Press("up", "home", "home", "shift+tab")
	e.expectRows("1. one", "2. two", "3. three", "4. four")
	e.at(2, 1)
	e.Press("shift+down", "shift+down")
	e.selected("3 lines, 16 chars")
	e.Press("tab")
	e.expectRows("1. one", "   1. two", "   2. three", "2. four")
	e.selected("3 lines, 22 chars")
	e.Press("shift+tab")
	e.expectRows("1. one", "2. two", "3. three", "4. four")
	e.selected("3 lines, 16 chars")
	e.discard()
}
