package e2e

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const editorTheme = "rainbow-dark"

type editorRig struct {
	*rig.Term
	t    testing.TB
	x, y int
	dir  string
	path string
}

func openEditor(t testing.TB, content string, l launch) *editorRig {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "doc.md")
	writeFile(t, path, content)
	l.dir = dir
	l.args = append([]string{"--theme", editorTheme, "doc.md"}, l.args...)
	tm := start(t, l)
	scr := tm.WaitForFunc("the editor cursor at the start of the document", func(s *rig.Screen) bool {
		return s.CursorVisible && s.Contains("Ln 1, Col 1")
	})
	return &editorRig{Term: tm, t: t, x: scr.Cursor.X, y: scr.Cursor.Y, dir: dir, path: path}
}

func (e *editorRig) cursor(col, row int) *rig.Screen {
	e.t.Helper()
	return e.ExpectCursorAt(e.x+col, e.y+row)
}

func (e *editorRig) status(line, col int) *rig.Screen {
	e.t.Helper()
	return e.ExpectText(fmt.Sprintf("Ln %d, Col %d", line, col))
}

func (e *editorRig) at(line, col, cellX, cellY int) *rig.Screen {
	e.t.Helper()
	e.status(line, col)
	return e.cursor(cellX, cellY)
}

func (e *editorRig) row(y int) string {
	return e.textOf(e.Screen(), y)
}

func (e *editorRig) textOf(scr *rig.Screen, y int) string {
	cols, _ := scr.Size()
	return strings.TrimRight(scr.Region(e.x, e.y+y, cols-e.x-1, 1).Line(0), " ")
}

func (e *editorRig) expectRow(y int, want string) *rig.Screen {
	e.t.Helper()
	return e.WaitForFunc(fmt.Sprintf("editor row %d to be %q (it is %q)", y, want, e.row(y)), func(s *rig.Screen) bool {
		return e.textOf(s, y) == want
	})
}

func (e *editorRig) save() string {
	e.t.Helper()
	e.Press("ctrl+s")
	e.ExpectTitle("doc.md — MDO")
	return readFile(e.t, e.path)
}

func (e *editorRig) expectSaved(want string) {
	e.t.Helper()
	if got := e.save(); got != want {
		e.t.Fatalf("file on disk is %q, want %q", got, want)
	}
}

func (e *editorRig) expectSelected(summary string) *rig.Screen {
	e.t.Helper()
	return e.ExpectText(summary + " selected")
}

func (e *editorRig) expectSelectionBg(col, row, width int) {
	e.t.Helper()
	want := themeBg(theme.Selection)
	e.WaitForFunc(fmt.Sprintf("the selection background on %d cells from (%d,%d) of the text area", width, col, row), func(s *rig.Screen) bool {
		for i := 0; i < width; i++ {
			if c := s.Cell(e.x+col+i, e.y+row); c.Width > 0 && c.Bg != want {
				return false
			}
		}
		return true
	})
}

func (e *editorRig) expectNoSelectionBg(col, row int) {
	e.t.Helper()
	sel := themeBg(theme.Selection)
	e.WaitForFunc(fmt.Sprintf("cell (%d,%d) of the text area not to be selected", col, row), func(s *rig.Screen) bool {
		return s.Cell(e.x+col, e.y+row).Bg != sel
	})
}

func themeOf(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func rigColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func themeFg(role theme.Role) rig.Color { return rigColor(themeOf(editorTheme).Style(role).FG) }

func themeBg(role theme.Role) rig.Color { return rigColor(themeOf(editorTheme).Style(role).BG) }

func TestEditTypeASCII(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "", launch{})
	e.Type("Hello, world")
	e.expectRow(0, "Hello, world")
	e.at(1, 13, 12, 0)
	e.Type("!")
	e.at(1, 14, 13, 0)
	e.Press("enter")
	e.at(2, 1, 0, 1)
	e.Type("second line")
	e.expectRow(1, "second line")
	e.at(2, 12, 11, 1)
	e.expectSaved("Hello, world!\nsecond line\n")
	quit(t, e.Term)
}

func TestEditTypeAccentsAndCombiningMarks(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "", launch{})
	e.Type("café")
	e.expectRow(0, "café")
	e.at(1, 5, 4, 0)
	e.Type(" é")
	e.at(1, 7, 6, 0)
	e.Type("ä́z")
	e.at(1, 9, 8, 0)
	e.Press("left", "left")
	e.at(1, 7, 6, 0)
	e.Press("left")
	e.at(1, 6, 5, 0)
	e.Press("backspace")
	e.at(1, 5, 4, 0)
	e.expectSaved("cafééä́z\n")
	quit(t, e.Term)
}

