package editor

import (
	"testing"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

type styled struct {
	text  string
	kind  markdown.Kind
	style draw.Style
}

func styleLines(th *theme.Theme, lines ...string) [][]styled {
	cache := markdown.NewCache(markdown.Lines(lines))
	base := draw.FromTheme(th.On(theme.Text, theme.EditorBG))
	out := make([][]styled, len(lines))
	for i, line := range lines {
		for _, sp := range cache.Line(i) {
			out[i] = append(out[i], styled{line[sp.Start:sp.End], sp.Kind, SpanStyle(th, sp, cache.Info(i), base)})
		}
	}
	return out
}

func find(t *testing.T, spans []styled, text string, kind markdown.Kind) draw.Style {
	t.Helper()
	for _, s := range spans {
		if s.text == text && s.kind == kind {
			return s.style
		}
	}
	t.Fatalf("no %v span %q in %+v", kind, text, spans)
	return draw.Style{}
}

func TestSpanStyleComposition(t *testing.T) {
	th := theme.NewRegistry().GetOrDefault("")
	role := func(r theme.Role) draw.Style { return draw.FromTheme(th.Style(r)) }
	editorBG := role(theme.EditorBG).BG
	lines := styleLines(th,
		"## plain ***both*** ~~gone~~ [link](url)",
		"> quoted ~~struck~~ **strong**",
		"- [x] done **bold**",
		"1. first ==marked==",
		"```go",
		"func main() { return 1 }",
		"```",
		"text `code`",
	)

	heading := find(t, lines[0], "plain ", markdown.KindText)
	if heading.FG != role(theme.MDHeading2).FG || heading.Attr&draw.Bold == 0 || heading.BG != editorBG {
		t.Errorf("heading text = %+v", heading)
	}
	both := find(t, lines[0], "both", markdown.KindText)
	if both.FG != role(theme.MDHeading2).FG || both.Attr&(draw.Bold|draw.Italic) != draw.Bold|draw.Italic {
		t.Errorf("bold italic inside a heading must keep the heading colour and gain both attributes: %+v", both)
	}
	gone := find(t, lines[0], "gone", markdown.KindText)
	if gone.FG != role(theme.MDHeading2).FG || gone.Attr&draw.Strike == 0 {
		t.Errorf("strike inside a heading = %+v", gone)
	}
	marker := find(t, lines[0], "**", markdown.KindEmphasisMarker)
	if marker.FG != role(theme.MDSyntaxMarker).FG || marker.Attr&(draw.Bold|draw.Italic) != 0 {
		t.Errorf("emphasis marker must be dimmed and unstyled: %+v", marker)
	}
	if hm := find(t, lines[0], "##", markdown.KindHeadingMarker); hm.FG != role(theme.MDHeadingMarker).FG || hm.Attr&draw.Bold != 0 {
		t.Errorf("heading marker = %+v", hm)
	}
	link := find(t, lines[0], "link", markdown.KindText)
	if link.FG != role(theme.MDLinkText).FG || link.Underline != draw.UnderlineSingle || link.Attr&draw.Bold == 0 {
		t.Errorf("link text in a heading = %+v", link)
	}
	if url := find(t, lines[0], "url", markdown.KindLinkURL); url.FG != role(theme.MDLinkURL).FG || url.Underline != draw.UnderlineNone || url.Attr != 0 {
		t.Errorf("link url = %+v", url)
	}

	struck := find(t, lines[1], "struck", markdown.KindText)
	if struck.Attr&(draw.Strike|draw.Italic) != draw.Strike|draw.Italic || struck.FG != role(theme.MDStrikethrough).FG {
		t.Errorf("strike in a quote must keep the quote italics: %+v", struck)
	}
	if strong := find(t, lines[1], "strong", markdown.KindText); strong.Attr&(draw.Bold|draw.Italic) != draw.Bold|draw.Italic {
		t.Errorf("bold in a quote = %+v", strong)
	}
	if qm := find(t, lines[1], ">", markdown.KindQuoteMarker); qm.FG != role(theme.MDBlockquoteMarker).FG || qm.Attr&draw.Italic != 0 {
		t.Errorf("quote marker = %+v", qm)
	}

	done := find(t, lines[2], "bold", markdown.KindText)
	if done.FG != role(theme.MDTaskCheckedText).FG || done.Attr&(draw.Strike|draw.Bold) != draw.Strike|draw.Bold {
		t.Errorf("bold inside a finished task = %+v", done)
	}
	if box := find(t, lines[2], "[x]", markdown.KindTaskChecked); box.FG != role(theme.MDTaskChecked).FG || box.Attr&draw.Strike != 0 {
		t.Errorf("checked box = %+v", box)
	}
	if bullet := find(t, lines[2], "-", markdown.KindListMarker); bullet.FG != role(theme.MDListMarker).FG {
		t.Errorf("bullet = %+v", bullet)
	}
	if ordered := find(t, lines[3], "1.", markdown.KindListMarker); ordered.FG != role(theme.MDOrderedMarker).FG {
		t.Errorf("ordered marker = %+v", ordered)
	}
	if marked := find(t, lines[3], "marked", markdown.KindText); marked.BG != role(theme.MDHighlight).BG {
		t.Errorf("highlight = %+v", marked)
	}

	codeBG := role(theme.MDCodeBlock).BG
	for _, row := range lines[4:7] {
		for _, s := range row {
			if s.style.BG != codeBG {
				t.Errorf("%v %q lost the code block background: %+v", s.kind, s.text, s.style)
			}
		}
	}
	if kw := find(t, lines[5], "func", markdown.KindCodeKeyword); kw.FG != role(theme.CodeKeyword).FG {
		t.Errorf("keyword = %+v", kw)
	}
	if num := find(t, lines[5], "1", markdown.KindCodeNumber); num.FG != role(theme.CodeNumber).FG {
		t.Errorf("number = %+v", num)
	}
	if info := find(t, lines[4], "go", markdown.KindFenceInfo); info.FG != role(theme.MDCodeInfo).FG {
		t.Errorf("fence info = %+v", info)
	}

	inline := find(t, lines[7], "code", markdown.KindCode)
	tick := find(t, lines[7], "`", markdown.KindCodeMarker)
	if inline.BG != role(theme.MDInlineCode).BG || tick.BG != inline.BG || tick.FG != role(theme.MDSyntaxMarker).FG {
		t.Errorf("inline code %+v with marker %+v", inline, tick)
	}
}

func TestEveryKindHasADeliberateStyle(t *testing.T) {
	th := theme.NewRegistry().GetOrDefault("")
	base := draw.FromTheme(th.On(theme.Text, theme.EditorBG))
	for k := markdown.KindHeadingMarker; k.String() != "Kind?"; k++ {
		_, mapped := kindRoles[k]
		if _, code := markdown.CodeRole(k); code {
			mapped = true
		}
		if !mapped && k != markdown.KindCodeMarker && k != markdown.KindListMarker {
			t.Errorf("kind %v has no role", k)
		}
		if st := SpanStyle(th, markdown.Span{End: 1, Kind: k}, markdown.Info{}, base); !st.FG.Set || !st.BG.Set {
			t.Errorf("kind %v lost a colour: %+v", k, st)
		}
	}
}
