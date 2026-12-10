package fuzzy

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func order(pattern string, items ...string) []string {
	var out []string
	for _, r := range Rank(pattern, items) {
		out = append(out, r.Text)
	}
	return out
}

func TestRankingExpectations(t *testing.T) {

	cases := []struct {
		name, pattern string
		want          []string
	}{
		{"word starts beat scattered letters", "mtg", []string{"meeting-notes.md", "something.md"}},
		{"basename beats directory", "notes", []string{"work/notes.md", "notes/todo.md"}},
		{"basename beats deeper directory match", "plan", []string{"archive/2021/plan.md", "plan/archive/2021.md"}},
		{"prefix beats infix", "read", []string{"readme.md", "thread.md"}},
		{"consecutive beats gapped", "note", []string{"my note.md", "no time.md"}},
		{"camelCase humps", "fb", []string{"FooBar.md", "afbx.md"}},
		{"shorter wins on equal score", "todo", []string{"todo.md", "todo-archive.md"}},
		{"path separators are word starts", "pm", []string{"projects/mdo.md", "spam.md"}},
		{"exact case preferred by smart case filter", "README", []string{"README.md"}},
		{"multi term any order", "notes meet", []string{"meeting-notes.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := slices.Clone(tc.want)
			slices.Reverse(in)
			if got := order(tc.pattern, in...); !slices.Equal(got, tc.want) {
				t.Errorf("Rank(%q) = %v, want %v", tc.pattern, got, tc.want)
			}
		})
	}
}

func TestMatchFiltering(t *testing.T) {
	cases := []struct {
		pattern, cand string
		ok            bool
	}{
		{"abc", "a-b-c", true},
		{"abc", "acb", false},
		{"readme", "README.md", true},
		{"README", "readme.md", false},
		{"Readme", "Readme.md", true},
		{"foo bar", "bar/foo.md", true},
		{"foo baz", "bar/foo.md", false},
		{"über", "ÜBER-uns.md", true},
		{"Über", "über-uns.md", false},
		{"日本", "メモ/日本語.md", true},
		{"straße", "STRASSE", false},
		{"k", "K", true},
		{"", "anything", true},
		{"a/b", "a/b.md", true},
		{"dir/note", "dir/sub/note.md", true},
	}
	for _, tc := range cases {
		if _, _, ok := Match(tc.pattern, tc.cand); ok != tc.ok {
			t.Errorf("Match(%q, %q) ok = %v, want %v", tc.pattern, tc.cand, ok, tc.ok)
		}
	}
}

