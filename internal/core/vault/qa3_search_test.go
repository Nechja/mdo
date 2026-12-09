package vault

import "testing"

func TestSearchPutsTheTypedPhraseFirst(t *testing.T) {
	v, _ := build(t, map[string]string{
		"scattered.md": "---\ntitle: rust about\n---\n# Rust\n\nParagraph one.\n\nAbout 2 things in rust.\n",
		"exact.md":     "---\ntitle: notes\ntags: [rust]\n---\n# Rust notes\n\nParagraph 1 about rust.\n\nParagraph 2 about rust and more.\n",
	})
	res := v.Search("Paragraph 2 about rust", SearchOptions{})
	if len(res) != 2 || res[0].Path != "exact.md" {
		t.Fatalf("the note with the phrase is not first: %+v", res)
	}
	if got := res[0].Hits[0].Text; got != "Paragraph 2 about rust and more." {
		t.Fatalf("first hit = %q, want the line with the whole phrase", got)
	}
	if got := res[0].Hits[1].Text; got != "Paragraph 1 about rust." {
		t.Fatalf("second hit = %q, want the line with the most terms", got)
	}
}
