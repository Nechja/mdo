package links

import "testing"

func TestUnportableNamesAreRefusedAndOrdinaryOnesAccepted(t *testing.T) {
	for _, name := range []string{"C#", "x^y", "[draft]"} {
		if newNoteNameProblem(name) == "" || unportableName(name) != "" {
			t.Errorf("%q: new notes must refuse it, renames may keep it", name)
		}
	}
	refused := []string{"a*b", "what?", "Meeting: notes", `back\slash`, "pipe|name", "con", "folder/NUL.md", "Aux.txt", "trailing.", "trailing ", "sub./note", "tab\there"}
	for _, name := range refused {
		if unportableName(name) == "" || newNoteNameProblem(name) == "" {
			t.Errorf("%q was accepted", name)
		}
	}
	accepted := []string{"Daily 2026-12-08", "projects/Plan", "Ünïcödé 日本", "console", "CONTRIBUTING", "a.b", "notes/v1.2 draft", "it's fine", "comma, and (parens)", "./here"}
	for _, name := range accepted {
		if problem := unportableName(name); problem != "" {
			t.Errorf("%q refused: %s", name, problem)
		}
	}
}