func highlight(s string, pos []int) string {
	var b strings.Builder
	for i, r := range s {
		if slices.Contains(pos, i) {
			fmt.Fprintf(&b, "[%c]", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func TestPositions(t *testing.T) {
	cases := []struct{ pattern, cand, want string }{
		{"mtg", "meeting-notes.md", "[m]ee[t]in[g]-notes.md"},

		{"fb", "afb/foo-bar.md", "afb/[f]oo-[b]ar.md"},
		{"notes", "notes/my-notes.md", "notes/my-[n][o][t][e][s].md"},
		{"n/n", "notes/my-notes.md", "[n]otes[/]my-[n]otes.md"},

		{"語メ", "日本語のメモ.md", "日本[語]の[メ]モ.md"},
		{"uns", "Über-uns.md", "Über-[u][n][s].md"},
		{"ü", "aÜb", "a[Ü]b"},

		{"bar foo", "foo-bar", "[f][o][o]-[b][a][r]"},

		{"ab abc", "abc", "[a][b][c]"},
	}
	for _, tc := range cases {
		_, pos, ok := Match(tc.pattern, tc.cand)
		if !ok {
			t.Errorf("Match(%q, %q) did not match", tc.pattern, tc.cand)
			continue
		}
		if !slices.IsSorted(pos) {
			t.Errorf("Match(%q, %q) positions not sorted: %v", tc.pattern, tc.cand, pos)
		}
		if got := highlight(tc.cand, pos); got != tc.want {
			t.Errorf("Match(%q, %q) = %s, want %s", tc.pattern, tc.cand, got, tc.want)
		}
	}
}

func TestScoreAndPositionsConsistentOnRandomInput(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	alphabet := []rune("abcABC/-_ .éÜ日")
	randStr := func(n int) string {
		r := make([]rune, n)
		for i := range r {
			r[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return string(r)
	}
	for range 20000 {
		pat := strings.TrimSpace(randStr(1 + rng.Intn(4)))
		cand := randStr(rng.Intn(30))
		p := Compile(pat)
		s1, ok1 := p.Score(cand)
		s2, pos, ok2 := p.Match(cand)
		if ok1 != ok2 || s1 != s2 {
			t.Fatalf("Score/Match disagree for %q in %q: (%d,%v) vs (%d,%v)", pat, cand, s1, ok1, s2, ok2)
		}
		if !ok2 || len(strings.Fields(pat)) != 1 {
			continue
		}
		term := p.terms[0]
		if len(pos) != len(term.runes) {
			t.Fatalf("%q in %q: %d positions for %d runes", pat, cand, len(pos), len(term.runes))
		}
		for i, off := range pos {
			r := FoldRune([]rune(cand[off:])[0])
			want := term.runes[i]
			if r != want && (term.caseSens || []rune(strings.ToLower(string(r)))[0] != want) {
				t.Fatalf("%q in %q: position %d (byte %d) is %q, want %q", pat, cand, i, off, r, want)
			}
		}
	}
}

func TestRankStableAndLimited(t *testing.T) {
	items := []string{"b.md", "a.md", "x", "c.md", "a.md"}
	got := Rank("md", items)
	var idx []int
	for _, r := range got {
		idx = append(idx, r.Index)
	}
	if !slices.Equal(idx, []int{0, 1, 3, 4}) {
		t.Errorf("equal scores must keep input order, got indexes %v", idx)
	}
	top := RankN("md", items, 2)
	if len(top) != 2 || top[0].Index != 0 || top[1].Index != 1 || top[0].Positions == nil {
		t.Errorf("RankN limit: %+v", top)
	}
	if all := Rank("  ", items); len(all) != len(items) || all[2].Text != "x" {
		t.Errorf("empty pattern should return everything in order: %+v", all)
	}
}

func TestParallelRankMatchesSequential(t *testing.T) {
	items := corpus(3 * parallelThreshold)
	p := Compile("proj note")
	var want []int
	for i, it := range items {
		if _, ok := p.Score(it); ok {
			want = append(want, i)
		}
	}
	got := Rank("proj note", items)
	var gotIdx []int
	for i, r := range got {
		gotIdx = append(gotIdx, r.Index)
		if i > 0 && got[i-1].Score < r.Score {
			t.Fatalf("results not sorted by score at %d", i)
		}
	}
	slices.Sort(gotIdx)
	if !slices.Equal(gotIdx, want) {
		t.Errorf("parallel rank returned %d items, sequential scan %d", len(gotIdx), len(want))
	}
}

func corpus(n int) []string {
	rng := rand.New(rand.NewSource(42))
	dirs := []string{"projects", "notes", "journal/2024", "journal/2025", "archive/old-stuff", "people", "reading/books", "work/meetings", "ideas", "área/日本"}
	words := []string{"meeting", "notes", "plan", "review", "draft", "summary", "todo", "idea", "research", "budget", "design", "roadmap", "weekly", "retro", "interview", "spec", "proposal", "log"}
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("%s/%s-%s-%d.md", dirs[rng.Intn(len(dirs))], words[rng.Intn(len(words))], words[rng.Intn(len(words))], rng.Intn(1000))
	}
	return items
}

func BenchmarkRank50k(b *testing.B) {
	items := corpus(50000)
	for _, pat := range []string{"m", "mtg", "meetnotes", "plan rev", "zzqx"} {
		b.Run(pat, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				RankN(pat, items, 50)
			}
		})
	}
}

func BenchmarkScore50kSingleThread(b *testing.B) {
	items := corpus(50000)
	p := Compile("mtgnot")
	b.ReportAllocs()
	for b.Loop() {
		for _, it := range items {
			p.Score(it)
		}
	}
}

func TestRankNEqualsPrefixOfRank(t *testing.T) {
	items := corpus(3 * parallelThreshold)
	for _, pat := range []string{"m", "plan", "no re"} {
		full := Rank(pat, items)
		top := RankN(pat, items, 25)
		if len(top) != 25 {
			t.Fatalf("%q: got %d results", pat, len(top))
		}
		for i := range top {
			if top[i].Index != full[i].Index {
				t.Fatalf("%q: result %d differs: limited %v, full %v", pat, i, top[i], full[i])
			}
		}
	}
}
