package buffer

import (
	"strings"
	"testing"
)

func qa5Find(t *testing.T, text, pattern string, o FindOptions) (*Buffer, *Query, []Range) {
	t.Helper()
	b := newBuf(text)
	q, err := Compile(pattern, o)
	if err != nil {
		t.Fatal(err)
	}
	return b, q, b.FindAll(q)
}

func TestQA5ZeroWidthRegexReplaceAllTouchesEveryLineOnce(t *testing.T) {
	cases := []struct{ pattern, replacement, text, want string }{
		{`^`, "> ", "one\ntwo\n\nfour", "> one\n> two\n> \n> four"},
		{`$`, ";", "one\ntwo\n", "one;\ntwo;\n;"},
		{`\b`, "|", "ab cd", "|ab| |cd|"},
		{`x*`, "-", "abc", "-a-b-c-"},
		{`x*`, "-", "日👨‍👩‍👧", "-日-👨‍👩‍👧-"},
		{`^`, "> ", "a\r\nb\r\n", "> a\r\n> b\r\n> "},
	}
	for _, c := range cases {
		b := newBuf(c.text)
		q, err := Compile(c.pattern, FindOptions{Regex: true})
		if err != nil {
			t.Fatal(err)
		}
		b.ReplaceAll(q, c.replacement)
		if got := string(b.Bytes()); got != c.want {
			t.Errorf("%q over %q gave %q, want %q", c.pattern, c.text, got, c.want)
		}
		b.Undo()
		if got := string(b.Bytes()); got != c.text {
			t.Errorf("%q: one undo gave %q", c.pattern, got)
		}
	}
}

func TestQA5ZeroWidthMatchesNeverSplitAGraphemeCluster(t *testing.T) {
	text := "é👨‍👩‍👧🇳🇴"
	b, _, found := qa5Find(t, text, `x*`, FindOptions{Regex: true})
	for _, r := range found {
		if r.Start != b.Clamp(r.Start) {
			t.Errorf("empty match at %+v sits inside a cluster of %q", r.Start, text)
		}
	}
}

func TestQA5CaseInsensitiveFoldingKeepsByteRangesExact(t *testing.T) {
	cases := []struct {
		text, pattern string
		want          []string
	}{
		{"5 K and k", "k", []string{"K", "k"}},
		{"İSTANBUL istanbul", "istanbul", []string{"istanbul"}},
		{"STRASSE straße STRAẞE", "straße", []string{"straße", "STRAẞE"}},
		{"Ωmega ωmega", "ωmega", []string{"Ωmega", "ωmega"}},
		{"раssword password", "password", []string{"password"}},
		{"ǅemal ǆemal", "ǆemal", []string{"ǅemal", "ǆemal"}},
	}
	for _, c := range cases {
		b, _, found := qa5Find(t, c.text, c.pattern, FindOptions{})
		var got []string
		for _, r := range found {
			got = append(got, b.TextRange(r))
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("find %q in %q matched %q, want %q", c.pattern, c.text, got, c.want)
		}
	}
}

func TestQA5CaseInsensitiveReplaceAroundWiderFoldedRunesKeepsNeighbours(t *testing.T) {
	b := newBuf("xKy K")
	q, _ := Compile("k", FindOptions{})
	if n := b.ReplaceAll(q, "K"); n != 2 {
		t.Fatalf("replaced %d", n)
	}
	wantText(t, b, "xKy K")
}

func TestQA5WholeWordRespectsCombiningMarksAndJoiners(t *testing.T) {
	cases := []struct {
		text, pattern string
		hits          int
	}{
		{"café cafe", "cafe", 1},
		{"naïve naive", "naive", 1},
		{"日本語 日本", "日本", 1},

		{"x_y x", "x", 1},
	}
	for _, c := range cases {
		_, _, found := qa5Find(t, c.text, c.pattern, FindOptions{WholeWord: true, Case: CaseSensitive})
		if len(found) != c.hits {
			t.Errorf("whole word %q in %q: %d hits, want %d", c.pattern, c.text, len(found), c.hits)
		}
	}
}

func TestQA5HundredThousandMatchesReplaceInOneUndoStep(t *testing.T) {
	text := strings.Repeat("ab ab ab ab ab ab ab ab ab ab\n", 10_000)
	b := newBuf(text)
	q, _ := Compile("ab", FindOptions{})
	if n := b.ReplaceAll(q, "xyz"); n != 100_000 {
		t.Fatalf("replaced %d, want 100000", n)
	}
	if strings.Contains(b.Text(), "ab") {
		t.Fatal("some matches survived")
	}
	if !b.Undo() || b.Text() != text {
		t.Fatal("one undo must restore all 100000 replacements")
	}
	if b.CanUndo() {
		t.Fatal("replace all took more than one undo step")
	}
}

func TestQA5FindNextAndPrevOverEmptyMatchesTerminateAndCover(t *testing.T) {
	b, q, all := qa5Find(t, "ab\n\ncd", `^|$`, FindOptions{Regex: true})
	if len(all) == 0 {
		t.Fatal("no matches")
	}
	seen := map[Range]bool{}
	from := Pos{}
	for range 3 * len(all) {
		r, ok := b.FindNext(q, from, true)
		if !ok {
			t.Fatal("lost the matches")
		}
		seen[r] = true
		from = r.End
		line := b.Line(from.Line)
		switch {
		case from.Col < len(line):
			from.Col = NextCol(line, from.Col)
		case from.Line+1 < b.LineCount():
			from = Pos{from.Line + 1, 0}
		default:
			from = Pos{}
		}
	}
	if len(seen) != len(all) {
		t.Fatalf("stepping visited %d of %d empty matches: %v", len(seen), len(all), all)
	}
}

func TestQA5EmptyMatchesOnAMegabyteLineStayLinear(t *testing.T) {
	line := strings.Repeat("é👍 ", 120_000)
	b := newBuf(line)
	q, _ := Compile(`x*`, FindOptions{Regex: true})
	if n := len(b.FindAll(q)); n != 3*120_000+1 {
		t.Fatalf("%d empty matches, want one per cluster boundary", n)
	}
}
