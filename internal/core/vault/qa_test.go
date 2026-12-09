package vault

import (
	"reflect"
	"testing"
)

func TestUnlinkedMentionsSkipCode(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Compost.md": "# Compost\n",
		"Code.md":    "`Compost` in a span and Compost outside.\n\n```\nCompost fenced\n```\n~~~\nCompost tilde\n~~~\nCompost after\n",
	})
	type at struct{ Line, Start int }
	var got []at
	for _, m := range v.UnlinkedMentions("Compost.md") {
		got = append(got, at{m.Line, m.Start})
	}
	want := []at{{0, 24}, {8, 0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mentions at %v, want %v", got, want)
	}
}

func TestReferenceLinksResolveCountAsBacklinksAndFollowRenames(t *testing.T) {
	v, _ := build(t, map[string]string{
		"projects/Budget.md": "# Budget\n",
		"Refs.md":            "See [the budget][bud] and again [bud][].\n\n[bud]: projects/Budget.md#Totals \"Numbers\"\n",
		"deep/Other.md":      "[b]: <../projects/Budget.md>\n\nUse [it][b].\n",
	})
	back := v.Backlinks("projects/Budget.md")
	if len(back) != 3 {
		t.Fatalf("want three backlinks through reference definitions, got %+v", back)
	}
	edits := v.RenameNote("projects/Budget.md", "work/Money.md")
	want := []FileEdit{
		{Path: "Refs.md", Edits: []TextEdit{{Line: 2, Start: 7, End: 25, NewText: "work/Money.md"}}},
		{Path: "deep/Other.md", Edits: []TextEdit{{Line: 0, Start: 6, End: 27, NewText: "../work/Money.md"}}},
	}
	if !reflect.DeepEqual(edits, want) {
		t.Errorf("rename edits\n got %+v\nwant %+v", edits, want)
	}
}

func TestBlocksOfANote(t *testing.T) {
	v, _ := build(t, map[string]string{"A.md": "One. ^one\n\nTwo ^two\n"})
	got := v.Blocks("A.md")
	if len(got) != 2 || got[0].ID != "one" || got[1].ID != "two" || got[1].Line != 2 {
		t.Errorf("blocks %+v", got)
	}
	if v.Blocks("Missing.md") != nil {
		t.Error("blocks of a note that is not indexed")
	}
}
