package export

import (
	"strings"
	"testing"

	"mdoffice/internal/core/markdown"
)

func hasSpanFlag(spans []markdown.Span, flag markdown.Flags) bool {
	for _, s := range spans {
		if s.Flags.Has(flag) {
			return true
		}
	}
	return false
}

func hasSpanKind(spans []markdown.Span, kind markdown.Kind) bool {
	for _, s := range spans {
		if s.Kind == kind {
			return true
		}
	}
	return false
}

func TestMarkdownInlineParityBetweenEditorAndExport(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantFlag  markdown.Flags
		wantKind  markdown.Kind
		forbidFl  markdown.Flags
		forbidKd  markdown.Kind
		wantHTML  []string
		forbidOut []string
	}{
		{
			name:     "bold italic triple asterisks",
			input:    "***bold italic***",
			wantFlag: markdown.FlagBold | markdown.FlagItalic,
			wantHTML: []string{"<strong><em>bold italic</em></strong>"},
		},
		{
			name:     "nested bold and italic",
			input:    "**bold *and italic***",
			wantFlag: markdown.FlagBold | markdown.FlagItalic,
			wantHTML: []string{"<strong>bold <em>and italic</em></strong>"},
		},
		{
			name:     "italic wrapping bold",
			input:    "*italic **and bold** here*",
			wantFlag: markdown.FlagBold | markdown.FlagItalic,
			wantHTML: []string{"<em>italic <strong>and bold</strong> here</em>"},
		},
		{
			name:      "intraword underscores stay literal",
			input:     "foo_bar_baz",
			forbidFl:  markdown.FlagItalic,
			wantHTML:  []string{"foo_bar_baz"},
			forbidOut: []string{"<em>"},
		},
		{
			name:      "backslash escaped emphasis",
			input:     `\*not italic\* and \:colon`,
			wantKind:  markdown.KindEscape,
			forbidFl:  markdown.FlagItalic,
			wantHTML:  []string{"*not italic* and :colon"},
			forbidOut: []string{"<em>", `\*`, `\:`},
		},
		{
			name:     "inline code with embedded backtick",
			input:    "use ``a `b` c`` here",
			wantKind: markdown.KindCode,
			wantHTML: []string{"<code>a `b` c</code>"},
		},
		{
			name:     "strikethrough",
			input:    "~~removed~~",
			wantFlag: markdown.FlagStrike,
			wantHTML: []string{"<del>removed</del>"},
		},
		{
			name:     "strikethrough skips backticked tildes",
			input:    "~~keep `~~` inside~~",
			wantFlag: markdown.FlagStrike,
			wantHTML: []string{"<del>keep <code>~~</code> inside</del>"},
		},
		{
			name:      "triple tilde is not strikethrough",
			input:     "~~~not strike~~~",
			forbidFl:  markdown.FlagStrike,
			forbidOut: []string{"<del>"},
		},
		{
			name:     "highlight",
			input:    "==important==",
			wantFlag: markdown.FlagHighlight,
			wantHTML: []string{"<mark>important</mark>"},
		},
		{
			name:     "highlight skips escaped delimiter",
			input:    `==a \== b==`,
			wantFlag: markdown.FlagHighlight,
			wantHTML: []string{"<mark>a == b</mark>"},
		},
		{
			name:     "inline math",
			input:    "energy $E = mc^2$ here",
			wantKind: markdown.KindMath,
			wantHTML: []string{"<math", "mc"},
		},
		{
			name:     "autolink url",
			input:    "visit <https://example.com/docs> now",
			wantKind: markdown.KindAutolink,
			wantHTML: []string{`<a href="https://example.com/docs">https://example.com/docs</a>`},
		},
		{
			name:     "bare url with balanced parens",
			input:    "see (https://en.wikipedia.org/wiki/Foo_(bar)).",
			wantKind: markdown.KindAutolink,
			wantHTML: []string{`<a href="https://en.wikipedia.org/wiki/Foo_(bar)">https://en.wikipedia.org/wiki/Foo_(bar)</a>).`},
		},
		{
			name:     "bare www url",
			input:    "visit www.example.com/test now",
			wantKind: markdown.KindAutolink,
			wantHTML: []string{`<a href="https://www.example.com/test">www.example.com/test</a>`},
		},
		{
			name:     "link with title",
			input:    `[Go](https://go.dev "The Go Language")`,
			wantFlag: markdown.FlagLink,
			wantHTML: []string{`<a href="https://go.dev" title="The Go Language">Go</a>`},
		},
		{
			name:     "image with alt and title",
			input:    `![Logo](logo.png "Site Logo")`,
			wantKind: markdown.KindImageAlt,
			wantHTML: []string{`<img src="logo.png" alt="Logo" title="Site Logo">`},
		},
		{
			name:     "wikilink with alias",
			input:    "see [[Project Plan|the plan]]",
			wantKind: markdown.KindWikiAlias,
			wantHTML: []string{"the plan"},
		},
		{
			name:      "wikilink with escaped pipe",
			input:     `see [[Project Plan\|the plan]]`,
			wantKind:  markdown.KindWikiAlias,
			wantHTML:  []string{"the plan"},
			forbidOut: []string{`\`},
		},
		{
			name:      "empty wikilink stays literal",
			input:     "empty [[   ]] brackets",
			forbidKd:  markdown.KindWikiTarget,
			wantHTML:  []string{"[[   ]]"},
			forbidOut: []string{`class="wiki"`},
		},
		{
			name:     "tag",
			input:    "filed under #work/notes today",
			wantKind: markdown.KindTag,
			wantHTML: []string{`<span class="tag">#work/notes</span>`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spans, _, _ := markdown.TokenizeLine(tc.input, "", markdown.State{})
			if tc.wantFlag != 0 && !hasSpanFlag(spans, tc.wantFlag) {
				t.Errorf("markdown.TokenizeLine(%q) missing flag %v in %+v", tc.input, tc.wantFlag, spans)
			}
			if tc.wantKind != 0 && !hasSpanKind(spans, tc.wantKind) {
				t.Errorf("markdown.TokenizeLine(%q) missing kind %v in %+v", tc.input, tc.wantKind, spans)
			}
			if tc.forbidFl != 0 && hasSpanFlag(spans, tc.forbidFl) {
				t.Errorf("markdown.TokenizeLine(%q) unexpectedly set flag %v in %+v", tc.input, tc.forbidFl, spans)
			}
			if tc.forbidKd != 0 && hasSpanKind(spans, tc.forbidKd) {
				t.Errorf("markdown.TokenizeLine(%q) unexpectedly set kind %v in %+v", tc.input, tc.forbidKd, spans)
			}

			got := RenderFragment(Parse([]string{tc.input}, Options{}))
			for _, want := range tc.wantHTML {
				if !strings.Contains(got, want) {
					t.Errorf("export HTML for %q = %q, want substring %q", tc.input, got, want)
				}
			}
			for _, bad := range tc.forbidOut {
				if strings.Contains(got, bad) {
					t.Errorf("export HTML for %q = %q, must not contain %q", tc.input, got, bad)
				}
			}
		})
	}
}