func TestEditTypeCJKWide(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "", launch{})
	e.Type("日本語")
	e.expectRow(0, "日本語")
	e.at(1, 4, 6, 0)
	e.Type("ab")
	e.at(1, 6, 8, 0)
	e.Press("home", "right")
	e.at(1, 2, 2, 0)
	e.Press("right")
	e.at(1, 3, 4, 0)
	e.Type("한")
	e.expectRow(0, "日本한語ab")
	e.at(1, 4, 6, 0)
	e.Press("backspace", "backspace")
	e.expectRow(0, "日語ab")
	e.at(1, 2, 2, 0)
	e.expectSaved("日語ab\n")
	quit(t, e.Term)
}

func TestEditTypeEmojiClusters(t *testing.T) {
	t.Parallel()
	family := "👨‍👩‍👧"
	flag := "🇫🇷"
	e := openEditor(t, "", launch{})
	e.Type("a👍")
	e.at(1, 3, 3, 0)
	e.Type(family)
	e.at(1, 4, 5, 0)
	e.Type(flag)
	e.at(1, 5, 7, 0)
	e.Type("👋🏽z")
	e.at(1, 7, 10, 0)
	e.Press("left", "left")
	e.at(1, 5, 7, 0)
	e.Press("left")
	e.at(1, 4, 5, 0)
	e.Press("left")
	e.at(1, 3, 3, 0)
	e.Press("delete")
	e.at(1, 3, 3, 0)
	e.Press("right")
	e.at(1, 4, 5, 0)
	e.expectSaved("a👍" + flag + "👋🏽z\n")
	quit(t, e.Term)
}

func TestEditTabKeySoftAndHard(t *testing.T) {
	t.Parallel()
	soft := openEditor(t, "", launch{})
	soft.Type("ab")
	soft.Press("tab")
	soft.at(1, 5, 4, 0)
	soft.Type("c")
	soft.expectRow(0, "ab  c")
	soft.expectSaved("ab  c\n")
	quit(t, soft.Term)

	hard := openEditor(t, "", launch{config: "[editor]\nsoft_tabs = false\n"})
	hard.Type("ab")
	hard.Press("tab")
	hard.at(1, 4, 4, 0)
	hard.Type("c")
	hard.at(1, 5, 5, 0)
	hard.Press("tab")
	hard.at(1, 6, 8, 0)
	hard.Press("left")
	hard.at(1, 5, 5, 0)
	hard.Press("left", "left")
	hard.at(1, 3, 2, 0)
	hard.expectSaved("ab\tc\t\n")
	quit(t, hard.Term)
}

func TestEditBackspaceAndDeleteJoinLines(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "ab\ncd\n    deep\n", launch{})
	e.Press("end", "delete")
	e.expectRow(0, "abcd")
	e.at(1, 3, 2, 0)
	e.Press("backspace")
	e.expectRow(0, "acd")
	e.at(1, 2, 1, 0)
	e.Press("down", "home")
	e.at(2, 5, 4, 1)
	e.Press("backspace")
	e.expectRow(1, "deep")
	e.at(2, 1, 0, 1)
	e.Press("backspace")
	e.expectRow(0, "acddeep")
	e.at(1, 4, 3, 0)
	e.Press("ctrl+end", "delete", "ctrl+home", "backspace")
	e.at(1, 1, 0, 0)
	e.expectSaved("acddeep\n")
	quit(t, e.Term)
}

func TestEditDeleteWordsLegacyKeys(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "one two three\nfour, five\n", launch{keyboard: rig.KeyboardLegacy})
	e.Press("end", "ctrl+h")
	e.expectRow(0, "one two")
	e.at(1, 9, 8, 0)
	e.Press("ctrl+h")
	e.expectRow(0, "one")
	e.at(1, 5, 4, 0)
	e.Press("alt+backspace")
	e.at(1, 1, 0, 0)
	e.Press("ctrl+h")
	e.at(1, 1, 0, 0)
	e.Press("down", "home", "ctrl+delete")
	e.expectRow(1, ", five")
	e.Press("ctrl+delete")
	e.expectRow(1, " five")
	e.Press("alt+delete")
	e.at(2, 1, 0, 1)
	e.Press("up", "ctrl+delete")
	e.at(1, 1, 0, 0)
	e.expectSaved("\n")
	quit(t, e.Term)
}

func TestEditDeleteWordLeftKittyCtrlBackspace(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "one two three\n", launch{keyboard: rig.KeyboardKitty})
	e.Press("end", "ctrl+backspace")
	e.expectRow(0, "one two")
	e.Press("ctrl+shift+k")
	e.at(1, 1, 0, 0)
	e.expectSaved("")
	quit(t, e.Term)
}

