package vault

import (
	"context"
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/mdlink"
)

func build(t testing.TB, files map[string]string) (*Vault, *memfs.FS) {
	t.Helper()
	fsys := memfs.FromMap(files)
	v := New(fsys, "")
	if err := v.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}

	for _, n := range v.Notes() {
		v.SetModTime(n.Path, time.Time{})
	}
	return v, fsys
}

func TestResolutionSemantics(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Home.md":                    "",
		"Unique.md":                  "",
		"projects/Plan.md":           "",
		"projects/alpha/Plan.md":     "",
		"projects/alpha/Notes.md":    "",
		"projects/beta/Notes.md":     "",
		"archive/x/Notes.md":         "",
		"archive/Deep Thought.md":    "---\naliases: [DT, Forty Two]\n---\n",
		"people/Ada.md":              "---\nalias: Countess\n---\n",
		"people/Countess.md":         "",
		"journal/2024/Day.md":        "",
		"journal/2025/Day.md":        "",
		"ünïcode/Ärger.md":           "",
		"v1.2 release.md":            "",
		"assets/diagram.png.md":      "",
		"projects/alpha/sub/Leaf.md": "",
	})
	cases := []struct {
		name, from, link, want string
	}{
		{"by basename", "Home.md", "[[Unique]]", "Unique.md"},
		{"case-insensitive", "Home.md", "[[uNiQuE]]", "Unique.md"},
		{"explicit extension", "Home.md", "[[Unique.md]]", "Unique.md"},
		{"unicode case folding", "Home.md", "[[ärger]]", "ünïcode/Ärger.md"},
		{"dots in names are not extensions", "Home.md", "[[v1.2 release]]", "v1.2 release.md"},
		{"basename found in any folder", "Home.md", "[[Leaf]]", "projects/alpha/sub/Leaf.md"},
		{"full path", "Home.md", "[[projects/alpha/Plan]]", "projects/alpha/Plan.md"},
		{"full path, case-insensitive", "Home.md", "[[Projects/ALPHA/plan]]", "projects/alpha/Plan.md"},
		{"partial path suffix", "Home.md", "[[alpha/Plan]]", "projects/alpha/Plan.md"},
		{"partial path must align on segments", "Home.md", "[[pha/Plan]]", ""},
		{"leading slash is the vault root", "projects/alpha/Notes.md", "[[/Home]]", "Home.md"},

		{"ambiguous: shortest path wins", "Home.md", "[[Plan]]", "projects/Plan.md"},
		{"ambiguous: shortest path wins even from the deeper folder", "projects/alpha/Notes.md", "[[Plan]]", "projects/Plan.md"},
		{"same depth: nearest folder wins", "projects/alpha/Plan.md", "[[Notes]]", "projects/alpha/Notes.md"},
		{"same depth: nearest folder wins (sibling tree)", "projects/beta/Notes.md", "[[Notes]]", "projects/beta/Notes.md"},
		{"same depth: nearest by common ancestor", "archive/Deep Thought.md", "[[Notes]]", "archive/x/Notes.md"},
		{"same depth and distance: alphabetical", "Home.md", "[[Notes]]", "archive/x/Notes.md"},
		{"same depth and distance: alphabetical (2)", "Home.md", "[[Day]]", "journal/2024/Day.md"},
		{"proximity picks the sibling year", "journal/2025/Day.md", "[[Day]]", "journal/2025/Day.md"},

		{"alias", "Home.md", "[[DT]]", "archive/Deep Thought.md"},
		{"alias, case-insensitive, with spaces", "Home.md", "[[forty two]]", "archive/Deep Thought.md"},
		{"a real file name beats an alias", "Home.md", "[[Countess]]", "people/Countess.md"},
		{"unknown", "Home.md", "[[Nope]]", ""},
		{"image embeds are not notes", "Home.md", "![[diagram.png]]", ""},

		{"markdown: relative to the linking note", "projects/alpha/Notes.md", "[p](Plan.md)", "projects/alpha/Plan.md"},
		{"markdown: dot-dot", "projects/alpha/Notes.md", "[p](../Plan.md)", "projects/Plan.md"},
		{"markdown: dot-slash and subfolder", "projects/alpha/Notes.md", "[p](./sub/Leaf.md)", "projects/alpha/sub/Leaf.md"},
		{"markdown: url-encoded", "Home.md", "[d](archive/Deep%20Thought.md)", "archive/Deep Thought.md"},
		{"markdown: angle brackets", "Home.md", "[d](<archive/Deep Thought.md>)", "archive/Deep Thought.md"},
		{"markdown: no extension", "Home.md", "[d](projects/Plan)", "projects/Plan.md"},
		{"markdown: root-absolute", "projects/alpha/Notes.md", "[h](/Home.md)", "Home.md"},
		{"markdown: escaping the vault resolves nothing", "Home.md", "[h](../../Nope.md)", ""},
		{"markdown: falls back to vault-wide name lookup", "journal/2024/Day.md", "[l](Leaf.md)", "projects/alpha/sub/Leaf.md"},
		{"markdown: external", "Home.md", "[x](https://example.com/Unique.md)", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := mdlink.Parse(tc.link).Links[0]
			r := v.ResolveLink(tc.from, l)
			if r.Path != tc.want || r.Resolved != (tc.want != "") {
				t.Errorf("%s in %s -> %q (resolved=%v), want %q", tc.link, tc.from, r.Path, r.Resolved, tc.want)
			}
		})
	}
}

