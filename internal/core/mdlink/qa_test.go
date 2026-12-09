package mdlink

import (
	"reflect"
	"strings"
	"testing"
)

func TestSetextHeadingsNeedAParagraphLineDirectlyAbove(t *testing.T) {
	text := strings.Join([]string{
		"Title *one*",
		"===",
		"",
		"Second",
		"---",
		"",
		"---",
		"- item",
		"---",
		"> quote",
		"===",
		"```",
		"Fenced",
		"===",
		"```",
		"| a | b |",
		"---",
		"## Atx",
		"---",
		"   Indented title  ",
		"  ====  ",
		"para",
		"- - -",
	}, "\n")
	type h struct {
		Level int
		Text  string
		Line  int
	}
	var got []h
	for _, x := range Parse(text).Headings {
		got = append(got, h{x.Level, x.Text, x.Line})
	}
	want := []h{{1, "Title one", 0}, {2, "Second", 3}, {2, "Atx", 17}, {1, "Indented title", 19}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("headings\n got %+v\nwant %+v", got, want)
	}
}

func TestReferenceLinksResolveThroughTheirDefinitions(t *testing.T) {
	text := strings.Join([]string{
		"See [the heap][compost] and [Budget][] plus [site][Web].",
		"An array a[i][j] and [undefined][nope] and a footnote[^1][x].",
		"",
		"[compost]: Compost.md#Turning \"Heap\"",
		"[budget]: <projects/My Budget.md>",
		"[WEB]: https://example.org",
		"[web]: https://ignored.example",
		"[^1]: a footnote, not a definition",
		"```",
		"[fenced]: Nope.md",
		"```",
	}, "\n")
	d := Parse(text)
	type l struct {
		Target, Heading, Text, Title string
		External                     bool
		Start, End                   int
	}
	var got []l
	for _, x := range d.Links {
		if x.Kind == Markdown {
			got = append(got, l{x.Target, x.Heading, x.Text, x.Title, x.External, x.Start, x.End})
		}
	}
	want := []l{
		{"Compost.md", "Turning", "the heap", "Heap", false, 4, 23},
		{"projects/My Budget.md", "", "Budget", "", false, 28, 38},
		{"https://example.org", "", "site", "", true, 44, 55},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("reference links\n got %+v\nwant %+v", got, want)
	}
	if _, fenced := d.Refs["fenced"]; fenced {
		t.Error("a definition inside a code fence was collected")
	}
	if def := d.Refs["budget"]; def.Line != 4 || text[strings.Index(text, "[budget]"):][def.Start:def.End] != "projects/My Budget.md" {
		t.Errorf("the definition does not point at its destination: %+v", def)
	}
}

func TestBlocksListsBlockIdentifiersOutsideCode(t *testing.T) {
	text := "First paragraph. ^first\n\n- item ^item-2\n^alone\nnot^glued\nprice ^ 5\n```\ncode ^nope\n```\ntrailing space ^end  \n"
	got := Blocks(text)
	want := []Block{{"first", 0, "First paragraph."}, {"item-2", 2, "- item"}, {"alone", 3, ""}, {"end", 9, "trailing space"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("blocks\n got %+v\nwant %+v", got, want)
	}
}
