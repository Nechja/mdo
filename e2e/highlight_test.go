package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const highlightDoc = `---
title: Demo
---
# Heading one
## Heading two
### Heading three
plain **bold** *lean* ***both*** ~~gone~~ ` + "`code`" + ` end
[anchor](http://u.rl) and [[doc]] done
- [ ] open task
- [x] done task
> quoted words
| up | be |
|----|----|
` + "```go" + `
func main() { return "str" }
` + "```" + `
last
`

type cellStyle struct {
	fg, bg                           rig.Color
	bold, italic, strike, underlined bool
}

func (s cellStyle) String() string {
	return fmt.Sprintf("fg=%s bg=%s bold=%v italic=%v strike=%v underlined=%v", s.fg, s.bg, s.bold, s.italic, s.strike, s.underlined)
}

func (s cellStyle) matches(c rig.Cell) bool {
	if c.Content == " " && !s.strike && !s.underlined {
		return c.Bg == s.bg
	}
	return c.Fg == s.fg && c.Bg == s.bg && c.Bold == s.bold && c.Italic == s.italic && c.Strike == s.strike && c.Underlined() == s.underlined
}

func (s cellStyle) onBg(c theme.Color) cellStyle {
	s.bg = rigColor(c)
	return s
}

func layered(th *theme.Theme, roles ...theme.Role) cellStyle {
	base := th.On(theme.Text, theme.EditorBG)
	out := cellStyle{fg: rigColor(base.FG), bg: rigColor(base.BG)}
	for _, role := range roles {
		s := th.Style(role)
		if s.FG.IsSet() {
			out.fg = rigColor(s.FG)
		}
		if s.BG.IsSet() {
			out.bg = rigColor(s.BG)
		}
		out.bold = out.bold || s.Bold
		out.italic = out.italic || s.Italic
		out.strike = out.strike || s.Strike
		out.underlined = out.underlined || s.Underline != theme.UnderlineNone
	}
	return out
}

type quietTB struct{ testing.TB }

type quietFailure struct{}

func (quietTB) Helper() {}

func (quietTB) Fatalf(string, ...any) { panic(quietFailure{}) }

func (e *editorRig) settles(pred func(*rig.Screen) bool) (scr *rig.Screen, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, quiet := r.(quietFailure); !quiet {
				panic(r)
			}
			scr, ok = e.Screen(), false
		}
	}()
	return e.With(quietTB{e.t}).WaitForFunc("", pred, 3*time.Second), true
}

func (e *editorRig) expectCells(col, row, width int, want cellStyle) {
	e.t.Helper()
	bad := func(s *rig.Screen) (int, bool) {
		for i := 0; i < width; i++ {
			if c := s.Cell(e.x+col+i, e.y+row); c.Width > 0 && !want.matches(c) {
				return i, true
			}
		}
		return 0, false
	}
	scr, ok := e.settles(func(s *rig.Screen) bool {
		_, wrong := bad(s)
		return !wrong
	})
	if !ok {
		i, _ := bad(scr)
		e.t.Fatalf("cell (%d,%d) of the text area is %s, want %s\n%s", col+i, row, scr.Cell(e.x+col+i, e.y+row), want, scr.Dump())
	}
}

func (e *editorRig) expectWord(doc string, word string, want cellStyle) {
	e.t.Helper()
	for row, line := range strings.Split(doc, "\n") {
		if col := strings.Index(line, word); col >= 0 {
			e.expectCells(col, row, len(word), want)
			return
		}
	}
	e.t.Fatalf("the document has no %q", word)
}

func openThemedEditor(t *testing.T, id, content string, l launch) *editorRig {
	t.Helper()
	l.args = append(l.args, "--theme", id)
	return openEditor(t, content, l)
}