func TestAnchorsResolveToLines(t *testing.T) {
	v, _ := build(t, map[string]string{
		"A.md": "---\ntitle: A\n---\n# Top\n\n## Section One\ntext ^para1\n\n## section-one\n\n## Über Cool!\n- item ^li-2  \nnot^para1\n",
		"B.md": "",
	})
	cases := []struct {
		link    string
		line    int
		missing bool
	}{
		{"[[A]]", 0, false},
		{"[[A#Section One]]", 5, false},
		{"[[A#section one]]", 5, false},
		{"[[A#section-one]]", 8, false},
		{"[[A#Top#Section One]]", 5, false},
		{"[[A#über cool!]]", 10, false},
		{"[x](A.md#über-cool)", 10, false},
		{"[x](A.md#Section%20One)", 5, false},
		{"[[A#^para1]]", 6, false},
		{"[[A#^li-2]]", 11, false},
		{"[[A#^nope]]", 0, true},
		{"[[A#Missing]]", 0, true},
	}
	for _, tc := range cases {
		r := v.ResolveLink("B.md", mdlink.Parse(tc.link).Links[0])
		if !r.Resolved || r.Path != "A.md" || r.Line != tc.line || r.AnchorMissing != tc.missing {
			t.Errorf("%s -> %+v, want line %d missing=%v", tc.link, r, tc.line, tc.missing)
		}
	}

	v.Update("B.md", "# One\n\n## Two\n[[#Two]]")
	out := v.Outgoing("B.md")
	if len(out) != 1 || out[0].Target.Path != "B.md" || out[0].Target.Line != 2 {
		t.Errorf("same-note link: %+v", out)
	}
	if bl := v.Backlinks("B.md"); len(bl) != 0 {
		t.Errorf("a note's link to itself must not be a backlink: %+v", bl)
	}
}

func backlinkSummary(bl []Backlink) []string {
	var out []string
	for _, b := range bl {
		out = append(out, fmt.Sprintf("%s:%d %s", b.Source, b.Line, b.Context[b.Start:b.End]))
	}
	return out
}

