package mdlink

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func show(text string, l Link) string {
	line := strings.Split(text, "\n")[l.Line]
	line = strings.TrimSuffix(line, "\r")
	kind := [...]string{"wiki", "md", "auto", "url"}[l.Kind]
	if l.Embed {
		kind = "!" + kind
	}
	if l.External {
		kind += "+ext"
	}
	s := fmt.Sprintf("%s %d «%s» target=%q@«%s»", kind, l.Line, line[l.Start:l.End], l.Target, line[l.TargetStart:l.TargetEnd])
	if l.Heading != "" {
		s += fmt.Sprintf(" heading=%q", l.Heading)
	}
	if l.BlockID != "" {
		s += fmt.Sprintf(" block=%q", l.BlockID)
	}
	if l.Text != "" {
		s += fmt.Sprintf(" text=%q", l.Text)
	}
	if l.Title != "" {
		s += fmt.Sprintf(" title=%q", l.Title)
	}
	return s
}

func links(text string) []string {
	var out []string
	for _, l := range Parse(text).Links {
		out = append(out, show(text, l))
	}
	return out
}

func tags(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	for _, tg := range Parse(text).Tags {
		if got := lines[tg.Line][tg.Start:tg.End]; got != "#"+tg.Name {
			out = append(out, "BAD RANGE "+got)
		}
		out = append(out, tg.Name)
	}
	return out
}