func TestEditEnterKeepsIndentation(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "  nested\n", launch{})
	e.Press("end", "enter")
	e.at(2, 3, 2, 1)
	e.Type("child")
	e.Press("home", "home", "enter")
	e.at(3, 1, 0, 2)
	e.expectRow(1, "")
	e.expectRow(2, "  child")
	e.Press("ctrl+home", "right", "right", "right", "right", "enter")
	e.expectRow(0, "  ne")
	e.expectRow(1, "  sted")
	e.at(2, 3, 2, 1)
	e.expectSaved("  ne\n  sted\n\n  child\n")
	quit(t, e.Term)
}

func TestEditIndentOutdentSelectedLines(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "one\ntwo\nthree\nfour\n", launch{})
	e.Press("right", "shift+down", "shift+down")
	e.expectSelected("3 lines, 8 chars")
	e.Press("tab")
	e.expectRow(0, "    one")
	e.expectRow(1, "    two")
	e.expectRow(2, "    three")
	e.expectRow(3, "four")
	e.expectSelected("3 lines, 16 chars")
	e.Press("tab")
	e.expectRow(2, "        three")
	e.Press("shift+tab")
	e.expectRow(0, "    one")
	e.expectRow(2, "    three")
	e.Press("shift+tab", "shift+tab")
	e.expectRow(0, "one")
	e.expectRow(1, "two")
	e.expectRow(2, "three")
	e.expectSelected("3 lines, 8 chars")
	e.Press("esc", "ctrl+home", "shift+down", "tab")
	e.expectRow(0, "    one")
	e.expectRow(1, "two")
	e.Press("esc", "ctrl+end", "up", "end", "shift+tab")
	e.expectRow(3, "four")
	e.expectSaved("    one\ntwo\nthree\nfour\n")
	quit(t, e.Term)
}

func TestEditMoveAndDuplicateLines(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "one\ntwo\nthree\n", launch{})
	e.Press("right", "alt+down")
	e.expectRow(0, "two")
	e.expectRow(1, "one")
	e.at(2, 2, 1, 1)
	e.Press("alt+down")
	e.expectRow(2, "one")
	e.at(3, 2, 1, 2)
	e.Press("alt+up", "alt+up")
	e.expectRow(0, "one")
	e.at(1, 2, 1, 0)
	e.Press("alt+up")
	e.at(1, 2, 1, 0)
	e.Press("ctrl+d")
	e.expectRow(1, "one")
	e.expectRow(2, "two")
	e.at(2, 2, 1, 1)
	e.Press("down", "shift+down", "shift+right", "alt+up")
	e.expectRow(1, "two")
	e.expectRow(2, "three")
	e.expectRow(3, "one")
	e.expectSelected("2 lines, 5 chars")
	e.Press("alt+shift+down")
	e.expectRow(3, "two")
	e.expectRow(4, "three")
	e.expectRow(5, "one")
	e.expectSaved("one\ntwo\nthree\ntwo\nthree\none\n")
	quit(t, e.Term)
}

func TestEditUndoCoalescesTypedWords(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "", launch{})
	e.Type("hello brave world")
	e.expectRow(0, "hello brave world")
	e.Press("ctrl+z")
	e.expectRow(0, "hello brave")
	e.at(1, 12, 11, 0)
	e.Press("ctrl+z")
	e.expectRow(0, "hello")
	e.Press("ctrl+z")
	e.expectRow(0, "")
	e.ExpectTitle("doc.md — MDO")
	e.Press("ctrl+z")
	e.at(1, 1, 0, 0)
	e.Press("ctrl+y")
	e.expectRow(0, "hello")
	e.Press("ctrl+y", "ctrl+y")
	e.expectRow(0, "hello brave world")
	e.at(1, 18, 17, 0)
	e.Press("ctrl+y")
	e.expectRow(0, "hello brave world")
	e.Press("ctrl+z")
	e.expectRow(0, "hello brave")
	e.Type("!")
	e.Press("ctrl+y")
	e.expectRow(0, "hello brave!")
	e.expectSaved("hello brave!\n")
	quit(t, e.Term)
}

func TestEditUndoRestoresSelectionAndCursor(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "keep this text\n", launch{})
	e.Press("ctrl+right", "shift+ctrl+right")
	e.expectSelected("5")
	e.Press("delete")
	e.expectRow(0, "keep text")
	e.Press("ctrl+z")
	e.expectRow(0, "keep this text")
	e.expectSelected("5")
	e.expectSelectionBg(4, 0, 5)
	quit(t, e.Term)
}