func TestHighlightMarkdownAgainstTheme(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"rainbow-dark", "paper", "high-contrast"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			th, ok := theme.NewRegistry().Get(id)
			if !ok {
				t.Fatalf("no theme %q", id)
			}
			e := openThemedEditor(t, id, highlightDoc, launch{})
			e.Press("ctrl+end", "up")
			e.status(17, 1)
			word := func(text string, roles ...theme.Role) {
				t.Helper()
				e.expectWord(highlightDoc, text, layered(th, roles...))
			}
			for level, text := range []string{"Heading one", "Heading two", "Heading three"} {
				role := theme.HeadingRole(level + 1)
				if !th.Style(role).Bold {
					t.Fatalf("theme %s does not make %s bold", id, role)
				}
				word(text, role)
			}
			e.expectCells(0, 3, 1, layered(th, theme.MDHeadingMarker))
			e.expectCells(0, 4, 2, layered(th, theme.MDHeadingMarker))
			e.expectCells(0, 5, 3, layered(th, theme.MDHeadingMarker))
			if h1, h2 := th.Style(theme.MDHeading1).FG, th.Style(theme.MDHeading2).FG; h1 == h2 {
				t.Fatalf("theme %s gives h1 and h2 the same colour", id)
			}

			word("plain")
			word("bold", theme.MDBold)
			word("lean", theme.MDItalic)
			word("both", theme.MDBoldItalic)
			word("gone", theme.MDStrikethrough)
			word("code", theme.MDInlineCode)
			word("**", theme.MDSyntaxMarker)
			for role, attr := range map[theme.Role]bool{
				theme.MDBold:          th.Style(theme.MDBold).Bold,
				theme.MDItalic:        th.Style(theme.MDItalic).Italic,
				theme.MDStrikethrough: th.Style(theme.MDStrikethrough).Strike,
			} {
				if !attr {
					t.Fatalf("theme %s: role %s lacks its attribute", id, role)
				}
			}
			if code := th.Style(theme.MDInlineCode); !code.BG.IsSet() || !code.FG.IsSet() {
				t.Fatalf("theme %s: inline code needs a foreground and a background", id)
			}

			word("anchor", theme.MDLinkText)
			word("http://u.rl", theme.MDLinkURL)
			word("doc", theme.MDWikilink)
			word("[ ]", theme.MDTaskUnchecked)
			word("[x]", theme.MDTaskChecked)
			word("done task", theme.MDTaskCheckedText)
			word("open task")
			e.expectCells(0, 8, 1, layered(th, theme.MDListMarker))
			e.expectCells(0, 10, 1, layered(th, theme.MDBlockquoteMarker))
			word("quoted words", theme.MDBlockquote)
			e.expectCells(0, 11, 1, layered(th, theme.MDTablePipe))
			e.expectCells(5, 11, 1, layered(th, theme.MDTablePipe))
			word("up", theme.MDTableHeader)
			word("|----|", theme.MDTableDelimiter)
			word("title", theme.MDFrontMatterKey)
			word("Demo", theme.MDFrontMatterValue)
			e.expectCells(0, 0, 3, layered(th, theme.MDFrontMatterFence))

			cols, _ := e.Screen().Size()
			rightEdge := cols - 2 - e.x
			block := th.Style(theme.MDCodeBlock).BG
			if !block.IsSet() || block == th.Style(theme.EditorBG).BG {
				t.Fatalf("theme %s: code blocks need their own background", id)
			}
			for row := 13; row <= 15; row++ {
				e.expectCells(rightEdge, row, 1, layered(th).onBg(block))
				e.expectCells(40, row, 1, layered(th).onBg(block))
			}
			e.expectCells(rightEdge, 12, 1, layered(th))
			e.expectCells(rightEdge, 16, 1, layered(th).onBg(th.Style(theme.CurrentLine).BG))
			word("func", theme.MDCodeBlock, theme.CodeKeyword)
			word("return", theme.MDCodeBlock, theme.CodeKeyword)
			word(`"str"`, theme.MDCodeBlock, theme.CodeString)
			word("main", theme.MDCodeBlock, theme.CodeFunction)
			e.expectCells(0, 13, 3, layered(th, theme.MDCodeBlock, theme.MDCodeFence))
			e.expectCells(3, 13, 2, layered(th, theme.MDCodeBlock, theme.MDCodeInfo))
			if kw, str := th.Style(theme.CodeKeyword).FG, th.Style(theme.CodeString).FG; kw == str {
				t.Fatalf("theme %s: keywords and strings share a colour", id)
			}

			current := th.Style(theme.CurrentLine).BG
			e.expectCells(0, 16, 4, layered(th).onBg(current))
			e.expectCells(0, 6, 5, layered(th))
			gutter := func(row int, role theme.Role) {
				t.Helper()
				want := rigColor(th.Style(role).FG)
				e.WaitForFunc(fmt.Sprintf("line number on row %d in the %s colour %s", row, role, want), func(s *rig.Screen) bool {
					return s.Cell(e.x-2, e.y+row).Fg == want
				})
			}
			gutter(16, theme.LineNumberActive)
			gutter(15, theme.LineNumber)
			gutter(0, theme.LineNumber)
			if th.Style(theme.LineNumberActive).FG == th.Style(theme.LineNumber).FG {
				t.Fatalf("theme %s: the active line number does not stand out", id)
			}
			e.SnapshotPNG("highlight")

			e.Press("ctrl+home", "down", "down", "down", "shift+down", "shift+down")
			e.expectSelected("3 lines, 29 chars")
			selection := th.Style(theme.Selection).BG
			e.expectWord(highlightDoc, "Heading one", layered(th, theme.MDHeading1).onBg(selection))
			e.expectWord(highlightDoc, "Heading two", layered(th, theme.MDHeading2).onBg(selection))
			e.expectCells(0, 3, 1, layered(th, theme.MDHeadingMarker).onBg(selection))
			e.expectCells(13, 3, 1, layered(th).onBg(selection))
			e.expectCells(14, 3, 1, layered(th))
			e.expectCells(0, 5, 3, layered(th, theme.MDHeadingMarker))
			gutter(5, theme.LineNumberActive)
			gutter(16, theme.LineNumber)
			e.Press("ctrl+a")
			e.expectWord(highlightDoc, "func", layered(th, theme.MDCodeBlock, theme.CodeKeyword).onBg(selection))
			e.expectWord(highlightDoc, "code", layered(th, theme.MDInlineCode).onBg(selection))
			e.SnapshotPNG("selected")
			quit(t, e.Term)
		})
	}
}

