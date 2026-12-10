package merge

import (
	"slices"
	"testing"

	"mdoffice/internal/core/markdown"
)

func TestUJCodeLineChangedOnBothSidesIsAConflict(t *testing.T) {
	for _, tc := range []struct{ base, mine, theirs string }{
		{`	log.Printf("saved. retrying")`, `	log.Printf("saved. retrying soon")`, `	log.Printf("saved. giving up")`},
		{"  return ok ? `ok ${n}` : `bad ${n}`;", "  return fine ? `ok ${n}` : `bad ${n}`;", "  return ok ? `ok ${n}` : `worse ${n}`;"},
	} {
		base := []string{"func f() {", tc.base, "}"}
		for _, path := range []string{"main.go", "app.js", "Makefile"} {
			prose := ProseLanguage(markdown.DetectLanguage(path, base[0]), path)
			r := Three(base, []string{"func f() {", tc.mine, "}"}, []string{"func f() {", tc.theirs, "}"}, prose)
			if r.Conflicts != 1 || r.Mine[1] != tc.mine || r.Theirs[1] != tc.theirs {
				t.Fatalf("%s: code line merged: %+v", path, r)
			}
		}
	}
	base := []string{"# Notes", "", "It rained. We read."}
	prose := ProseLanguage(markdown.DetectLanguage("notes.md", base[0]), "notes.md")
	if r := Three(base, []string{"# Notes", "", "It poured. We read."}, []string{"# Notes", "", "It rained. We read books."}, prose); r.Conflicts != 0 || r.Mine[2] != "It poured. We read books." {
		t.Fatalf("markdown prose not merged by sentence: %+v", r)
	}
}

func TestUJProseMergeLeavesCodeLinesInMarkdownAlone(t *testing.T) {
	base := []string{"# Notes", "", "```go", `log.Printf("saved. retrying")`, "```", "", "| a. b | c. d |"}
	mine := slices.Clone(base)
	mine[3] = `log.Printf("saved. now retrying")`
	mine[6] = "| a. B | c. d |"
	theirs := slices.Clone(base)
	theirs[3] = `log.Printf("saved. retrying") ; giving up`
	theirs[6] = "| a. b | c. D |"
	r := Three(base, mine, theirs, true)
	if r.Conflicts != 2 {
		t.Fatalf("fenced code or table row merged by sentence: %+v", r)
	}
	front := []string{"---", "title: One. Two", "---", "Body."}
	m, th := slices.Clone(front), slices.Clone(front)
	m[1], th[1] = "title: Uno. Two", "title: One. Dos"
	if r := Three(front, m, th, true); r.Conflicts != 1 {
		t.Fatalf("front matter merged by sentence: %+v", r)
	}
	code := []string{"Use it. Then: x := f(a, b);"}
	if r := Three(code, []string{"Use it now. Then: x := f(a, b);"}, []string{"Use it. Then: x := f(a, c);"}, true); r.Conflicts != 1 {
		t.Fatalf("code-looking prose line merged by sentence: %+v", r)
	}
}

func TestUJProseMergeStillJoinsSentences(t *testing.T) {
	base := []string{"It rained. We read."}
	r := Three(base, []string{"It poured. We read."}, []string{"It rained. We read books."}, true)
	if r.Conflicts != 0 || r.Mine[0] != "It poured. We read books." {
		t.Fatalf("got %+v", r)
	}
}

func TestUJKeepBothOnCodeIsBlockOrderYoursThenTheirs(t *testing.T) {
	theirs := []string{"A = 1", "B = 2"}
	yours := []string{"A = 10", "B = 20"}
	if got := Both(theirs, yours, false); !slices.Equal(got, []string{"A = 10", "B = 20", "A = 1", "B = 2"}) {
		t.Fatalf("got %q", got)
	}
	line := "  return ok ? `ok ${n}` : `bad ${n}`;"
	cur := "  return ok ? `fine ${n}` : `bad ${n}`;"
	if got := Both([]string{line}, []string{cur}, false); !slices.Equal(got, []string{cur, line}) {
		t.Fatalf("got %q", got)
	}
	if got := Both([]string{"We go. Pack light."}, []string{"We go. Pack heavy."}, true); !slices.Equal(got, []string{"We go. Pack light. Pack heavy."}) {
		t.Fatalf("prose got %q", got)
	}
	if got := Both([]string{"It rained again. Ana stayed.", "Twice daily. Ben walked."}, []string{"It rained again. Cleo stayed.", "Twice daily. Ben walked."}, true); !slices.Equal(got, []string{"It rained again. Ana stayed. Cleo stayed.", "Twice daily. Ben walked."}) {
		t.Fatalf("multi-line prose got %q", got)
	}
}

func TestUJNeighbouringListItemsOnlyConflictWhereTheyOverlap(t *testing.T) {
	base := []string{"- apples", "- pears", "- plums", "- limes"}
	mine := []string{"- apples", "- pears", "- plums ripe", "- limes"}
	theirs := []string{"- apples", "- PEARS", "- PLUMS", "- limes"}
	r := Three(base, mine, theirs, true)
	if r.Conflicts != 1 || !slices.Equal(r.Mine, []string{"- apples", "- PEARS", "- plums ripe", "- limes"}) || !slices.Equal(r.Theirs, []string{"- apples", "- PEARS", "- PLUMS", "- limes"}) {
		t.Fatalf("got %+v", r)
	}
	rows := []string{"| a | 1 |", "| b | 2 |", "| c | 3 |"}
	m, th := slices.Clone(rows), []string{"| a | 1 |", "| b | 20 |", "| c | 30 |"}
	m[1] = "| b | 2 | x |"
	r = Three(rows, m, th, true)
	if r.Conflicts != 1 || r.Mine[2] != "| c | 30 |" {
		t.Fatalf("rows got %+v", r)
	}
}
