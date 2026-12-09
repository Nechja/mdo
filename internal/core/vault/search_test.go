package vault

import (
	"context"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/memfs"
)

func searchPaths(v *Vault, q string) []string {
	var out []string
	for _, r := range v.Search(q, SearchOptions{}) {
		out = append(out, r.Path)
	}
	return out
}

func TestSearchFiltersAndRanking(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Gardening.md":        "---\ntags: [hobby]\n---\nI like plants.\n",
		"notes/heading.md":    "# Misc\n## Gardening tips\nwater them\n",
		"notes/body-many.md":  "gardening gardening gardening\nmore gardening\n#hobby/outdoor",
		"notes/body-once.md":  "a line about Gardening and Tomato Plants\n#work",
		"notes/unrelated.md":  "nothing here, tomato\nplants on another line",
		"notes/GARDENING2.md": "",
		"journal/phrase.md":   "tomato\nplants; and the tomato plants grow. ÉCOLE Été",
	})
	cases := []struct {
		name, q string
		want    []string
	}{
		{"title > file name > heading > many body hits > one body hit", "gardening",
			[]string{"Gardening.md", "notes/GARDENING2.md", "notes/heading.md", "notes/body-many.md", "notes/body-once.md"}},
		{"multi-term AND, any order, different lines", "plants TOMATO",
			[]string{"journal/phrase.md", "notes/body-once.md", "notes/unrelated.md"}},
		{"quoted phrase must be contiguous on one line", `"tomato plants"`,
			[]string{"journal/phrase.md", "notes/body-once.md"}},
		{"phrase and term", `"tomato plants" gardening`, []string{"notes/body-once.md"}},
		{"term may be satisfied by the title alone", "gardening like", []string{"Gardening.md"}},
		{"tag filter includes nested tags and front matter", "tag:#hobby", []string{"Gardening.md", "notes/body-many.md"}},
		{"tag filter without hash, nested", "tag:hobby/outdoor gardening", []string{"notes/body-many.md"}},
		{"path filter", "path:journal tomato", []string{"journal/phrase.md"}},
		{"path filter is case-insensitive substring", "path:NOTES/BODY gardening", []string{"notes/body-many.md", "notes/body-once.md"}},
		{"filters combine", "path:notes tag:work", []string{"notes/body-once.md"}},
		{"unicode case folding", "école été", []string{"journal/phrase.md"}},
		{"no match", "gardening zebra", nil},
		{"empty", "   ", nil},
		{"unterminated quote", `"tomato plants`, []string{"journal/phrase.md", "notes/body-once.md"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := searchPaths(v, tc.q); !slices.Equal(got, tc.want) {
				t.Errorf("Search(%q)\n got %v\nwant %v", tc.q, got, tc.want)
			}
		})
	}
}

