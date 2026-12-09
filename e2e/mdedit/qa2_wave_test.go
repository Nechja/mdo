package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA2EnterInsideATaskItemDropsTheSpaceBeforeTheCarriedText(t *testing.T) {
	t.Parallel()
	e := open(t, "- [ ] t1 and more\n- plain   tail\n", harness.Launch{})
	e.goTo(1, 9)
	e.Press("enter")
	e.expectRows("- [ ] t1", "- [ ] and more", "- plain   tail")
	e.at(2, 7)
	e.goTo(3, 8)
	e.Press("enter")
	e.expectRows("- [ ] t1", "- [ ] and more", "- plain", "- tail")
	e.at(4, 3)
	e.Press("ctrl+z")
	e.expectRows("- [ ] t1", "- [ ] and more", "- plain   tail")
	e.at(3, 8)
	e.Press("ctrl+z")
	e.expectRows("- [ ] t1 and more", "- plain   tail")
	e.at(1, 9)
	e.discard()
}

func TestQA2MixedLineEndingsSurviveAnEditAndSaveByteExact(t *testing.T) {
	t.Parallel()
	e := open(t, "# a\r\nb\nc\r\nd\n", harness.Launch{})
	e.goTo(2, 2)
	e.Type("!")
	e.Press("enter")
	e.Type("new")
	e.expectRows("# a", "b!", "new", "c", "d")
	e.expectSaved("# a\r\nb!\nnew\nc\r\nd\n")
	e.Press("ctrl+z", "ctrl+z")
	e.expectRows("# a", "b!", "c", "d")
	e.Press("ctrl+z")
	e.expectRows("# a", "b", "c", "d")
	e.expectSaved("# a\r\nb\nc\r\nd\n")
	e.discard()
}

func TestQA2MovingAndDuplicatingNumberedItemsCarriesEachLinesEnding(t *testing.T) {
	t.Parallel()
	e := open(t, "1. a\r\n2. b\n3. c\r\n", harness.Launch{})
	e.goTo(1, 4)
	e.Press("alt+down")
	e.expectRows("1. b", "2. a", "3. c")
	e.expectSaved("1. b\n2. a\r\n3. c\r\n")
	e.Press("alt+down")
	e.expectRows("1. b", "2. c", "3. a")
	e.expectSaved("1. b\n2. c\r\n3. a\r\n")
	e.Press("alt+up")
	e.expectRows("1. b", "2. a", "3. c")
	e.expectSaved("1. b\n2. a\r\n3. c\r\n")
	e.Press("ctrl+z", "ctrl+z", "ctrl+z")
	e.expectRows("1. a", "2. b", "3. c")
	e.expectSaved("1. a\r\n2. b\n3. c\r\n")
	e.goTo(2, 1)
	e.Press("shift+alt+down")
	e.expectRows("1. a", "2. b", "3. b", "4. c")
	e.expectSaved("1. a\r\n2. b\n3. b\n4. c\r\n")
	e.discard()
}
