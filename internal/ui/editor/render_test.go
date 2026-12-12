package editor

import (
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func TestSelectionKeepsSyntaxForeground(t *testing.T) {
	r := newRig(t, "# Title\n\nab", 20, 5, plain)
	r.exec(SelectAll)
	sel := r.style(theme.Selection).BG
	title := r.frame.CellAt(2, 0)
	if title.Text != "T" || title.Style.FG != r.style(theme.MDHeading1).FG || title.Style.BG != sel {
		t.Fatalf("selected heading cell = %+v", title)
	}
	if got := r.frame.CellAt(7, 0).Style.BG; got != sel {
		t.Fatal("a selected line break must show one selected cell past the end of the line")
	}
	if got := r.frame.CellAt(8, 0).Style.BG; got == sel {
		t.Fatal("only one cell past the end of the line is selected")
	}
	if got := r.frame.CellAt(0, 1).Style.BG; got != sel {
		t.Fatal("a selected empty line must show one selected cell")
	}
	if got := r.frame.CellAt(2, 2).Style.BG; got == sel {
		t.Fatal("the last line has no line break to select")
	}
}

func TestCurrentLineAndCodeBlockBackgrounds(t *testing.T) {
	r := newRig(t, "text `x`\n```\ncode\n```\nlong line that wraps around here", 17, 8, wrapped)
	current, editorBG, code := r.style(theme.CurrentLine).BG, r.style(theme.EditorBG).BG, r.style(theme.MDCodeBlock).BG
	if r.frame.CellAt(14, 0).Style.BG != current || r.frame.CellAt(0, 0).Style.BG != current {
		t.Fatal("current line must be highlighted across the text area")
	}
	if got := r.frame.CellAt(6, 0).Style.BG; got != r.style(theme.MDInlineCode).BG {
		t.Fatalf("inline code keeps its own background on the current line, got %+v", got)
	}
	for y := 1; y <= 3; y++ {
		if r.frame.CellAt(14, y).Style.BG != code || r.frame.CellAt(0, y).Style.BG != code {
			t.Fatalf("code block background must reach the right edge on row %d", y)
		}
	}
	if r.frame.CellAt(14, 4).Style.BG != editorBG {
		t.Fatal("plain lines use the editor background")
	}
	r.buf.MoveTo(at(4, 20), false)
	r.draw()
	if r.frame.CellAt(14, 4).Style.BG != current || r.frame.CellAt(14, 5).Style.BG != current {
		t.Fatal("every display row of the cursor's line is highlighted")
	}
	r.buf.MoveTo(at(2, 1), false)
	r.draw()
	if r.frame.CellAt(1, 2).Style.BG != current || r.frame.CellAt(14, 2).Style.BG != current {
		t.Fatal("current line highlight wins over the code block background")
	}
	r.exec(SelectLeft)
	if r.frame.CellAt(14, 2).Style.BG != code {
		t.Fatal("no current line highlight while there is a selection")
	}
}

func TestGutterNumbersMarksAndAnnotations(t *testing.T) {
	r := newRig(t, "abc\nlong line that wraps around\nz", 17, 6, func(c *Config) { c.Wrap = true })
	r.e.SetHooks(Hooks{Decorate: func(line int) plugin.LineDecorations {
		if line != 0 {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{
			Gutter:    []plugin.GutterMark{{Glyph: "!", Role: theme.GutterError}},
			EndOfLine: []plugin.Annotation{{Text: "note that is long", Role: theme.DiagInfo}},
		}
	}})
	r.exec(CursorDown)
	want := []string{"!  1  abc  note", "   2  long line", "      that", "      wraps", "      around", "   3  z"}
	if got := strings.Split(r.frame.PlainText(), "\n"); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("frame =\n%s", r.frame.PlainText())
	}
	if got := r.frame.CellAt(0, 0).Style.FG; got != r.style(theme.GutterError).FG {
		t.Fatalf("gutter mark colour = %+v", got)
	}
	if got := r.frame.CellAt(3, 1).Style.FG; got != r.style(theme.LineNumberActive).FG {
		t.Fatalf("active line number colour = %+v", got)
	}
	if got := r.frame.CellAt(3, 0).Style.FG; got != r.style(theme.LineNumber).FG {
		t.Fatalf("line number colour = %+v", got)
	}
	if got := r.frame.CellAt(11, 0).Style.FG; got != r.style(theme.DiagInfo).FG {
		t.Fatalf("annotation colour = %+v", got)
	}
	r.wantScreenCursor(6, 1)
}

func TestGutterIsDroppedWhenItDoesNotFit(t *testing.T) {
	r := newRig(t, "abc", 6, 2, func(c *Config) { c.Wrap = false })
	if got := r.row(0); got != "abc" {
		t.Fatalf("row = %q", got)
	}
	r = newRig(t, "abc", 8, 2, func(c *Config) { c.Wrap = false })
	if got := r.row(0); got != "   1  a" {
		t.Fatalf("row = %q", got)
	}
}

func TestShowWhitespace(t *testing.T) {
	r := newRig(t, "a \tc 日", 20, 2, func(c *Config) { plain(c); c.ShowWhitespace = true })
	if got := r.row(0); got != "a.> c.日" {
		t.Fatalf("row = %q", got)
	}
	if got := r.frame.CellAt(1, 0).Style.FG; got != r.style(theme.Whitespace).FG {
		t.Fatalf("whitespace colour = %+v", got)
	}
	if got := r.frame.CellAt(4, 0).Style.FG; got != r.style(theme.Text).FG {
		t.Fatalf("text colour = %+v", got)
	}
	if r.buf.Text() != "a \tc 日" {
		t.Fatal("rendering must not touch the buffer")
	}
}

func TestDecorationLayering(t *testing.T) {
	red, blue := draw.Style{FG: draw.RGB(255, 120, 120)}, draw.Style{FG: draw.RGB(120, 200, 255)}
	r := newRig(t, "**mispelt** word", 30, 3, plain)
	r.e.SetHooks(Hooks{Decorate: func(line int) plugin.LineDecorations {
		return plugin.LineDecorations{Spans: []plugin.SpanDecoration{
			{Start: 2, End: 5, Style: &red, Priority: 5},
			{Start: 2, End: 9, Role: theme.DiagSpelling, Priority: 1},
			{Start: 2, End: 9, Style: &blue, Priority: 0},
			{Start: 0, End: 9, Style: &blue, Priority: 0},
		}}
	}})
	r.draw()
	spelling := r.style(theme.DiagSpelling)
	first, later, outside := r.frame.CellAt(2, 0).Style, r.frame.CellAt(6, 0).Style, r.frame.CellAt(12, 0).Style
	if first.FG != red.FG || later.FG != blue.FG {
		t.Fatalf("priority order broken: %+v %+v", first.FG, later.FG)
	}
	for _, st := range []draw.Style{first, later} {
		if st.Underline != draw.UnderlineCurly || st.UL != spelling.UL || st.Attr&draw.Bold == 0 {
			t.Fatalf("decoration must layer over the syntax style: %+v", st)
		}
	}
	if outside.Underline != draw.UnderlineNone || outside.FG != r.style(theme.Text).FG {
		t.Fatalf("undecorated cell = %+v", outside)
	}
	r.exec(SelectAll)
	selected := r.frame.CellAt(6, 0).Style
	if selected.BG != r.style(theme.Selection).BG || selected.Underline != draw.UnderlineCurly || selected.UL != spelling.UL || selected.FG != blue.FG {
		t.Fatalf("selection must only replace the background: %+v", selected)
	}
}

func TestCursorAtSoftWrapBoundaryStartsTheNextRow(t *testing.T) {
	r := newRig(t, "aaaa bbbb cccc dddd eeee", 21, 4, wrapped)
	r.buf.MoveTo(at(0, 20), false)
	r.draw()
	r.wantScreenCursor(0, 1)
	r.exec(CursorLeft)
	r.wantScreenCursor(19, 0)
}

func TestUnfocusedEditorHidesTheCursor(t *testing.T) {
	r := newRig(t, "abc", 10, 2, plain)
	frame := draw.NewFrame(10, 2, r.th, r.frame.Canvas().Icons())
	r.e.Draw(frame.Canvas(), false)
	if frame.Cursor().Visible {
		t.Fatal("cursor shown without focus")
	}
	if _, _, ok := r.e.CursorScreen(); !ok {
		t.Fatal("CursorScreen must still locate the cursor")
	}
}

func TestDrawOffsetCanvasReportsAbsoluteCoordinates(t *testing.T) {
	r := newRig(t, "abc\ndef", 10, 2, plain)
	frame := draw.NewFrame(30, 10, r.th, r.frame.Canvas().Icons())
	r.buf.MoveTo(at(1, 2), false)
	r.e.Draw(frame.Canvas().Sub(draw.Rect{X: 7, Y: 3, W: 10, H: 4}), true)
	if c := frame.Cursor(); c.X != 9 || c.Y != 4 {
		t.Fatalf("cursor = %+v", c)
	}
	if x, y, ok := r.e.CursorScreen(); !ok || x != 9 || y != 4 {
		t.Fatalf("CursorScreen = %d,%d,%v", x, y, ok)
	}
	if pos, onText := r.e.PosAtScreen(8, 3); pos != at(0, 1) || !onText {
		t.Fatalf("PosAtScreen = %+v %v", pos, onText)
	}
	if _, onText := r.e.PosAtScreen(12, 3); onText {
		t.Fatal("past the end of the line is not on text")
	}
}

func TestLargeDocumentStaysInstant(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 50000; i++ {
		sb.WriteString("Some *markdown* text with a [link](http://example.com) and `code` on every single line\n")
	}
	lo, hi := 1<<30, -1
	drawing := false
	start := time.Now()
	r := newRig(t, sb.String(), 80, 40, nil)
	r.e.SetHooks(Hooks{Decorate: func(line int) plugin.LineDecorations {
		if drawing {
			lo, hi = min(lo, line), max(hi, line)
		}
		return plugin.LineDecorations{}
	}})
	for i := 0; i < 100; i++ {
		r.e.Exec(CursorPageDown)
		lo, hi, drawing = 1<<30, -1, true
		r.draw()
		drawing = false
		top := r.e.ScrollTop()
		if lo < top || hi >= top+r.h {
			t.Fatalf("draw decorated lines %d..%d with the viewport at %d", lo, hi, top)
		}
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("too slow: %v", elapsed)
	}
	if !r.frame.Cursor().Visible || r.buf.Cursor().Line < 1900 {
		t.Fatalf("cursor at %+v", r.buf.Cursor())
	}
	if len(r.e.views) > maxCachedViews {
		t.Fatalf("layout cache grew to %d entries", len(r.e.views))
	}
	r.exec(CursorDocEnd)
	edited := time.Now()
	r.e.InsertText("x")
	r.draw()
	if elapsed := time.Since(edited); elapsed > 200*time.Millisecond {
		t.Fatalf("typing at the end of a large document took %v", elapsed)
	}
}

func TestLayoutCacheFollowsEdits(t *testing.T) {
	r := newRig(t, "one\ntwo\nthree", 20, 5, plain)
	r.buf.MoveTo(at(0, 0), false)
	r.exec(DeleteLine)
	if got := r.frame.PlainText(); !strings.HasPrefix(got, "two\nthree") {
		t.Fatalf("after deleting a line: %q", got)
	}
	r.e.InsertText("日")
	r.draw()
	if got := r.row(0); got != "日two" {
		t.Fatalf("after typing: %q", got)
	}
	r.wantScreenCursor(2, 0)
	r.exec(Undo, Undo)
	if got := r.frame.PlainText(); !strings.HasPrefix(got, "one\ntwo\nthree") {
		t.Fatalf("after undo: %q", got)
	}
}

func TestClipboardAndNoOpResults(t *testing.T) {
	r := newRig(t, "a\nb\nc", 20, 5, plain)
	if r.e.Exec(Undo) || r.e.Exec(CursorLeft) || r.e.Exec(ClearSelection) || r.e.Exec(MoveLineUp) {
		t.Fatal("actions that change nothing must return false")
	}
	r.buf.MoveTo(at(1, 1), false)
	if got := r.e.CopyText(); got != "b\n" {
		t.Fatalf("copy without selection = %q", got)
	}
	if got := r.e.CutText(); got != "b\n" || r.buf.Text() != "a\nc" {
		t.Fatalf("cut = %q, text %q", got, r.buf.Text())
	}
	r.e.Paste("x\r\ny\rz")
	if r.buf.Text() != "a\ncx\ny\nz" {
		t.Fatalf("paste = %q", r.buf.Text())
	}
	if !r.e.Exec(Undo) || r.buf.Text() != "a\nc" {
		t.Fatalf("paste must undo in one step, got %q", r.buf.Text())
	}
	if !r.e.Exec(Undo) || r.buf.Text() != "a\nb\nc" {
		t.Fatalf("cut must undo in one step, got %q", r.buf.Text())
	}
	r.buf.SetSelection(buffer.Selection{Anchor: at(0, 1), Head: at(1, 1)})
	if got := r.e.CutText(); got != "\nb" || r.buf.Text() != "a\nc" {
		t.Fatalf("cut selection = %q, text %q", got, r.buf.Text())
	}
	r.exec(SelectLine)
	r.wantSelection(at(0, 0), at(1, 0))
	r.exec(SelectLine)
	r.wantSelection(at(0, 0), at(1, 1))
}

func TestStackedDecorationsKeepUnderlineForegroundAndBackgroundFromDifferentLayers(t *testing.T) {
	r := newRig(t, "see teh link here", 30, 3, plain)
	link := draw.Style{FG: draw.RGB(120, 220, 255)}
	unreadable := draw.Style{FG: r.style(theme.FindMatch).BG}
	layers := []plugin.SpanDecoration{
		{Start: 4, End: 12, Role: theme.FindMatch, Priority: plugin.LayerSearch, KeepForeground: true},
		{Start: 4, End: 7, Role: theme.DiagSpelling, Priority: plugin.LayerSpelling},
		{Start: 4, End: 7, Role: theme.DiagGrammar, Priority: plugin.LayerGrammar},
		{Start: 4, End: 12, Style: &link, Priority: plugin.LayerMarkup},
		{Start: 13, End: 17, Role: theme.FindMatch, Priority: plugin.LayerSearch, KeepForeground: true},
		{Start: 13, End: 17, Style: &unreadable, Priority: plugin.LayerMarkup},
	}
	for _, order := range [][]int{{0, 1, 2, 3, 4, 5}, {5, 4, 3, 2, 1, 0}, {2, 0, 5, 1, 4, 3}} {
		r.e.SetHooks(Hooks{Decorate: func(int) plugin.LineDecorations {
			var spans []plugin.SpanDecoration
			for _, i := range order {
				spans = append(spans, layers[i])
			}
			return plugin.LineDecorations{Spans: spans}
		}})
		r.draw()
		match, spelling := r.style(theme.FindMatch), r.style(theme.DiagSpelling)
		typo, rest, clash := r.frame.CellAt(5, 0).Style, r.frame.CellAt(9, 0).Style, r.frame.CellAt(14, 0).Style
		if typo.BG != match.BG || typo.FG != link.FG || typo.Underline != spelling.Underline || typo.UL != spelling.UL {
			t.Fatalf("order %v: a misspelt link inside a find match takes the match background, the link colour and the spelling underline, got %+v", order, typo)
		}
		if rest.BG != match.BG || rest.FG != link.FG || rest.Underline != draw.UnderlineNone {
			t.Fatalf("order %v: the rest of the link keeps its colour on the match background, got %+v", order, rest)
		}
		if clash.BG != match.BG || clash.FG != match.FG {
			t.Fatalf("order %v: text that would be unreadable on the match background takes the match foreground, got %+v", order, clash)
		}
	}
}

func TestGutterShowsTheMostSevereMarkOverTheFindBand(t *testing.T) {
	r := newRig(t, "one\ntwo\nthree\nfour", 20, 5, nil)
	marks := map[int][]plugin.GutterMark{
		0: {{Glyph: "i", Role: theme.GutterInfo}, {Glyph: "!", Role: theme.GutterError}, {Glyph: "w", Role: theme.GutterWarning}},
		1: {{Glyph: "w", Role: theme.GutterWarning}, {Glyph: " ", Role: theme.FindMatch}, {Glyph: "i", Role: theme.GutterInfo}},
		2: {{Glyph: " ", Role: theme.FindMatch}, {Glyph: " ", Role: theme.FindMatchActive}},
		3: {{Glyph: "i", Role: theme.GutterInfo}},
	}
	for _, reversed := range []bool{false, true} {
		r.e.SetHooks(Hooks{Decorate: func(line int) plugin.LineDecorations {
			list := slices.Clone(marks[line])
			if reversed {
				slices.Reverse(list)
			}
			return plugin.LineDecorations{Gutter: list}
		}})
		r.draw()
		if c := r.frame.CellAt(0, 0); c.Text != "!" || c.Style.FG != r.style(theme.GutterError).FG {
			t.Fatalf("reversed=%v: an error outranks a warning and a note, got %q %+v", reversed, c.Text, c.Style)
		}
		if c := r.frame.CellAt(0, 1); c.Text != "w" || c.Style.BG != r.style(theme.FindMatch).BG {
			t.Fatalf("reversed=%v: the warning glyph sits on the find band, got %q %+v", reversed, c.Text, c.Style)
		}
		if c := r.frame.CellAt(0, 2); c.Style.BG != r.style(theme.FindMatchActive).BG {
			t.Fatalf("reversed=%v: the active match band outranks the plain one, got %+v", reversed, c.Style)
		}
		if c := r.frame.CellAt(0, 3); c.Text != "i" {
			t.Fatalf("reversed=%v: a lone note is shown, got %q", reversed, c.Text)
		}
	}
}