func TestEditRedoKittyCtrlShiftZ(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "", launch{keyboard: rig.KeyboardKitty})
	e.Type("abc")
	e.expectRow(0, "abc")
	e.Press("ctrl+z")
	e.expectRow(0, "")
	e.Press("ctrl+shift+z")
	e.expectRow(0, "abc")
	e.at(1, 4, 3, 0)
	e.expectSaved("abc\n")
	quit(t, e.Term)
}

func TestEditCopyCutPasteSelection(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "alpha beta gamma\nsecond\n", launch{})
	e.Press("ctrl+right", "ctrl+shift+right")
	e.expectSelected("5")
	e.Press("ctrl+c")
	e.ExpectClipboard(" beta")
	e.Press("end", "ctrl+v")
	e.expectRow(0, "alpha beta gamma beta")
	e.at(1, 22, 21, 0)
	e.Press("home", "ctrl+shift+right", "ctrl+x")
	e.ExpectClipboard("alpha")
	e.expectRow(0, " beta gamma beta")
	e.at(1, 1, 0, 0)
	e.Press("down", "end", "ctrl+v", "ctrl+v")
	e.expectRow(1, "secondalphaalpha")
	e.Press("ctrl+z")
	e.expectRow(1, "secondalpha")
	e.Press("ctrl+z")
	e.expectRow(1, "second")
	e.Press("ctrl+z")
	e.expectRow(0, "alpha beta gamma beta")
	e.expectSaved("alpha beta gamma beta\nsecond\n")
	quit(t, e.Term)
}

func TestEditCopyCutWholeLineWithoutSelection(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "one\ntwo\nthree\n", launch{})
	e.Press("down", "right", "ctrl+c")
	e.ExpectClipboard("two\n")
	e.ExpectNoText("selected")
	e.Press("ctrl+x")
	e.expectRow(1, "three")
	e.status(2, 2)
	e.Press("ctrl+home", "ctrl+v")
	e.expectRow(0, "two")
	e.expectRow(1, "one")
	e.expectRow(2, "three")
	e.at(2, 1, 0, 1)
	e.Press("ctrl+end", "ctrl+x")
	e.ExpectClipboard("\n")
	e.expectSaved("two\none\nthree\n")
	quit(t, e.Term)
}

func TestEditBracketedPasteMultiLineIsOneUndoStep(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "start\n", launch{})
	e.Press("end")
	e.Paste(" one\n\ttwo\n  three [x](y)")
	e.expectRow(0, "start one")
	e.expectRow(1, "    two")
	e.expectRow(2, "  three [x](y)")
	e.at(3, 15, 14, 2)
	e.Press("ctrl+z")
	e.expectRow(0, "start")
	e.expectRow(1, "")
	e.at(1, 6, 5, 0)
	e.ExpectTitle("doc.md — MDO")
	e.Press("ctrl+y")
	e.expectRow(2, "  three [x](y)")
	e.expectSaved("start one\n\ttwo\n  three [x](y)\n")
	quit(t, e.Term)
}

func TestEditPasteReplacesSelection(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "replace me please\n", launch{})
	e.Press("ctrl+right", "ctrl+shift+right")
	e.Paste(" it")
	e.expectRow(0, "replace it please")
	e.at(1, 11, 10, 0)
	e.Press("ctrl+z")
	e.expectRow(0, "replace me please")
	e.expectSelected("3")
	quit(t, e.Term)
}

func TestEditPasteCRLFTextNormalisesToDocumentLineEnding(t *testing.T) {
	t.Parallel()
	lf := openEditor(t, "", launch{})
	lf.Paste("a\r\nb\rc\r\n")
	lf.expectRow(0, "a")
	lf.expectRow(1, "b")
	lf.expectRow(2, "c")
	lf.at(4, 1, 0, 3)
	lf.expectSaved("a\nb\nc\n")
	quit(t, lf.Term)

	crlf := openEditor(t, "x\r\ny\r\n", launch{})
	crlf.ExpectText("CRLF")
	crlf.Press("end")
	crlf.Paste("1\n2\r\n3")
	crlf.expectRow(0, "x1")
	crlf.expectRow(2, "3")
	crlf.expectSaved("x1\r\n2\r\n3\r\ny\r\n")
	quit(t, crlf.Term)
}

