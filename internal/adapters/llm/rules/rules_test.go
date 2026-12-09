package rules

import (
	"context"
	"strings"
	"testing"
)

type found struct{ original, replacement string }

func check(t *testing.T, text string) []found {
	t.Helper()
	issues, err := New().Check(context.Background(), text)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	var out []found
	prevEnd := 0
	for _, is := range issues {
		if is.Start < prevEnd || is.End <= is.Start || is.End > len(text) {
			t.Fatalf("bad or overlapping range [%d,%d) in %q", is.Start, is.End, text)
		}
		prevEnd = is.End
		out = append(out, found{text[is.Start:is.End], is.Replacement})
	}
	return out
}

func TestFlags(t *testing.T) {
	cases := []struct {
		name, text string
		want       []found
	}{
		{"doubled word", "I saw the the cat.", []found{{"the the", "the"}}},
		{"doubled across case", "The the cat sat.", []found{{"The the", "The"}}},
		{"doubled across soft break", "we went to the\nthe shop", []found{{"the\nthe", "the"}}},
		{"a before vowel", "She ate a apple.", []found{{"a", "an"}}},
		{"an before consonant", "He has an banana.", []found{{"an", "a"}}},
		{"capital article", "An banana fell. A apple too.", []found{{"An", "A"}, {"A", "An"}}},
		{"a hour", "Wait a hour.", []found{{"a", "an"}}},
		{"an university", "It is an university.", []found{{"an", "a"}}},
		{"an user", "As an user I want this.", []found{{"an", "a"}}},
		{"a MRI", "She had a MRI scan.", []found{{"a", "an"}}},
		{"an UFO", "They saw an UFO.", []found{{"an", "a"}}},
		{"a 8-bit", "It is a 8-bit machine.", []found{{"a", "an"}}},
		{"an one-off", "It was an one-off.", []found{{"an", "a"}}},
		{"an European", "He is an European citizen.", []found{{"an", "a"}}},
		{"a umbrella", "Bring a umbrella.", []found{{"a", "an"}}},
		{"article in emphasis", "Take *a apple* now.", []found{{"a", "an"}}},
		{"space before comma", "Well , that works.", []found{{" ,", ","}}},
		{"space before period", "That works .", []found{{" .", "."}}},
		{"space before period mid text", "It works . Then stop.", []found{{" .", "."}}},
		{"multiple spaces", "one  two   three", []found{{"  ", " "}, {"   ", " "}}},
		{"missing capital", "It rained. then it stopped.", []found{{"then", "Then"}}},
		{"missing capital after question", "Really? yes it did.", []found{{"yes", "Yes"}}},
		{"missing capital across soft break", "It rained.\nthen it stopped.", []found{{"then", "Then"}}},
		{"missing capital non-ascii", "Fin. école fermée.", []found{{"école", "École"}}},
		{"repeated comma", "Well,, that works.", []found{{",,", ","}}},
		{"repeated semicolon", "First;; second.", []found{{";;", ";"}}},
		{"doubled period", "It ended.. Then more.", []found{{"..", "."}}},
		{"in list item", "- we saw the the cat\n- fine", []found{{"the the", "the"}}},
		{"in heading", "## A day in the the life", []found{{"the the", "the"}}},
		{"in blockquote", "> it was a apple", []found{{"a", "an"}}},
		{"in link text", "see [the the docs](http://x.y/a  b) now", []found{{"the the", "the"}}},
		{"after front matter", "---\ntitle: a apple\n---\nA apple fell.", []found{{"A", "An"}}},
		{"list continuation is prose not code", "- one\n\n    saw the the item", []found{{"the the", "the"}}},
		{"SQLite is not sq-lite", "Use an apple with an SQLite file, a apple.", []found{{"a", "an"}}},
		{"several", "I ate a apple , and the the pear.", []found{{"a", "an"}, {" ,", ","}, {"the the", "the"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := check(t, tc.text)
			if len(got) != len(tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("issue %d: got %q, want %q", i, got[i], tc.want[i])
				}
			}
		})
	}
}