func TestSearchHitsCarryExactRanges(t *testing.T) {
	v, _ := build(t, map[string]string{
		"n.md": "# Über Plan\r\nfirst plan, second PLAN\r\n\r\n日本語の plan と über\r\nplanplan\r\n",
	})
	res := v.Search("plan über", SearchOptions{})
	if len(res) != 1 {
		t.Fatalf("results: %+v", res)
	}
	r := res[0]
	var got []string
	for _, h := range r.Hits {
		var parts []string
		for _, s := range h.Ranges {
			parts = append(parts, h.Text[s.Start:s.End])
		}
		got = append(got, fmt.Sprintf("%d heading=%v %q", h.Line, h.Heading, parts))
	}
	want := []string{
		`0 heading=true ["Über" "Plan"]`,
		`3 heading=false ["plan" "über"]`,
		`1 heading=false ["plan" "PLAN"]`,
		`4 heading=false ["planplan"]`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("hits\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	if strings.ContainsAny(r.Hits[1].Text, "\r\n") {
		t.Errorf("hit text keeps line terminator: %q", r.Hits[1].Text)
	}
	var title []string
	for _, s := range r.TitleRanges {
		title = append(title, r.Title[s.Start:s.End])
	}
	if !slices.Equal(title, []string{"Über", "Plan"}) {
		t.Errorf("title ranges: %q", title)
	}

	capped := v.Search("plan", SearchOptions{MaxHitsPerNote: 2})[0]
	if len(capped.Hits) != 2 || capped.TotalHits != 4 || capped.Hits[1].Line != 1 {
		t.Errorf("hit cap: %d hits, total %d", len(capped.Hits), capped.TotalHits)
	}
}

func TestSearchTieBreaksByRecencyThenPath(t *testing.T) {
	v, _ := build(t, map[string]string{"b.md": "word", "a.md": "word", "c.md": "word"})
	for _, p := range []string{"a.md", "b.md", "c.md"} {
		v.SetModTime(p, time.Unix(100, 0))
	}
	v.SetModTime("b.md", time.Unix(200, 0))
	if got := searchPaths(v, "word"); !slices.Equal(got, []string{"b.md", "a.md", "c.md"}) {
		t.Errorf("got %v", got)
	}
	if got := v.Search("word", SearchOptions{Limit: 2}); len(got) != 2 {
		t.Errorf("limit: %d results", len(got))
	}
}

var benchWords = strings.Fields(`time person year way day thing man world life hand part child eye woman place work week case point government company number group problem fact project meeting notes plan review draft summary idea research budget design roadmap weekly retro interview spec proposal garden kitchen recipe travel music reading writing coding golang terminal editor markdown vault link graph`)

func synthVault(n int) map[string]string {
	rng := rand.New(rand.NewSource(7))
	word := func() string { return benchWords[rng.Intn(len(benchWords))] }
	name := func(i int) string {
		return fmt.Sprintf("%s %s %d", benchWords[i%len(benchWords)], benchWords[(i/7)%len(benchWords)], i)
	}
	dir := func(i int) string { return fmt.Sprintf("area%d/topic%d", i%12, i%97) }
	files := make(map[string]string, n)
	for i := range n {
		var b strings.Builder
		fmt.Fprintf(&b, "---\ntitle: %s\naliases: [alias%d]\ntags: [%s, area/%s]\n---\n# %s\n\n", name(i), i, word(), word(), name(i))
		for p := range 6 {
			if p%2 == 1 {
				fmt.Fprintf(&b, "## %s %s\n\n", word(), word())
			}
			for range 30 {
				b.WriteString(word())
				b.WriteByte(' ')
			}
			j := rng.Intn(n)
			fmt.Fprintf(&b, "[[%s]] #%s ", name(j), word())
			if p%3 == 0 {
				k := rng.Intn(n)
				fmt.Fprintf(&b, "[md](/%s/%s.md) ", dir(k), strings.ReplaceAll(name(k), " ", "%20"))
			}
			b.WriteString("\n\n")
		}
		files[dir(i)+"/"+name(i)+".md"] = b.String()
	}
	return files
}

func BenchmarkScan5k(b *testing.B) {
	fsys := memfs.FromMap(synthVault(5000))
	b.ReportAllocs()
	for b.Loop() {
		v := New(fsys, "")
		if err := v.Scan(context.Background()); err != nil {
			b.Fatal(err)
		}
	}
}

func benchVault(b *testing.B) (*Vault, []string) {
	files := synthVault(5000)
	v, _ := build(b, files)
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return v, paths
}

func BenchmarkSearch5k(b *testing.B) {
	v, _ := benchVault(b)
	for _, q := range []string{"markdown", "garden recipe travel", `"meeting notes"`, "tag:area/golang editor", "path:area3 vault", "zzzz"} {
		b.Run(q, func(b *testing.B) {
			var n int
			for b.Loop() {
				n = len(v.Search(q, SearchOptions{}))
			}
			b.ReportMetric(float64(n), "results")
		})
	}
}

func BenchmarkUpdate5k(b *testing.B) {
	v, paths := benchVault(b)
	text, _ := v.Text(paths[100])
	b.Run("content edit", func(b *testing.B) {
		i := 0
		for b.Loop() {
			i++
			v.Update(paths[100], text+fmt.Sprint(i))
		}
	})
	b.Run("alias edit (relinks everything)", func(b *testing.B) {
		i := 0
		for b.Loop() {
			i++
			v.Update(paths[100], strings.Replace(text, "aliases: [", fmt.Sprintf("aliases: [x%d, ", i), 1))
		}
	})
}

func BenchmarkQueries5k(b *testing.B) {
	v, paths := benchVault(b)
	b.Run("Backlinks", func(b *testing.B) {
		i := 0
		for b.Loop() {
			i++
			v.Backlinks(paths[i%len(paths)])
		}
	})
	b.Run("FindNotes", func(b *testing.B) {
		for b.Loop() {
			v.FindNotes("mtg nts", 50)
		}
	})
	b.Run("Tags", func(b *testing.B) {
		for b.Loop() {
			v.Tags()
		}
	})
	b.Run("UnlinkedMentions", func(b *testing.B) {
		i := 0
		for b.Loop() {
			i++
			v.UnlinkedMentions(paths[i%len(paths)])
		}
	})
	b.Run("RenameNote", func(b *testing.B) {
		i := 0
		for b.Loop() {
			i++
			v.RenameNote(paths[i%len(paths)], "moved/Renamed Note.md")
		}
	})
}
