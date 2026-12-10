package history

import (
	"strings"
	"testing"
)

func TestUJRemovesMuchSpotsReplacedParagraphsNotTypos(t *testing.T) {
	draft := []byte("# Essay\n\n" + strings.Repeat("The first draft paragraph keeps going. ", 3) + "\n")
	cases := []struct {
		name   string
		before []byte
		after  []byte
		want   bool
	}{
		{"select all and type", draft, []byte("oops\n"), true},
		{"same length rewrite", []byte(strings.Repeat("a", 300)), []byte(strings.Repeat("b", 300)), true},
		{"a third of a short note", []byte("Shopping list: eggs, milk, flour, butter.\n"), []byte("Shopping list: eggs.\n"), true},
		{"typo fix", draft, []byte(strings.Replace(string(draft), "keeps", "keep", 1)), false},
		{"appending", draft, append(append([]byte{}, draft...), "More words.\n"...), false},
		{"tiny note backspace", []byte("river\n"), []byte("rive\n"), false},
	}
	for _, c := range cases {
		if got := RemovesMuch(c.before, c.after); got != c.want {
			t.Errorf("%s: RemovesMuch = %v, want %v (removed %d)", c.name, got, c.want, Removed(c.before, c.after))
		}
	}
}

func TestUJCoalesceNeverReplacesAcrossASealOrABigCut(t *testing.T) {
	never := func() bool { return false }
	always := func() bool { return true }
	if Coalesce(Replace, false, never) != Replace {
		t.Fatal("plain quick saves stopped coalescing")
	}
	if Coalesce(Replace, true, never) != Add {
		t.Fatal("a save replaced the version from before a reload")
	}
	if Coalesce(Replace, false, always) != Add {
		t.Fatal("a save that cut most of the text replaced the earlier one")
	}
	if Coalesce(Skip, true, always) != Skip || Coalesce(Add, false, always) != Add {
		t.Fatal("Coalesce changed a decision that was not a replace")
	}
}