func TestBacklinksFollowUpdatesRemovalsAndRenames(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Target.md": "# Target",
		"a.md":      "intro\nsee [[Target]] and [[target|again]]\n```\n[[Target]]\n```",
		"dir/b.md":  "日本語 [t](../Target.md#target) `[[Target]]`",
		"c.md":      "[[Other]]",
	})
	check := func(step string, path string, want ...string) {
		t.Helper()
		if got := backlinkSummary(v.Backlinks(path)); !slices.Equal(got, want) {
			t.Errorf("%s: backlinks(%s)\n got %q\nwant %q", step, path, got, want)
		}
	}
	check("initial", "Target.md", "a.md:1 [[Target]]", "a.md:1 [[target|again]]", "dir/b.md:0 [t](../Target.md#target)")
	if bl := v.Backlinks("Target.md"); bl[0].Context != "see [[Target]] and [[target|again]]" || bl[0].SourceTitle != "a" {
		t.Errorf("context/title: %+v", bl[0])
	}

	v.Update("a.md", "now only [[Other]]")
	v.Update("c.md", "[[Other]]\n\n![[Target#Target]]")
	check("after update", "Target.md", "c.md:2 ![[Target#Target]]", "dir/b.md:0 [t](../Target.md#target)")
	check("after update", "Other.md")

	if un := v.UnresolvedLinks(); len(un) != 1 || un[0].Target != "Other" || len(un[0].Refs) != 2 || un[0].CreatePath != "Other.md" {
		t.Errorf("unresolved before create: %+v", un)
	}
	v.Update("Other.md", "")
	check("after create", "Other.md", "a.md:0 [[Other]]", "c.md:0 [[Other]]")
	if un := v.UnresolvedLinks(); len(un) != 0 {
		t.Errorf("unresolved after create: %+v", un)
	}

	v.Update("a.md", "[[The Goal]]")
	v.Update("Target.md", "---\naliases: The Goal\n---\n# Target")
	check("after alias added", "Target.md", "a.md:0 [[The Goal]]", "c.md:2 ![[Target#Target]]", "dir/b.md:0 [t](../Target.md#target)")

	if !v.Rename("Target.md", "dir/Renamed.md") {
		t.Fatal("Rename reported the note missing")
	}
	check("after rename", "dir/Renamed.md", "a.md:0 [[The Goal]]")
	check("after rename", "Target.md")
	if n, ok := v.Note("dir/Renamed.md"); !ok || n.Title != "Target" {
		t.Errorf("renamed note: %+v %v", n, ok)
	}

	v.Remove("dir/Renamed.md")
	check("after remove", "dir/Renamed.md")

	var targets []string
	for _, u := range v.UnresolvedLinks() {
		targets = append(targets, fmt.Sprintf("%s x%d -> %s", u.Target, len(u.Refs), u.CreatePath))
	}
	if want := []string{"Target x2 -> Target.md", "The Goal x1 -> The Goal.md"}; !slices.Equal(targets, want) {
		t.Errorf("unresolved after remove: %q", targets)
	}
}

func TestRemovingAShadowingNoteReResolvesLinks(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Plan.md":     "",
		"old/Plan.md": "",
		"a.md":        "[[Plan]]",
	})
	if got := backlinkSummary(v.Backlinks("Plan.md")); len(got) != 1 {
		t.Fatalf("setup: %v", got)
	}
	v.Remove("Plan.md")
	if got := backlinkSummary(v.Backlinks("old/Plan.md")); !slices.Equal(got, []string{"a.md:0 [[Plan]]"}) {
		t.Errorf("link did not fall back to the remaining note: %v", got)
	}
}

