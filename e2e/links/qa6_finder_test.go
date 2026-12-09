package links_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQA6HitsInsideOneNoteAreListedInLineOrder(t *testing.T) {
	t.Parallel()
	dir := qa5Vault(t, map[string]string{
		"Hub.md":   "# Hub\n",
		"Fruit.md": "# Fruit\n\nfirst: a red door\n\nsecond: an apple tree\n\nthird: one red apple\n\nfourth: red again\n",
	})
	tm := qa5Finder(t, harness.Launch{Dir: dir})
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	tm.Type("red apple")
	s := tm.WaitFor("third: one red apple")
	order := []string{"first: a red door", "second: an apple tree", "third: one red apple", "fourth: red again"}
	last := -1
	for _, text := range order {
		_, y := find(t, s, text)
		if y <= last {
			t.Fatalf("%q is listed above an earlier line:\n%s", text, s.Text())
		}
		last = y
	}
}

func TestQA6TypingAHashOrPipeRightAfterAcceptingALinkContinuesInsideIt(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("See [[comp")
	tm.WaitForFunc("the list to narrow to Compost", func(s *rig.Screen) bool { return s.Contains("▪ Compost") })
	tm.Press("enter")
	lastLine(tm, "See [[Compost]]")
	tm.Type("#")
	lastLine(tm, "See [[Compost#]]")
	tm.WaitFor("Turning the heap")
	tm.Type("rat")
	tm.WaitGone("Turning the heap")
	tm.Press("enter")
	lastLine(tm, "See [[Compost#Ratios]]")

	tm.Type(" [[budg")
	tm.WaitFor("projects/Budget")
	tm.Press("tab")
	lastLine(tm, "See [[Compost#Ratios]] [[Budget]]")
	tm.Type("#")
	lastLine(tm, "See [[Compost#Ratios]] [[Budget#]]")
	tm.Press("esc")
	tm.Press("ctrl+z")
	lastLine(tm, "See [[Compost#Ratios]] [[Budget]]#")
	tm.Press("ctrl+z")
	lastLine(tm, "See [[Compost#Ratios]] [[Budget]]")
	tm.Press("end")
	tm.Type(" [[budg")
	tm.WaitFor("projects/Budget")
	tm.Press("tab")
	tm.Type("|money")
	lastLine(tm, "See [[Compost#Ratios]] [[Budget]] [[Budget|money]]")
	tm.Press("end")
	tm.Type(" #tag")
	lastLine(tm, "See [[Compost#Ratios]] [[Budget]] [[Budget|money]] #tag")
}

func TestQA6AHashTypedLaterAfterALinkStaysOutside(t *testing.T) {
	t.Parallel()
	tm := island(t, harness.Launch{})
	tm.Type("See [[comp")
	tm.WaitForFunc("the list to narrow to Compost", func(s *rig.Screen) bool { return s.Contains("▪ Compost") })
	tm.Press("enter")
	lastLine(tm, "See [[Compost]]")
	tm.Press("left", "right")
	tm.Type(" #")
	lastLine(tm, "See [[Compost]] #")
	tm.Press("backspace", "backspace")
	tm.Type("#")
	lastLine(tm, "See [[Compost]]#")
}
