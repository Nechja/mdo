package code

import (
	"testing"

	"mdoffice/internal/core/buffer"
)

func TestMatchBracketSkipsStringsAndComments(t *testing.T) {
	lines := []string{
		`func f(s string) {`,
		`	x := "}" + '{' // }`,
		`	if (a[0]) { y := ")" }`,
		`	# not a comment in go but #[derive(Debug)] stays code`,
		`}`,
	}
	cases := []struct {
		at, want buffer.Pos
	}{
		{buffer.Pos{Line: 0, Col: 17}, buffer.Pos{Line: 4, Col: 0}},
		{buffer.Pos{Line: 4, Col: 0}, buffer.Pos{Line: 0, Col: 17}},
		{buffer.Pos{Line: 0, Col: 6}, buffer.Pos{Line: 0, Col: 15}},
		{buffer.Pos{Line: 2, Col: 4}, buffer.Pos{Line: 2, Col: 9}},
		{buffer.Pos{Line: 2, Col: 6}, buffer.Pos{Line: 2, Col: 8}},
		{buffer.Pos{Line: 2, Col: 11}, buffer.Pos{Line: 2, Col: 22}},
	}
	for _, c := range cases {
		got, ok := MatchBracket(lines, c.at)
		if !ok || got != c.want {
			t.Errorf("match from %v = %v %v, want %v", c.at, got, ok, c.want)
		}
	}
	if _, ok := MatchBracket([]string{"(("}, buffer.Pos{Col: 0}); ok {
		t.Error("an unclosed bracket matched")
	}
	if col, ok := BracketAt(`x := "("`, 6); ok {
		t.Errorf("a bracket inside a string was offered at %d", col)
	}
	if col, ok := BracketAt(`f(x)`, 4); !ok || col != 3 {
		t.Errorf("the bracket just before the cursor: %d %v", col, ok)
	}
}
