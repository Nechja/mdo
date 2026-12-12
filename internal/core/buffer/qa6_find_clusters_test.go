package buffer

import (
	"strings"
	"testing"
	"time"
)

func TestQA6EveryMatchCoversWholeCharacters(t *testing.T) {
	cases := []struct {
		pattern string
		regex   bool
		text    string
		want    []string
	}{
		{`.`, true, "aéb", []string{"a", "é", "b"}},
		{`e`, true, "ée", []string{"é", "e"}},
		{`[a-z]+`, true, "café au", []string{"café", "au"}},
		{`\x{301}`, true, "é", nil},
		{`.`, true, "👨‍👩‍👧!", []string{"👨‍👩‍👧", "!"}},
		{"e", false, "é e", []string{"e"}},
		{"cafe", false, "café cafe", []string{"cafe"}},
		{"👨", false, "👨‍👩 👨", []string{"👨"}},
	}
	for _, c := range cases {
		b, _, got := qa5Find(t, c.text, c.pattern, FindOptions{Regex: c.regex, Case: CaseSensitive})
		var texts []string
		for _, r := range got {
			texts = append(texts, b.TextRange(r))
		}
		if strings.Join(texts, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q in %q matched %q, want %q", c.pattern, c.text, texts, c.want)
		}
	}
}

func TestQA6ReplacingADotReplacesTheWholeCharacter(t *testing.T) {
	b := newBuf("aé👍🏽")
	q, _ := Compile(`.`, FindOptions{Regex: true})
	if n := b.ReplaceAll(q, "<$0>"); n != 3 {
		t.Fatalf("replaced %d, want 3", n)
	}
	if got, want := b.Text(), "<a><é><👍🏽>"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	b.Undo()
	if got := b.Text(); got != "aé👍🏽" {
		t.Fatalf("undo gave %q", got)
	}
}

func TestQA6WholeWordTreatsAnApostropheBetweenLettersAsPartOfTheWord(t *testing.T) {
	cases := []struct {
		pattern, text string
		want          int
	}{
		{"don", "don't don’t donʼt don", 1},
		{"t", "don't", 0},
		{"Bob", "Bob's Bob’s Bob", 1},
		{"James", "James' hat", 1},
		{"hello", "'hello' ‘hello’", 2},
		{"tis", "'tis", 1},
		{"don't", "don't", 1},
	}
	for _, c := range cases {
		_, _, got := qa5Find(t, c.text, c.pattern, FindOptions{WholeWord: true, Case: CaseSensitive})
		if len(got) != c.want {
			t.Errorf("whole-word %q in %q: %d matches, want %d", c.pattern, c.text, len(got), c.want)
		}
	}
}

func TestQA6DotOverAMegabyteOfAccentsAndEmojiStaysLinear(t *testing.T) {
	line := strings.Repeat("é👍🏽 ab ", 60_000)
	b := newBuf(line)
	q, _ := Compile(`.`, FindOptions{Regex: true})
	began := time.Now()
	if n := len(b.FindAll(q)); n != 6*60_000 {
		t.Fatalf("%d matches, want one per character", n)
	}
	if took := time.Since(began); took > 3*raceTimeoutScale {
		t.Fatalf("took %v", took)
	}
}