func TestNoFalsePositives(t *testing.T) {
	cases := []struct{ name, text string }{
		{"bold twice", "**bold** **bold**"},
		{"emphasis twice", "*very* *very* good, _a_ _a_"},
		{"bullet list", "- apple\n- apple\n* pear\n+ plum"},
		{"numbered list", "1. first item\n2. second item\n3. third item"},
		{"numbered list parens", "1) first\n2) second"},
		{"task list", "- [ ] todo\n- [x] done"},
		{"nested list", "- one\n    - two  \n    - an\n      apple"},
		{"inline code", "Run `the the  a apple ,` now."},
		{"double backtick code", "Use ``a `tick`  ,, the the`` here."},
		{"article before code", "Pass a `umbrella` value."},
		{"fenced code", "Text.\n\n```go\nx  :=  a apple ,, the the\n\nfmt.Println(x) . y\n```\n\nMore."},
		{"tilde fence", "~~~\nthe the\n~~~"},
		{"unclosed fence", "```\nthe the\na apple"},
		{"indented code", "Para.\n\n    the the  code ,\n\nPara."},
		{"initials", "A. B. Smith met J. R. R. Tolkien."},
		{"abbreviations", "Use tools, e.g. a hammer, i.e. something heavy, etc. and so on."},
		{"titles", "Dr. smith and Mr. jones vs. the board, approx. ten, cf. page 3."},
		{"am pm", "At 5 p.m. we left; at 9 a.m. they came."},
		{"ellipsis", "Wait... what happened... nothing."},
		{"heading then same word", "# Summary\nSummary of the work."},
		{"heading no capital carryover", "# Notes.\nthe body starts lowercase on purpose"},
		{"setext heading", "Overview\n========\nOverview text."},
		{"closed heading", "## Title ##\nTitle again."},
		{"table", "| a | a |  the the  |\n|---|---|---|\n| x  ,  y | an banana | b . |"},
		{"table without leading pipe", "name  | a apple\n----- | -----\nthe the | x ,"},
		{"url", "See https://example.com/a  ,,/the the for more, or www.example.org/the."},
		{"url then sentence", "Read http://example.com. it is good? Maybe; still masked before."},
		{"autolink", "Go to <https://example.com/an banana> today."},
		{"link target", "A [link](http://x.y/the  the ,, \"a apple\") here."},
		{"image", "![the the  alt](img/a apple.png)"},
		{"reference definition", "[ref]: http://example.com/the  the  \"a apple\""},
		{"wikilink", "See [[a a]] and [[the the|an banana]] and ![[embed  ,, x]]."},
		{"front matter", "---\ntitle: the the\ntags: [a apple ,, b]\n---\nBody text."},
		{"had had", "He had had enough."},
		{"that that", "I know that that is true."},
		{"proper noun double", "We flew to Walla Walla and saw Duran Duran."},
		{"hyphenated", "A well-known known issue and a so-so result."},
		{"an hour", "Wait an hour for an honest heir, an honour."},
		{"a university", "A university, a unicorn, a user, a European, a one-off, a utility, a eulogy."},
		{"an mri", "An MRI, an FBI agent, an HTML page, an X-ray, an SSD, an 8-bit CPU, an 11th try."},
		{"a ufo", "A UFO, a URL, a USB stick, a PDF, a CPU, a 100% gain, a 1-up."},
		{"ambiguous acronyms", "A SQL query and an SQL query; a NASA mission; an herb, a herb."},
		{"letter a", "Choose a or b; grade a is best; from a to z."},
		{"plan A", "We chose Plan A in the end and Vitamin A is good."},
		{"un words", "An unimportant, an unidentified, an unusual, an ugly, an umbrella, an uncle."},
		{"dotfiles", "Edit the .gitignore and use .NET or 0 .5 never."},
		{"double space after period", "End.  Next sentence:  here."},
		{"hard break", "line one  \nline two"},
		{"lowercase brands", "It broke. iPhone users noticed. macOS did not. eBay too."},
		{"identifiers", "Call it. foo.bar is next. main() runs. x86 too."},
		{"quoted speech", "\"Stop!\" he said. \"Why?\" she asked."},
		{"csv", "a,,b and x;;y and cd .. then"},
		{"numbers", "It is 1 1 2 and step 2. then nothing; costs $5 and $10."},
		{"math", "Given $a  ,, the the$ and\n\n$$\nx  ,, x x\n$$\n\ndone."},
		{"html", "<div class=\"a  apple\">text</div> <!-- the the  ,, -->"},
		{"html comment multiline", "<!--\nthe the\na apple\n-->\nFine."},
		{"obsidian comment", "Fine %%the the  ,,%% text."},
		{"tags", "Tagged #todo #todo and #a/b."},
		{"callout", "> [!note] Note\n> Note the text."},
		{"footnote", "Text[^1] here.\n\n[^1]: the note."},
		{"email", "Mail bob@example.com. then nothing flagged before masked address? No."},
		{"horizontal rule", "Above\n\n---\n\nBelow\n\n* * *\n\n___"},
		{"blockquote lines", "> one\n> one more"},
		{"escaped", "A \\*literal\\* star."},
		{"cjk", "这是 这是 测试。它很好。"},
		{"single letters", "Let x x be given and b b too."},
		{"empty", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := check(t, tc.text); len(got) != 0 {
				t.Errorf("unexpected issues %q in %q", got, tc.text)
			}
		})
	}
}

func TestOffsetsAfterMultibyteText(t *testing.T) {
	prefix := "Ünïcödé 日本語のテキスト 🎉👩‍👩‍👧 café — "
	text := prefix + "I saw the the cat , and a apple."
	issues, err := New().Check(context.Background(), text)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		original, replacement string
	}{{"the the", "the"}, {" ,", ","}, {"a apple", "an"}}
	if len(issues) != len(want) {
		t.Fatalf("got %d issues %+v, want %d", len(issues), issues, len(want))
	}
	from := len(prefix)
	for i, is := range issues {
		wantStart := from + strings.Index(text[from:], want[i].original)
		orig := strings.TrimSuffix(want[i].original, " apple")
		if is.Start != wantStart || is.End != wantStart+len(orig) {
			t.Errorf("issue %d: range [%d,%d) = %q, want [%d,%d) = %q",
				i, is.Start, is.End, text[is.Start:is.End], wantStart, wantStart+len(orig), orig)
		}
		if is.Replacement != want[i].replacement {
			t.Errorf("issue %d: replacement %q, want %q", i, is.Replacement, want[i].replacement)
		}
		from = is.End
	}
}

func TestFixesConverge(t *testing.T) {
	text := "the the the cat ate a apple , then left.. it was an banana  really,, yes. ok"
	for round := 0; round < 4; round++ {
		issues, _ := New().Check(context.Background(), text)
		if len(issues) == 0 {
			if want := "the cat ate an apple, then left. It was a banana really, yes. Ok"; text != want {
				t.Fatalf("converged to %q, want %q", text, want)
			}
			return
		}
		for i := len(issues) - 1; i >= 0; i-- {
			text = text[:issues[i].Start] + issues[i].Replacement + text[issues[i].End:]
		}
	}
	t.Fatalf("fixes did not converge: %q", text)
}
