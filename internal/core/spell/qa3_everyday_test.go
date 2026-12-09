package spell

import "testing"

func TestEverydayNoteWordsAreKnownInEveryLanguage(t *testing.T) {
	for _, lang := range Languages() {
		c := newChecker(t, lang)
		c.SetOptions(Options{})
		for _, word := range []string{"ok", "Ok", "OK", "todo", "TODO", "Todos", "repo", "config", "roadmap", "Roadmap", "onboarding", "journaling", "backlinks", "standup", "checkbox", "fyi", "btw", "asap", "url", "json"} {
			if !c.Check(word) {
				t.Errorf("%s: %q is flagged, but people write it in notes every day", lang, word)
			}
		}
		for _, word := range []string{"oK", "tODO", "teh", "recieve", "wrok"} {
			if c.Check(word) {
				t.Errorf("%s: %q is accepted, but it is a misspelling", lang, word)
			}
		}
		if got := c.Suggest("todoo", 3); len(got) == 0 || got[0] != "todo" {
			t.Errorf("%s: suggestions for todoo = %v, want todo first", lang, got)
		}
	}
}
