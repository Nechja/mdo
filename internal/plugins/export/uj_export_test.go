package export

import "testing"

func TestUJPageBreakSurvivesBetweenLists(t *testing.T) {
	doc := Parse([]string{"- a", "", pageBreak, "", "- b"}, Options{})
	kinds := make([]nodeKind, len(doc.blocks))
	for i, b := range doc.blocks {
		kinds[i] = b.kind
	}
	if len(kinds) != 3 || kinds[0] != nodeList || kinds[1] != nodePageBreak || kinds[2] != nodeList {
		t.Fatalf("blocks %v, want list, page break, list", kinds)
	}
}

func TestUJPageBreakEndsAParagraph(t *testing.T) {
	doc := Parse([]string{"one", pageBreak, "two"}, Options{})
	if len(doc.blocks) != 3 || doc.blocks[1].kind != nodePageBreak {
		t.Fatalf("got %d blocks", len(doc.blocks))
	}
}

func TestUJKeepBreaksTurnsSoftBreaksIntoLineBreaks(t *testing.T) {
	doc := Parse([]string{"Bill to:", "Acme Corp"}, Options{KeepBreaks: true})
	if got, want := RenderFragment(doc), "<p>Bill to:<br>\nAcme Corp</p>\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got, want := RenderText(doc, 80), "Bill to:\nAcme Corp\n"; got != want {
		t.Fatalf("text %q, want %q", got, want)
	}
}

func TestUJEmbeddedDestinationsAreRebasedToTheTopNote(t *testing.T) {
	cases := map[string]string{
		"![fig](fig.png) and [next](Two.md#top)": "![fig](chapters/fig.png) and [next](chapters/Two.md#top)",
		"[web](https://example.com) [here](#x)":  "[web](https://example.com) [here](#x)",
		"![s](<my pic.png>)":                     "![s](<chapters/my pic.png>)",
		"[up](../Roadmap.md)":                    "[up](Roadmap.md)",
	}
	for in, want := range cases {
		if got := rebaseDestinations(in, "chapters"); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
	if got := rebaseDestinations("![a](b.png)", "."); got != "![a](b.png)" {
		t.Errorf("same folder changed: %q", got)
	}
}