func TestEditPasteFiveThousandLines(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := 1; i <= 5000; i++ {
		fmt.Fprintf(&b, "pasted line %d with some **markdown** and `code`\n", i)
	}
	e := openEditor(t, "head\n", launch{})
	e.Press("ctrl+end")
	e.status(2, 1)
	began := time.Now()
	e.Paste(b.String())
	e.status(5002, 1)
	e.ExpectText("pasted line 5000 with some")
	if took := time.Since(began); took > 5*time.Second {
		t.Fatalf("pasting 5000 lines took %v", took)
	}
	e.Press("ctrl+s")
	e.ExpectTitle("doc.md — MDO")
	if got, want := readFile(t, e.path), "head\n"+b.String(); got != want {
		t.Fatalf("file has %d bytes, want %d", len(got), len(want))
	}
	e.Press("ctrl+z")
	e.status(2, 1)
	e.expectRow(0, "head")
	e.expectRow(1, "")
	e.Press("ctrl+z")
	e.status(2, 1)
	e.expectSaved("head\n")
	quit(t, e.Term)
}

func TestEditTypingReplacesSelectionAndEscKeepsText(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "abcdef\n", launch{})
	e.Press("right", "shift+right", "shift+right", "esc")
	e.ExpectNoText("selected")
	e.at(1, 4, 3, 0)
	e.Press("shift+left", "shift+left")
	e.Type("X")
	e.expectRow(0, "aXdef")
	e.at(1, 3, 2, 0)
	e.Press("shift+right", "backspace")
	e.expectRow(0, "aXef")
	e.Press("shift+right", "enter")
	e.expectRow(0, "aX")
	e.expectRow(1, "f")
	e.expectSaved("aX\nf\n")
	quit(t, e.Term)
}

func TestEditNarrowResizeKeepsCursorVisible(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 30)
	e := openEditor(t, long+"\n日本語日本語日本語日本語日本語日本語日本語\nlast\n", launch{})
	e.Press("end", "end")
	e.status(1, 151)
	e.Resize(30, 12)
	visible := func(what string) {
		t.Helper()
		e.WaitForFunc("the cursor inside the 30x12 editor after "+what, func(s *rig.Screen) bool {
			cols, rows := s.Size()
			return cols == 30 && s.CursorVisible && s.Cursor.X >= 5 && s.Cursor.X < 29 && s.Cursor.Y >= 2 && s.Cursor.Y < rows-1
		})
	}
	visible("resize")
	e.Type("typed at the narrow edge")
	e.status(1, 175)
	visible("typing")
	e.Press("alt+z")
	e.ExpectText("1  at the narrow edge")
	visible("no-wrap")
	e.Type(" more")
	e.status(1, 180)
	visible("typing in no-wrap")
	e.Press("down", "end")
	e.Type("語")
	e.status(2, 23)
	visible("typing a wide character at the edge")
	e.Press("home")
	e.status(2, 1)
	e.ExpectCursorAt(5, 3)
	e.Resize(24, 6)
	e.ExpectCursorAt(5, 3)
	e.Type("x")
	e.ExpectText("Ln 2, Col 2")
	e.ExpectCursorAt(6, 3)
	e.Resize(10, 4)
	e.ExpectText("Terminal")
	e.Resize(100, 30)
	e.ExpectText("last")
	e.Press("alt+z", "ctrl+end")
	e.Type("done")
	e.ExpectText("done")
	got := e.save()
	want := long + "typed at the narrow edge more\nx日本語日本語日本語日本語日本語日本語日本語語\nlast\ndone\n"
	if got != want {
		t.Fatalf("file on disk is %q, want %q", got, want)
	}
	quit(t, e.Term)
}

func TestEditControlAndInvalidBytesAreInertAndPreserved(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "ok\xff\xfeend\na\x1b[31mb\x07cd\nplain\n", launch{})
	scr := e.expectRow(1, "a�[31mb�cd")
	e.expectRow(0, "ok��end")
	text := themeFg(theme.Text)
	for x := 0; x < 10; x++ {
		if c := scr.Cell(e.x+x, e.y+1); c.Fg != text || c.Width != 1 {
			t.Fatalf("an escape sequence from the file reached the terminal: cell %d is %s", x, c)
		}
	}
	e.Press("right", "right", "right")
	e.at(1, 4, 3, 0)
	e.Press("right")
	e.at(1, 5, 4, 0)
	e.Press("backspace")
	e.expectRow(0, "ok�end")
	e.Press("end")
	e.Type("!")
	e.Press("down", "end", "left", "left", "left")
	e.at(2, 8, 7, 1)
	e.Press("delete")
	e.expectRow(1, "a�[31mbcd")
	e.expectSaved("ok\xffend!\na\x1b[31mbcd\nplain\n")
	quit(t, e.Term)
}