func TestOutgoingClassifiesLinks(t *testing.T) {
	v, _ := build(t, map[string]string{
		"a.md": "[[b]] [[missing/New Note]] ![[pic.png]] [m](sub/new.md) <https://x.y> [e](https://x.y) [[#nope]]",
		"b.md": "",
	})
	var got []string
	for _, o := range v.Outgoing("a.md") {
		r := o.Target
		got = append(got, fmt.Sprintf("%s resolved=%v asset=%v create=%q missing=%v", o.Link.Target, r.Resolved, r.Asset, r.CreatePath, r.AnchorMissing))
	}
	want := []string{
		`b resolved=true asset=false create="" missing=false`,
		`missing/New Note resolved=false asset=false create="missing/New Note.md" missing=false`,
		`pic.png resolved=false asset=true create="" missing=false`,
		`sub/new.md resolved=false asset=false create="sub/new.md" missing=false`,
		`https://x.y resolved=false asset=false create="" missing=false`,
		`https://x.y resolved=false asset=false create="" missing=false`,
		` resolved=true asset=false create="" missing=true`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	r := v.ResolveLink("deep/dir/n.md", mdlink.Parse("[x](../new.md)").Links[0])
	if r.CreatePath != "deep/new.md" {
		t.Errorf("CreatePath = %q", r.CreatePath)
	}
}

func TestTags(t *testing.T) {
	v, _ := build(t, map[string]string{
		"a.md": "---\ntags: [Project, area/work]\n---\n#project #todo `#code`",
		"b.md": "#project/alpha #TODO\n```\n#fenced\n```",
		"c.md": "# Heading\n#todo #todo",
	})
	if got, want := v.Tags(), []TagCount{{"todo", 3}, {"Project", 2}, {"area/work", 1}, {"project/alpha", 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Tags() = %v, want %v", got, want)
	}
	paths := func(ns []NoteInfo) []string {
		var out []string
		for _, n := range ns {
			out = append(out, n.Path)
		}
		return out
	}
	if got := paths(v.NotesWithTag("#PROJECT")); !slices.Equal(got, []string{"a.md", "b.md"}) {
		t.Errorf("nested tags should match their parent: %v", got)
	}
	if got := paths(v.NotesWithTag("proj")); got != nil {
		t.Errorf("tag prefix that is not a parent matched: %v", got)
	}
	if got := paths(v.NotesWithTag("area/work")); !slices.Equal(got, []string{"a.md"}) {
		t.Errorf("area/work: %v", got)
	}
}

func TestLocalGraphAndOrphans(t *testing.T) {

	v, _ := build(t, map[string]string{
		"hub.md":  "[[a]] [[a]] [[ghost]]",
		"a.md":    "[[hub]] [[b]]",
		"b.md":    "[[c]]",
		"c.md":    "[[d]]",
		"d.md":    "",
		"e.md":    "[[hub]]",
		"lone.md": "",
		"self.md": "[[self]]",
	})
	nodes := func(g Graph) []string {
		var out []string
		for _, n := range g.Nodes {
			out = append(out, fmt.Sprintf("%s@%d", strings.TrimSuffix(n.Path, ".md"), n.Depth))
		}
		return out
	}
	edges := func(g Graph) []string {
		var out []string
		for _, e := range g.Edges {
			out = append(out, strings.TrimSuffix(e.From, ".md")+">"+strings.TrimSuffix(e.To, ".md"))
		}
		return out
	}
	g := v.LocalGraph("hub.md", 1)
	if got, want := nodes(g), []string{"hub@0", "a@1", "e@1"}; !slices.Equal(got, want) {
		t.Errorf("depth 1 nodes %v want %v", got, want)
	}
	if got, want := edges(g), []string{"a>hub", "e>hub", "hub>a"}; !slices.Equal(got, want) {
		t.Errorf("depth 1 edges %v want %v", got, want)
	}
	g = v.LocalGraph("b.md", 2)
	if got, want := nodes(g), []string{"b@0", "a@1", "c@1", "d@2", "hub@2"}; !slices.Equal(got, want) {
		t.Errorf("depth 2 from b: nodes %v want %v", got, want)
	}
	if got, want := edges(g), []string{"a>b", "a>hub", "b>c", "c>d", "hub>a"}; !slices.Equal(got, want) {
		t.Errorf("depth 2 from b: edges %v want %v", got, want)
	}
	if got := nodes(v.LocalGraph("d.md", -1)); len(got) != 6 {
		t.Errorf("unlimited depth should reach the whole component: %v", got)
	}
	if got := nodes(v.LocalGraph("self.md", 3)); !slices.Equal(got, []string{"self@0"}) {
		t.Errorf("self link: %v", got)
	}
	var orphans []string
	for _, n := range v.Orphans() {
		orphans = append(orphans, n.Path)
	}
	if want := []string{"e.md", "lone.md", "self.md"}; !slices.Equal(orphans, want) {
		t.Errorf("orphans %v want %v", orphans, want)
	}
}

func TestTitles(t *testing.T) {
	v, _ := build(t, map[string]string{
		"dir/file-name.md": "text",
		"h1.md":            "## Not this\n# The *Real* Title\n# Second",
		"fm.md":            "---\ntitle: From Front Matter\n---\n# Heading",
	})
	for p, want := range map[string]string{"dir/file-name.md": "file-name", "h1.md": "The Real Title", "fm.md": "From Front Matter"} {
		if n, _ := v.Note(p); n.Title != want {
			t.Errorf("title of %s = %q, want %q", p, n.Title, want)
		}
	}
}

func TestUnlinkedMentions(t *testing.T) {
	v, _ := build(t, map[string]string{
		"Project Plan.md": "---\naliases: [PP, the plan]\n---\nProject Plan mentions itself",
		"a.md":            "---\ntitle: about project plan\n---\nThe project plan is good. [[Project Plan]] linked, [Project Plan](x.md) too.\nReplanning the planet; see The Plan, or PP. Not APP or PPs.",
		"b.md":            "日本語のproject planです and 日本 Project Plan。",
	})
	var got []string
	for _, m := range v.UnlinkedMentions("Project Plan.md") {
		got = append(got, fmt.Sprintf("%s:%d %q", m.Source, m.Line, m.Context[m.Start:m.End]))
	}
	want := []string{
		`a.md:3 "project plan"`,
		`a.md:4 "The Plan"`,
		`a.md:4 "PP"`,
		`b.md:0 "Project Plan"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFindNotes(t *testing.T) {
	v, _ := build(t, map[string]string{
		"work/meeting-notes.md": "",
		"something.md":          "",
		"journal/2024-01-01.md": "---\ntitle: New Year Resolutions\naliases: [Goals 2024]\n---\n",
		"meetings/other.md":     "",
	})
	first := func(q string) NoteMatch {
		t.Helper()
		got := v.FindNotes(q, 10)
		if len(got) == 0 {
			t.Fatalf("FindNotes(%q) found nothing", q)
		}
		return got[0]
	}
	if m := first("mtg"); m.Path != "work/meeting-notes.md" || m.Field != MatchPath || m.Text != "work/meeting-notes.md" {
		t.Errorf("mtg: %+v", m)
	}
	if m := first("meet"); m.Path != "work/meeting-notes.md" {
		t.Errorf("file name should beat folder name: %+v", m)
	}
	m := first("resol")
	if m.Path != "journal/2024-01-01.md" || m.Field != MatchTitle || m.Text != "New Year Resolutions" || !slices.Equal(m.Positions, []int{9, 10, 11, 12, 13}) {
		t.Errorf("title match: %+v", m)
	}
	if m := first("goals"); m.Field != MatchAlias || m.Text != "Goals 2024" {
		t.Errorf("alias match: %+v", m)
	}

	if got := v.FindNotes("2024", 10); len(got) != 1 {
		t.Errorf("duplicates for one note: %+v", got)
	}

	v.SetModTime("something.md", time.Unix(2000, 0))
	v.SetModTime("meetings/other.md", time.Unix(3000, 0))
	v.SetModTime("work/meeting-notes.md", time.Unix(1000, 0))
	v.SetModTime("journal/2024-01-01.md", time.Unix(1000, 0))
	var recent []string
	for _, m := range v.FindNotes("", 3) {
		recent = append(recent, m.Path)
	}
	if want := []string{"meetings/other.md", "something.md", "journal/2024-01-01.md"}; !slices.Equal(recent, want) {
		t.Errorf("empty query should list recent notes first: %v", recent)
	}
}

func TestVaultRootedInSubdirectory(t *testing.T) {
	fsys := memfs.FromMap(map[string]string{
		"vault/Home.md":     "[[Note]] [n](sub/Note.md) [[sub/Note]] [[New One]]",
		"vault/sub/Note.md": "[h](../Home.md)",
		"outside/Note.md":   "[[Home]]",
		"vault/.trash/x.md": "[[Home]]",
		"vault/readme.txt":  "[[Home]]",
		"vault/UPPER.MD":    "[[Home]]",
	})
	v := New(fsys, "vault/")
	if err := v.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, n := range v.Notes() {
		paths = append(paths, n.Path)
	}
	if want := []string{"vault/Home.md", "vault/UPPER.MD", "vault/sub/Note.md"}; !slices.Equal(paths, want) {
		t.Fatalf("indexed %v, want %v", paths, want)
	}
	if got := backlinkSummary(v.Backlinks("vault/sub/Note.md")); len(got) != 3 {
		t.Errorf("links must resolve relative to the vault root, got %v", got)
	}
	if got := backlinkSummary(v.Backlinks("vault/Home.md")); !slices.Equal(got, []string{"vault/UPPER.MD:0 [[Home]]", "vault/sub/Note.md:0 [h](../Home.md)"}) {
		t.Errorf("backlinks of Home: %v", got)
	}
	if un := v.UnresolvedLinks(); len(un) != 1 || un[0].CreatePath != "vault/New One.md" {
		t.Errorf("CreatePath must include the root: %+v", un)
	}
	if m := v.FindNotes("note", 1); len(m) != 1 || m[0].Text != "sub/Note.md" || m[0].Path != "vault/sub/Note.md" {
		t.Errorf("switcher text should be vault-relative: %+v", m)
	}
}

func TestScanReplacesIndexAndHonoursCancel(t *testing.T) {
	v, fsys := build(t, map[string]string{"a.md": "[[b]]", "b.md": ""})
	v.Update("unsaved.md", "[[b]]")
	fsys.Remove("a.md")
	fsys.WriteFile("c.md", []byte("[[b]]"))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := v.Scan(ctx); err == nil {
		t.Error("cancelled scan returned nil")
	}
	if v.Len() != 3 {
		t.Errorf("a failed scan must leave the index alone, have %d notes", v.Len())
	}

	if err := v.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := backlinkSummary(v.Backlinks("b.md")); !slices.Equal(got, []string{"c.md:0 [[b]]"}) {
		t.Errorf("after rescan: %v", got)
	}
}

func TestConcurrentReadersDuringWrites(t *testing.T) {
	files := map[string]string{}
	for i := range 200 {
		files[fmt.Sprintf("d%d/n%d.md", i%7, i)] = fmt.Sprintf("# Note %d\n[[n%d]] [[n%d]] #tag%d word%d\n", i, (i+1)%200, (i*7)%200, i%5, i%13)
	}
	v, _ := build(t, files)
	done := make(chan struct{})
	var wg sync.WaitGroup
	for r := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rng := rand.New(rand.NewSource(int64(r)))
			for {
				select {
				case <-done:
					return
				default:
				}
				p := fmt.Sprintf("d%d/n%d.md", rng.Intn(200)%7, rng.Intn(200))
				v.Backlinks(p)
				v.Outgoing(p)
				v.LocalGraph(p, 2)
				v.Search("note word3 tag:tag1", SearchOptions{})
				v.FindNotes("n1", 10)
				v.Tags()
				v.UnresolvedLinks()
				v.Orphans()
				v.UnlinkedMentions(p)
				v.RenameNote(p, "moved/x.md")
				v.Notes()
			}
		}()
	}
	for i := range 300 {
		p := fmt.Sprintf("d%d/n%d.md", i%7, i%200)
		switch i % 10 {
		case 3:
			v.Remove(p)
		case 5:
			v.Rename(p, fmt.Sprintf("moved/n%d.md", i))
		case 7:
			v.Scan(context.Background())
		default:
			v.Update(p, fmt.Sprintf("---\naliases: [a%d]\n---\n[[n%d]] edit %d", i%3, (i+3)%200, i))
		}
	}
	close(done)
	wg.Wait()
}