func TestHighlightShowWhitespace(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "a b\tc  \nnext\n", launch{config: "[editor]\nshow_whitespace = true\n"})
	e.Press("down")
	e.status(2, 1)
	faded := themeFg(theme.Whitespace)
	scr := e.WaitForFunc("whitespace glyphs", func(s *rig.Screen) bool {
		return s.Cell(e.x+1, e.y).Content == "·" && s.Cell(e.x+3, e.y).Content == "→"
	})
	for _, x := range []int{1, 3, 5, 6} {
		if c := scr.Cell(e.x+x, e.y); c.Fg != faded {
			t.Fatalf("whitespace glyph at cell %d is %s, want the whitespace colour %s", x, c, faded)
		}
	}
	if got := e.textOf(scr, 0); got != "a·b→c··" {
		t.Fatalf("row with visible whitespace = %q", got)
	}
	if c := scr.Cell(e.x+4, e.y); c.Content != "c" || c.Fg != themeFg(theme.Text) {
		t.Fatalf("text after the tab is %s", c)
	}
	e.Press("up", "end")
	e.at(1, 8, 7, 0)
	e.Type(" ")
	e.expectRow(0, "a·b→c···")
	e.expectSaved("a b\tc   \nnext\n")
	quit(t, e.Term)

	plain := openEditor(t, "a b\tc  \n", launch{})
	if got := plain.row(0); got != "a b c" {
		t.Fatalf("whitespace is drawn although show_whitespace is off: %q", got)
	}
	quit(t, plain.Term)
}

func TestHighlightWithoutLineNumbers(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "first\nsecond\n", launch{cols: 60, rows: 20, config: compactEditor + "[editor]\nline_numbers = false\n"})
	if e.x != 0 || e.y != 2 {
		t.Fatalf("text area starts at (%d,%d), want (0,2) without a gutter", e.x, e.y)
	}
	if got := e.Screen().Line(e.y + 1); got != "second" {
		t.Fatalf("row 1 = %q", got)
	}
	e.Click(3, e.y+1)
	e.at(2, 4, 3, 1)
	e.Drag(0, e.y, 2, e.y)
	e.expectSelected("2")
	quit(t, e.Term)
}

func TestHighlightCurrentLineCanBeTurnedOff(t *testing.T) {
	t.Parallel()
	on := openEditor(t, "first\nsecond\n", launch{})
	on.ExpectCellBg(on.x+20, on.y, themeBg(theme.CurrentLine))
	on.ExpectCellBg(on.x+20, on.y+1, themeBg(theme.EditorBG))
	on.Press("down")
	on.ExpectCellBg(on.x+20, on.y+1, themeBg(theme.CurrentLine))
	on.ExpectCellBg(on.x+20, on.y, themeBg(theme.EditorBG))
	on.Press("shift+right")
	on.expectSelected("1")
	on.ExpectCellBg(on.x+20, on.y+1, themeBg(theme.EditorBG))
	quit(t, on.Term)

	off := openEditor(t, "first\nsecond\n", launch{config: "[editor]\nhighlight_current_line = false\n"})
	off.ExpectCellBg(off.x+20, off.y, themeBg(theme.EditorBG))
	off.ExpectCellFg(off.x-2, off.y, themeFg(theme.LineNumberActive))
	quit(t, off.Term)
}

func TestHighlightCursorShapeSetting(t *testing.T) {
	t.Parallel()
	shapes := map[string]rig.CursorShape{"": rig.CursorBar, "block": rig.CursorBlock, "underline": rig.CursorUnderline}
	for name, want := range shapes {
		t.Run("shape-"+name, func(t *testing.T) {
			t.Parallel()
			config := ""
			if name != "" {
				config = fmt.Sprintf("cursor_shape = %q\n", name)
			}
			e := openEditor(t, "text\n", launch{config: config})
			e.WaitForFunc("cursor shape "+want.String(), func(s *rig.Screen) bool { return s.CursorVisible && s.CursorShape == want })
			quit(t, e.Term)
		})
	}
}
