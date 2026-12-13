package markdown

import "testing"

func TestInlineParityEdgeCases(t *testing.T) {
	has := func(line string, wantText string, wantKind Kind, wantFlags Flags) {
		t.Helper()
		spans, _, _ := TokenizeLine(line, "", State{})
		for _, s := range spans {
			if line[s.Start:s.End] == wantText && s.Kind == wantKind && s.Flags.Has(wantFlags) {
				return
			}
		}
		t.Errorf("%q: missing span text=%q kind=%s flags=%d; got %+v", line, wantText, wantKind, wantFlags, spans)
	}
	none := func(line string, forbidKind Kind, forbidFlags Flags) {
		t.Helper()
		spans, _, _ := TokenizeLine(line, "", State{})
		for _, s := range spans {
			if forbidKind != KindText && s.Kind == forbidKind {
				t.Errorf("%q: unexpected span kind=%s (%q)", line, s.Kind, line[s.Start:s.End])
			}
			if forbidFlags != 0 && s.Flags.Has(forbidFlags) {
				t.Errorf("%q: unexpected span flags=%d (%q)", line, s.Flags, line[s.Start:s.End])
			}
		}
	}

	has("***bold italic***", "bold italic", KindText, FlagBold|FlagItalic)
	has("**bold *and italic***", "bold ", KindText, FlagBold)
	has("**bold *and italic***", "and italic", KindText, FlagBold|FlagItalic)
	has(`\*not italic\*`, `\*`, KindEscape, 0)
	none(`\*not italic\*`, KindEmphasisMarker, FlagItalic)
	has("`` `code` ``", " `code` ", KindCode, 0)
	none("`not **bold**`", KindEmphasisMarker, FlagBold)
	has("~~gone~~", "gone", KindText, FlagStrike)
	has("==marked==", "marked", KindText, FlagHighlight)
	has("$x^2 + y^2$", "x^2 + y^2", KindMath, 0)
	none("costs $5 and $10", KindMath, 0)
	has("<https://example.com>", "https://example.com", KindAutolink, 0)
	has("see (https://en.wikipedia.org/wiki/Foo_(bar)).", "https://en.wikipedia.org/wiki/Foo_(bar)", KindAutolink, 0)
	has(`[site](https://example.com "tip")`, "site", KindText, FlagLink)
	has(`[site](https://example.com "tip")`, `"tip"`, KindLinkTitle, 0)
	has(`![logo](img.png)`, "logo", KindImageAlt, 0)
	has(`[[note#sec|alias]]`, "note", KindWikiTarget, 0)
	has(`[[note#sec|alias]]`, "#sec", KindWikiHeading, 0)
	has(`[[note#sec|alias]]`, "alias", KindWikiAlias, 0)
	has("tagged #work/2026 here", "#work/2026", KindTag, 0)
}
