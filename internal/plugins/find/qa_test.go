package find

import (
	"testing"

	"mdoffice/internal/core/buffer"
)

func TestReplacementEscapesOnlyApplyInRegexMode(t *testing.T) {
	cases := []struct {
		text  string
		regex bool
		want  string
	}{
		{`a\nb`, true, "a\nb"},
		{`a\tb`, true, "a\tb"},
		{`a\\nb`, true, `a\nb`},
		{`$1\n$2`, true, "${1}\n${2}"},
		{`keep \d and trailing \`, true, `keep \d and trailing \`},
		{`a\nb`, false, `a\nb`},
	}
	for _, c := range cases {
		if got := replacementTemplate(c.text, c.regex, 99); got != c.want {
			t.Errorf("replacementTemplate(%q, regex=%v) = %q, want %q", c.text, c.regex, got, c.want)
		}
	}
}

func TestPreserveCaseFollowsTheMatchedText(t *testing.T) {
	cases := [][3]string{
		{"cat", "dog", "dog"},
		{"Cat", "dog", "Dog"},
		{"CAT", "dog", "DOG"},
		{"cat", "Dog", "dog"},
		{"cAt", "dog", "dog"},
		{"CaT", "dog", "Dog"},
		{"123", "Dog", "Dog"},
		{"Élan", "été", "Été"},
		{"ÉLAN", "été", "ÉTÉ"},
		{"Cat", "", ""},
	}
	for _, c := range cases {
		if got := preserveCase(c[0], c[1]); got != c[2] {
			t.Errorf("preserveCase(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

func TestExpanderExpandsGroupsPerMatchAndKeepsCase(t *testing.T) {
	b := bufferOf("Color colors COLOR\ncolor")
	x, err := newExpander(`col(o)r`, flags{regex: true}, replacementTemplate(`col$1ur`, true, 1), true)
	if err != nil {
		t.Fatal(err)
	}
	q := compiled(t, `col(o)r`, buffer.FindOptions{Regex: true})
	var got []string
	for _, r := range b.FindAll(q) {
		got = append(got, x.expand(b, r))
	}
	want := []string{"Colour", "colour", "COLOUR", "colour"}
	if len(got) != len(want) {
		t.Fatalf("expanded %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("match %d expanded to %q, want %q", i, got[i], want[i])
		}
	}
}

func TestEndOfInsertCountsLinesAndBytes(t *testing.T) {
	start := buffer.Pos{Line: 3, Col: 5}
	if got := endOfInsert(start, "héllo"); got != (buffer.Pos{Line: 3, Col: 11}) {
		t.Errorf("single line: %+v", got)
	}
	if got := endOfInsert(start, "a\nbc\ndé"); got != (buffer.Pos{Line: 5, Col: 3}) {
		t.Errorf("multi line: %+v", got)
	}
}
