package vault

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func TestFoldSearchMatchesSearchingAFoldedCopy(t *testing.T) {
	alphabet := []string{"a", "B", "n", "N", "z", "Z", " ", "4", "é", "É", "ß", "K", "K", "İ", "ǅ", "\xff", "\xc3", "-", "Ω", "ω"}
	rng := rand.New(rand.NewPCG(1, 2))
	word := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(alphabet[rng.IntN(len(alphabet))])
		}
		return b.String()
	}
	for range 20000 {
		s := word(rng.IntN(40))
		needle := fold(word(1 + rng.IntN(4)))
		if rng.IntN(3) == 0 && len(s) > 2 {
			a := rng.IntN(len(s))
			needle = fold(s[a:min(len(s), a+1+rng.IntN(6))])
		}
		lower := fold(s)
		if got, want := foldIndex(s, needle), strings.Index(lower, needle); got != want {
			t.Fatalf("foldIndex(%q, %q) = %d, want %d", s, needle, got, want)
		}
		if got, want := foldCount(s, needle), strings.Count(lower, needle); got != want {
			t.Fatalf("foldCount(%q, %q) = %d, want %d", s, needle, got, want)
		}
	}
}

func TestCompactLinksRebuildExactlyWhatAFullParseGives(t *testing.T) {
	notes := map[string]string{
		"a.md": "---\ntitle: A\naliases: [x]\n---\n# Head [[b]]\n\nSee [[b#Sec|label]] and ![[img.png]] and [md](c.md \"t\").\r\nRef [text][r1] and [r2][] plus [[b^blk]].\n\n```\n[[not a link]]\n```\n<!-- [[hidden]]\n-->[[after]] `[[code]]` [[c]]\nSetext [[b]]\n------\n\n[r1]: b.md\n[r2]: <c.md> \"title\"\n[[a]] https://example.com [ext](https://example.com)",
		"b.md": "\ufeff[[a]] at the start\n# Sec\ntext ^blk\n> quote [[c|C]] \\[[x]] [[ spaced ]]",
		"c.md": "- [ ] task [[a]]\n    indented [[b]]\n\t[[a#Head]]",
	}
	v, _ := build(t, notes)
	for p := range notes {
		n := v.notes[p]
		full := n.fullLinks()
		if len(full) != len(n.links) {
			t.Fatalf("%s: %d compact links, %d parsed", p, len(n.links), len(full))
		}
		for i := range full {
			if got := n.linkAt(i); got != full[i] {
				t.Errorf("%s link %d: rebuilt %+v\nparsed %+v", p, i, got, full[i])
			}
		}
	}
}