func TestWikilinkForms(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"see [[Target]] here", []string{`wiki 0 «[[Target]]» target="Target"@«Target»`}},
		{"[[Target|Alias]]", []string{`wiki 0 «[[Target|Alias]]» target="Target"@«Target» text="Alias"`}},
		{"[[Target#Some Heading]]", []string{`wiki 0 «[[Target#Some Heading]]» target="Target"@«Target» heading="Some Heading"`}},
		{"[[Target#Heading|Alias]]", []string{`wiki 0 «[[Target#Heading|Alias]]» target="Target"@«Target» heading="Heading" text="Alias"`}},
		{"[[#Heading]]", []string{`wiki 0 «[[#Heading]]» target=""@«» heading="Heading"`}},
		{"[[Target#^abc123]]", []string{`wiki 0 «[[Target#^abc123]]» target="Target"@«Target» block="abc123"`}},
		{"x ![[Target]]", []string{`!wiki 0 «![[Target]]» target="Target"@«Target»`}},
		{"[[folder/sub/Target]]", []string{`wiki 0 «[[folder/sub/Target]]» target="folder/sub/Target"@«folder/sub/Target»`}},
		{"[[ Spaced Name | shown ]]", []string{`wiki 0 «[[ Spaced Name | shown ]]» target="Spaced Name"@«Spaced Name» text="shown"`}},

		{"日本語 [[メモ|ノート]] ok [[b]]", []string{
			`wiki 0 «[[メモ|ノート]]» target="メモ"@«メモ» text="ノート"`,
			`wiki 0 «[[b]]» target="b"@«b»`,
		}},
		{"| [[a\\|b]] | cell |", []string{`wiki 0 «[[a\|b]]» target="a"@«a» text="b"`}},
		{"[[a]][[b]]", []string{`wiki 0 «[[a]]» target="a"@«a»`, `wiki 0 «[[b]]» target="b"@«b»`}},
		{"[[broken [[real]]", []string{`wiki 0 «[[real]]» target="real"@«real»`}},
		{"[[]] [[ ]] [[unclosed", nil},
		{`\[[not a link]]`, nil},
	}
	for _, tc := range cases {
		if got := links(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("%q\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestMarkdownLinkForms(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{`[text](note.md)`, []string{`md 0 «[text](note.md)» target="note.md"@«note.md» text="text"`}},
		{`[t](../dir/My%20Note.md#some-heading "A title")`, []string{`md 0 «[t](../dir/My%20Note.md#some-heading "A title")» target="../dir/My Note.md"@«../dir/My%20Note.md» heading="some-heading" text="t" title="A title"`}},
		{`[t](<My Note.md#H 1>)`, []string{`md 0 «[t](<My Note.md#H 1>)» target="My Note.md"@«My Note.md» heading="H 1" text="t"`}},
		{`[t](#local)`, []string{`md 0 «[t](#local)» target=""@«» heading="local" text="t"`}},
		{`![alt text](img/pic.png)`, []string{`!md 0 «![alt text](img/pic.png)» target="img/pic.png"@«img/pic.png» text="alt text"`}},
		{`[site](https://example.com/a_(b)#frag)`, []string{`md+ext 0 «[site](https://example.com/a_(b)#frag)» target="https://example.com/a_(b)#frag"@«https://example.com/a_(b)#frag» text="site"`}},
		{`[mail](mailto:a@b.c)`, []string{`md+ext 0 «[mail](mailto:a@b.c)» target="mailto:a@b.c"@«mailto:a@b.c» text="mail"`}},
		{`<https://example.com/x#y> and <not a link>`, []string{`auto+ext 0 «<https://example.com/x#y>» target="https://example.com/x#y"@«https://example.com/x#y»`}},
		{`Go to https://example.com/path?q=1#frag. Or (http://a.b/c_(d)).`, []string{
			`url+ext 0 «https://example.com/path?q=1#frag» target="https://example.com/path?q=1#frag"@«https://example.com/path?q=1#frag»`,
			`url+ext 0 «http://a.b/c_(d)» target="http://a.b/c_(d)"@«http://a.b/c_(d)»`,
		}},

		{`[![badge](b.png)](note.md)`, []string{
			`md 0 «[![badge](b.png)](note.md)» target="note.md"@«note.md» text="![badge](b.png)"`,
			`!md 0 «![badge](b.png)» target="b.png"@«b.png» text="badge"`,
		}},
		{`[a [nested] b](x.md)`, []string{`md 0 «[a [nested] b](x.md)» target="x.md"@«x.md» text="a [nested] b"`}},
		{`- [ ] task, [x] done, [ref][1], [text] (not.md), [e]()`, nil},
		{`\[text](note.md) and [text\](note.md)`, nil},
		{`日本 [リンク](メモ.md) x`, []string{`md 0 «[リンク](メモ.md)» target="メモ.md"@«メモ.md» text="リンク"`}},
	}
	for _, tc := range cases {
		if got := links(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("%q\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestTags(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"#tag at start and #nested/tag/deep end", []string{"tag", "nested/tag/deep"}},
		{"# Heading\n## Another #real-tag\n####### seven hashes", []string{"real-tag"}},
		{"#notheading because no space", []string{"notheading"}},
		{"word#inside C# issue#12 a##b", nil},
		{"#123 #2024/01 #1a #v2 #a1", []string{"1a", "v2", "a1"}},
		{"https://example.com/#frag and [x](page.md#anchor) and [[Note#Heading]]", nil},
		{"(#paren) #trailing/ #dash-ed_x, #punct. #日本語 #émoji🎉!", []string{"paren", "trailing", "dash-ed_x", "punct", "日本語", "émoji🎉"}},
		{"\\#escaped and `#code` and ``a ` #code2`` but #yes", []string{"yes"}},
		{"[#intext text](x.md) [ #spaced](y.md)", []string{"spaced"}},
		{"日本語 #タグ end", []string{"タグ"}},
	}
	for _, tc := range cases {
		if got := tags(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("%q\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestNothingCountsInsideCodeCommentsOrFrontMatter(t *testing.T) {
	text := strings.Join([]string{
		"---",
		"title: T",
		"related: \"[[fm-link]]\" #fmtag",
		"---",
		"[[real1]] `[[code1]] #c1` [[real2]] ``x ` [[code2]]`` #t1",
		"```go",
		"[[fenced]] #fencedtag https://fenced.example",
		"# not a heading",
		"``` not a close because of trailing text",
		"```",
		"[[real3]]",
		"  ~~~",
		"[[tilde]]",
		"```",
		"[[still tilde]]",
		"  ~~~~",
		"[[real4]] <!-- [[c1]] #ct --> [[real5]] <!-- open",
		"[[c2]] #ct2",
		"# Hidden heading",
		"``` ",
		"end --> [[real6]] ```[[inline triple]]``` #t2",
		"unclosed ` backtick [[real7]]",
		"    ```",
		"    [[indented fence]]",
		"    ```",
		"[[real8]]",
	}, "\n")
	d := Parse(text)
	var gotLinks, gotTags []string
	for _, l := range d.Links {
		gotLinks = append(gotLinks, l.Target)
	}
	for _, tg := range d.Tags {
		gotTags = append(gotTags, tg.Name)
	}
	wantLinks := []string{"real1", "real2", "real3", "real4", "real5", "real6", "real7", "real8"}
	if !slices.Equal(gotLinks, wantLinks) {
		t.Errorf("links\n got %q\nwant %q", gotLinks, wantLinks)
	}
	if want := []string{"t1", "t2"}; !slices.Equal(gotTags, want) {
		t.Errorf("tags got %q want %q", gotTags, want)
	}
	if len(d.Headings) != 0 {
		t.Errorf("headings inside code/comments were reported: %+v", d.Headings)
	}
	if d.Links[2].Line != 10 || d.Links[7].Line != 25 {
		t.Errorf("line numbers are off after front matter/fences: %d %d", d.Links[2].Line, d.Links[7].Line)
	}
}

func TestHeadings(t *testing.T) {
	text := strings.Join([]string{
		"# Hello, World!",
		"##   Trailing hashes ##  ",
		"### With **bold**, `code`, _em_ and snake_case",
		"## Link to [[Note|the note]] and [site](https://x.y)",
		"#### C# is a language",
		"## Hello World",
		"## Hello World",
		"## Hello World-1",
		"   ###### Six",
		"    # four spaces is code, not a heading",
		"#",
		"Setext is supported",
		"===",
		"## 日本語 の 見出し",
		"\\# escaped",
	}, "\n")
	type h struct {
		Level      int
		Text, Slug string
		Line       int
	}
	var got []h
	for _, x := range Parse(text).Headings {
		got = append(got, h{x.Level, x.Text, x.Slug, x.Line})
	}
	want := []h{
		{1, "Hello, World!", "hello-world", 0},
		{2, "Trailing hashes", "trailing-hashes", 1},
		{3, "With bold, code, em and snake_case", "with-bold-code-em-and-snake_case", 2},
		{2, "Link to the note and site", "link-to-the-note-and-site", 3},
		{4, "C# is a language", "c-is-a-language", 4},
		{2, "Hello World", "hello-world-1", 5},
		{2, "Hello World", "hello-world-2", 6},
		{2, "Hello World-1", "hello-world-1-1", 7},
		{6, "Six", "six", 8},
		{1, "", "", 10},
		{1, "Setext is supported", "setext-is-supported", 11},
		{2, "日本語 の 見出し", "日本語-の-見出し", 13},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("headings\n got %+v\nwant %+v", got, want)
	}

	d := Parse("## See [[Note]] #tag ##")
	if len(d.Links) != 1 || len(d.Tags) != 1 || d.Links[0].Start != 7 || d.Tags[0].Name != "tag" {
		t.Errorf("heading inline content: %+v %+v", d.Links, d.Tags)
	}
}

func TestFrontMatter(t *testing.T) {
	text := "---\r\n" +
		"title: \"My: Title\"   \r\n" +
		"# a comment\r\n" +
		"aliases: [First Alias, \"Second, with comma\", 'third']\r\n" +
		"alias: solo\r\n" +
		"tags:\r\n" +
		"  - '#project'\r\n" +
		"  - area/work  # trailing comment\r\n" +
		"- toplevel-item\r\n" +
		"nested:\r\n" +
		"  key: value\r\n" +
		"  tags: [wrong]\r\n" +
		"description: |\r\n" +
		"  tags: also-wrong\r\n" +
		"Created: 2024-01-01\r\n" +
		"---\r\n" +
		"# Body [[link]]\r\n"
	d := Parse(text)
	fm := d.FrontMatter
	if !fm.Present || fm.EndLine != 15 || fm.Title != "My: Title" {
		t.Errorf("present=%v end=%d title=%q", fm.Present, fm.EndLine, fm.Title)
	}
	if want := []string{"First Alias", "Second, with comma", "third", "solo"}; !slices.Equal(fm.Aliases, want) {
		t.Errorf("aliases %q want %q", fm.Aliases, want)
	}
	if want := []string{"project", "area/work", "toplevel-item"}; !slices.Equal(fm.Tags, want) {
		t.Errorf("tags %q want %q", fm.Tags, want)
	}
	if got := fm.Fields["created"]; !slices.Equal(got, []string{"2024-01-01"}) {
		t.Errorf("created = %q", got)
	}
	if len(d.Headings) != 1 || d.Headings[0].Line != 16 || d.Links[0].Line != 16 {
		t.Errorf("body positions after CRLF front matter: %+v %+v", d.Headings, d.Links)
	}

	scalars, _ := ParseFrontMatter("---\ntags: one, two three\naliases: A b, C\n---\n")
	if want := []string{"one", "two", "three"}; !slices.Equal(scalars.Tags, want) {
		t.Errorf("scalar tags %q", scalars.Tags)
	}
	if want := []string{"A b", "C"}; !slices.Equal(scalars.Aliases, want) {
		t.Errorf("scalar aliases %q", scalars.Aliases)
	}

	for _, notFM := range []string{
		"---\ntitle: x\n\n[[link]] never closed",
		"text\n---\ntitle: x\n---\n[[link]]",
		"----\ntitle: x\n---\n[[link]]",
	} {
		d := Parse(notFM)
		if d.FrontMatter.Present || len(d.Links) != 1 {
			t.Errorf("%q: treated as front matter (present=%v links=%d)", notFM, d.FrontMatter.Present, len(d.Links))
		}
	}
	if d := Parse("---\ntitle: only\n---"); !d.FrontMatter.Present || d.FrontMatter.Title != "only" {
		t.Errorf("front matter closing at EOF without newline: %+v", d.FrontMatter)
	}
}

func TestAllTagsMergesCaseInsensitively(t *testing.T) {
	d := Parse("---\ntags: [Project, misc]\n---\n#project #Other #misc #other")
	if got, want := d.AllTags(), []string{"Project", "misc", "Other"}; !slices.Equal(got, want) {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestLinkAt(t *testing.T) {
	text := "intro\n日本 [[Note#H|alias]] and [t](a.md) `[[code]]`\n```\n[[fenced]]\n```\n[![i](p.png)](outer.md)"
	line1 := strings.Split(text, "\n")[1]
	wiki := strings.Index(line1, "[[")
	md := strings.Index(line1, "[t]")
	code := strings.Index(line1, "[[code")
	cases := []struct {
		line, col int
		want      string
	}{
		{1, wiki, "Note"},
		{1, wiki + len("[[Note#H|alias]]") - 1, "Note"},
		{1, wiki + len("[[Note#H|alias]]"), ""},
		{1, wiki - 1, ""},
		{1, md + 4, "a.md"},
		{1, code + 3, ""},
		{3, 3, ""},
		{5, 3, "outer.md"},
		{0, 2, ""},
		{99, 0, ""},
	}
	for _, tc := range cases {
		l, ok := LinkAt(text, tc.line, tc.col)
		if ok != (tc.want != "") || l.Target != tc.want {
			t.Errorf("LinkAt(%d,%d) = %q,%v want %q", tc.line, tc.col, l.Target, ok, tc.want)
		}
	}
}

func TestCompletionAt(t *testing.T) {

	cases := []struct {
		in   string
		ok   bool
		want Completion
		repl string
	}{
		{in: "see [[|", ok: true, want: Completion{Kind: CompleteNote}, repl: ""},
		{in: "see [[Proj|", ok: true, want: Completion{Kind: CompleteNote, Query: "Proj"}, repl: "Proj"},
		{in: "see [[my no|te]] after", ok: true, want: Completion{Kind: CompleteNote, Query: "my no", Closed: true}, repl: "my note"},
		{in: "[[|]]", ok: true, want: Completion{Kind: CompleteNote, Closed: true}, repl: ""},
		{in: "[[No|te#Head|Alias]]", ok: true, want: Completion{Kind: CompleteNote, Query: "No", Closed: true}, repl: "Note"},
		{in: "![[img|", ok: true, want: Completion{Kind: CompleteNote, Query: "img", Embed: true}, repl: "img"},
		{in: "[[Note#|", ok: true, want: Completion{Kind: CompleteHeading, Note: "Note"}, repl: ""},
		{in: "[[Note#Intro|duction|shown]]", ok: true, want: Completion{Kind: CompleteHeading, Note: "Note", Query: "Intro", Closed: true}, repl: "Introduction"},
		{in: "[[#he|", ok: true, want: Completion{Kind: CompleteHeading, Query: "he"}, repl: "he"},
		{in: "[[Note#^ab|]]", ok: true, want: Completion{Kind: CompleteBlock, Note: "Note", Query: "ab", Closed: true}, repl: "ab"},
		{in: "日本語 [[メ|モ]] x", ok: true, want: Completion{Kind: CompleteNote, Query: "メ", Closed: true}, repl: "メモ"},
		{in: "[[done]] and [[ne|", ok: true, want: Completion{Kind: CompleteNote, Query: "ne"}, repl: "ne"},

		{in: "[[ne| and [[other]]", ok: true, want: Completion{Kind: CompleteNote, Query: "ne"}, repl: "ne"},
		{in: "[[done]] after|"},
		{in: "[[Note|ali|as]]"},
		{in: "single [bracket|"},
		{in: "`code [[no|`"},
		{in: "\\[[esc|"},
		{in: "[|[x"},
	}
	for _, tc := range cases {
		col := strings.LastIndex(tc.in, "|")

		if strings.Count(tc.in, "|") > 1 {
			col = strings.Index(tc.in, "|")
			if tc.in == "[[Note|ali|as]]" {
				col = strings.LastIndex(tc.in, "|")
			}
		}
		line := tc.in[:col] + tc.in[col+1:]
		got, ok := CompletionAt(line, col)
		if ok != tc.ok {
			t.Errorf("%q: ok = %v, want %v", tc.in, ok, tc.ok)
			continue
		}
		if !ok {
			continue
		}
		if repl := line[got.Start:got.End]; repl != tc.repl {
			t.Errorf("%q: replace range covers %q, want %q", tc.in, repl, tc.repl)
		}
		got.Start, got.End = 0, 0
		if got != tc.want {
			t.Errorf("%q:\n got %+v\nwant %+v", tc.in, got, tc.want)
		}
	}
}

func TestParseLineStateMatchesWholeDocParse(t *testing.T) {
	text := "a [[one]]\n```\n[[no]]\n```\n<!--\n[[no]]\n--> [[two]] #tag\n# H [[three]]"
	var d Doc
	var st State
	var fenceLines []int
	for i, line := range strings.Split(text, "\n") {
		if st.InFence() {
			fenceLines = append(fenceLines, i)
		}
		st = ParseLine(&d, line, i, st)
	}
	whole := Parse(text)
	if !reflect.DeepEqual(d.Links, whole.Links) || !reflect.DeepEqual(d.Tags, whole.Tags) || !reflect.DeepEqual(d.Headings, whole.Headings) {
		t.Errorf("line-by-line parse differs from Parse:\n%+v\n%+v", d, *whole)
	}
	if !slices.Equal(fenceLines, []int{2, 3}) {
		t.Errorf("InFence lines = %v", fenceLines)
	}
}

func TestDestEncoding(t *testing.T) {
	for _, p := range []string{"My Note (v2).md", "a#b?c%d.md", "日本 語.md", "plain/path.md", "100%.md", "q\"uote\\.md"} {
		enc := EncodeDest(p)
		if strings.ContainsAny(enc, " ()#") {
			t.Errorf("EncodeDest(%q) = %q still has breaking characters", p, enc)
		}

		d := Parse("[x](" + enc + ")")
		if len(d.Links) != 1 || d.Links[0].Target != p {
			t.Errorf("round trip of %q via %q gave %+v", p, enc, d.Links)
		}
	}
	if got := DecodeDest("50%zz%2"); got != "50%zz%2" {
		t.Errorf("malformed escapes must be kept, got %q", got)
	}
}

func bigDoc(lines int) string {
	var b strings.Builder
	b.WriteString("---\ntitle: Big\ntags: [a, b]\n---\n")
	for i := 0; b.Len() > 0 && i < lines; i++ {
		switch i % 10 {
		case 0:
			fmt.Fprintf(&b, "## Section %d about things\n", i)
		case 3:
			fmt.Fprintf(&b, "Some text with a [[Note %d|alias]] and a #tag%d and more words here to pad the line out.\n", i, i%7)
		case 5:
			fmt.Fprintf(&b, "A [markdown link](../dir/note%d.md#heading) then `code [[x]]` and https://example.com/%d.\n", i, i)
		case 7:
			b.WriteString("```go\nfunc main() { fmt.Println(\"[[not]] #not\") }\n```\n")
		default:
			b.WriteString("Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore.\n")
		}
	}
	return b.String()
}

func BenchmarkParse5kLines(b *testing.B) {
	text := bigDoc(5000)
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		Parse(text)
	}
}
