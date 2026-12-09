package e2e

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const movementDoc = "alpha beta gamma\n  indented line\nx\n\nthe last line here\n"

func numberedLines(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

func TestSelectCursorMovementKeys(t *testing.T) {
	t.Parallel()
	e := openEditor(t, movementDoc, launch{})
	e.Press("right", "right", "right")
	e.at(1, 4, 3, 0)
	e.Press("left")
	e.at(1, 3, 2, 0)
	e.Press("ctrl+right")
	e.at(1, 6, 5, 0)
	e.Press("ctrl+right")
	e.at(1, 11, 10, 0)
	e.Press("ctrl+left")
	e.at(1, 7, 6, 0)
	e.Press("end")
	e.at(1, 17, 16, 0)
	e.Press("right")
	e.at(2, 1, 0, 1)
	e.Press("left")
	e.at(1, 17, 16, 0)
	e.Press("home")
	e.at(1, 1, 0, 0)
	e.Press("left")
	e.at(1, 1, 0, 0)
	e.Press("ctrl+end")
	e.at(6, 1, 0, 5)
	e.Press("right", "down")
	e.at(6, 1, 0, 5)
	e.Press("ctrl+left")
	e.at(5, 15, 14, 4)
	e.Press("ctrl+home")
	e.at(1, 1, 0, 0)
	e.Press("up")
	e.at(1, 1, 0, 0)
	quit(t, e.Term)
}

func TestSelectSmartHomeToggles(t *testing.T) {
	t.Parallel()
	e := openEditor(t, movementDoc, launch{})
	e.Press("down", "end")
	e.at(2, 16, 15, 1)
	e.Press("home")
	e.at(2, 3, 2, 1)
	e.Press("home")
	e.at(2, 1, 0, 1)
	e.Press("home")
	e.at(2, 3, 2, 1)
	e.Press("end", "shift+home")
	e.expectSelected("13")
	e.expectSelectionBg(2, 1, 13)
	e.expectNoSelectionBg(1, 1)
	e.Press("shift+home")
	e.expectSelected("15")
	e.expectSelectionBg(0, 1, 15)
	quit(t, e.Term)
}

func TestSelectStickyColumnAcrossShortLines(t *testing.T) {
	t.Parallel()
	e := openEditor(t, movementDoc, launch{})
	e.Press("end")
	e.at(1, 17, 16, 0)
	e.Press("down")
	e.at(2, 16, 15, 1)
	e.Press("down")
	e.at(3, 2, 1, 2)
	e.Press("down")
	e.at(4, 1, 0, 3)
	e.Press("down")
	e.at(5, 17, 16, 4)
	e.Press("up", "up", "up", "up")
	e.at(1, 17, 16, 0)
	e.Press("down", "down", "left", "down", "down")
	e.at(5, 1, 0, 4)
	quit(t, e.Term)
}

func TestSelectPageKeys(t *testing.T) {
	t.Parallel()
	e := openEditor(t, numberedLines(200), launch{})
	_, rows := e.Screen().Size()
	page := rows - 3 - 1
	for i := 0; i < 9; i++ {
		e.Press("down")
	}
	e.at(10, 1, 0, 9)
	e.Press("pgdown")
	e.at(10+page, 1, 0, 9)
	e.expectRow(9, fmt.Sprintf("line %d", 10+page))
	e.Press("pgdown")
	e.at(10+2*page, 1, 0, 9)
	e.Press("pgup")
	e.at(10+page, 1, 0, 9)
	e.Press("pgup", "pgup")
	e.at(1, 1, 0, 0)
	e.Press("shift+pgdown")
	e.expectSelected(fmt.Sprintf("%d lines, %d chars", page+1, len(numberedLines(page))))
	e.status(page+1, 1)
	e.Press("shift+pgup")
	e.ExpectNoText("selected")
	e.status(1, 1)
	e.Press("ctrl+end")
	e.status(201, 1)
	e.Press("pgdown")
	e.status(201, 1)
	quit(t, e.Term)
}

func TestSelectShiftMovementTwins(t *testing.T) {
	t.Parallel()
	e := openEditor(t, movementDoc, launch{})
	e.Press("shift+right", "shift+right", "shift+right")
	e.expectSelected("3")
	e.at(1, 4, 3, 0)
	e.expectSelectionBg(0, 0, 3)
	e.expectNoSelectionBg(3, 0)
	e.Press("shift+left")
	e.expectSelected("2")
	e.expectNoSelectionBg(2, 0)
	e.Press("left")
	e.ExpectNoText("selected")
	e.at(1, 1, 0, 0)
	e.Press("shift+right", "shift+right", "right")
	e.ExpectNoText("selected")
	e.at(1, 3, 2, 0)

	e.Press("home", "ctrl+shift+right")
	e.expectSelected("5")
	e.Press("ctrl+shift+right")
	e.expectSelected("10")
	e.expectSelectionBg(0, 0, 10)
	e.Press("ctrl+shift+left")
	e.expectSelected("6")
	e.Press("esc")
	e.ExpectNoText("selected")
	e.at(1, 7, 6, 0)

	e.Press("shift+end")
	e.expectSelected("10")
	e.expectSelectionBg(6, 0, 10)
	e.expectNoSelectionBg(5, 0)
	e.expectNoSelectionBg(16, 0)
	e.Press("shift+home")
	e.expectSelected("6")
	e.expectSelectionBg(0, 0, 6)
	e.expectNoSelectionBg(6, 0)

	e.Press("esc", "home", "shift+down")
	e.expectSelected("2 lines, 17 chars")
	e.expectSelectionBg(0, 0, 17)
	e.expectNoSelectionBg(17, 0)
	e.expectNoSelectionBg(0, 1)
	e.Press("shift+up")
	e.ExpectNoText("selected")

	e.Press("ctrl+shift+end")
	e.expectSelected(fmt.Sprintf("6 lines, %d chars", len(movementDoc)))
	e.at(6, 1, 0, 5)
	e.expectSelectionBg(0, 3, 1)
	e.Press("esc", "ctrl+shift+home")
	e.expectSelected(fmt.Sprintf("6 lines, %d chars", len(movementDoc)))
	e.at(1, 1, 0, 0)
	quit(t, e.Term)
}

func TestSelectVerticalSelectionKeepsStickyColumn(t *testing.T) {
	t.Parallel()
	e := openEditor(t, movementDoc, launch{})
	e.Press("end", "shift+down", "shift+down", "shift+down", "shift+down")
	e.at(5, 17, 16, 4)
	e.expectSelected("5 lines, 36 chars")
	e.Press("ctrl+c")
	e.ExpectClipboard("\n  indented line\nx\n\nthe last line he")
	quit(t, e.Term)
}

func TestSelectAllAndTypeOver(t *testing.T) {
	t.Parallel()
	e := openEditor(t, movementDoc, launch{})
	e.Press("ctrl+a")
	e.expectSelected(fmt.Sprintf("6 lines, %d chars", len(movementDoc)))
	e.expectSelectionBg(0, 0, 17)
	e.expectSelectionBg(0, 3, 1)
	e.Press("ctrl+c")
	e.ExpectClipboard(movementDoc)
	e.Type("gone")
	e.ExpectNoText("selected")
	e.expectRow(0, "gone")
	e.at(1, 5, 4, 0)
	e.expectSaved("gone\n")
	quit(t, e.Term)
}

func TestSelectLineCommandGrowsByLines(t *testing.T) {
	t.Parallel()
	e := openEditor(t, movementDoc, launch{})
	e.Press("right", "right", "ctrl+l")
	e.expectSelected("2 lines, 17 chars")
	e.at(2, 1, 0, 1)
	e.Press("ctrl+c")
	e.ExpectClipboard("alpha beta gamma\n")
	e.Press("shift+down", "ctrl+l")
	e.expectSelected("4 lines, 35 chars")
	e.Press("ctrl+c")
	e.ExpectClipboard("alpha beta gamma\n  indented line\nx\n")
	quit(t, e.Term)
}

const compactEditor = "[sidebar]\nvisible = false\n"

func wrapWords() string {
	words := make([]string, 40)
	for i := range words {
		words[i] = fmt.Sprintf("w%02d", i+1)
	}
	return strings.Join(words, " ")
}

func openCompactEditor(t *testing.T, content, config string) *editorRig {
	t.Helper()
	e := openEditor(t, content, launch{cols: 60, rows: 20, config: compactEditor + config})
	if e.x != 5 || e.y != 2 {
		t.Fatalf("text area starts at (%d,%d), want (5,2)", e.x, e.y)
	}
	return e
}

func TestSelectWrappedRowsMoveByDisplayRow(t *testing.T) {
	t.Parallel()
	long := wrapWords()
	e := openCompactEditor(t, "short\n"+long+"\n- item "+long+"\nend\n", "")
	e.expectRow(1, "w01 w02 w03 w04 w05 w06 w07 w08 w09 w10 w11 w12 w13")
	e.expectRow(2, "w14 w15 w16 w17 w18 w19 w20 w21 w22 w23 w24 w25 w26")
	e.expectRow(4, "w40")
	e.expectRow(5, "- item w01 w02 w03 w04 w05 w06 w07 w08 w09 w10 w11")
	e.expectRow(6, "  w12 w13 w14 w15 w16 w17 w18 w19 w20 w21 w22 w23 w24")
	e.expectRow(8, "  w38 w39 w40")
	e.expectRow(9, "end")
	if n := e.Screen().Line(e.y + 2)[:5]; strings.TrimSpace(n) != "" {
		t.Fatalf("a continuation row shows %q in the gutter", n)
	}

	e.Press("down")
	e.at(2, 1, 0, 1)
	e.Press("down")
	e.at(2, 53, 0, 2)
	e.Press("down", "down")
	e.at(2, 157, 0, 4)
	e.Press("down")
	e.at(3, 1, 0, 5)
	e.Press("down")
	e.at(3, 52, 2, 6)
	e.Press("down")
	e.at(3, 104, 2, 7)
	e.Press("down", "down")
	e.at(4, 1, 0, 9)
	e.Press("up")
	e.at(3, 156, 2, 8)
	e.Press("end")
	e.at(3, 167, 13, 8)
	e.Press("up")
	e.at(3, 115, 13, 7)
	e.Press("up", "up", "up")
	e.at(2, 160, 3, 4)
	e.Press("up")
	e.at(2, 118, 13, 3)
	quit(t, e.Term)
}

func TestSelectWrappedHomeEndWorkPerDisplayRow(t *testing.T) {
	t.Parallel()
	long := wrapWords()
	e := openCompactEditor(t, "short\n"+long+"\n- item "+long+"\nend\n", "")
	e.Press("down", "down", "right", "right")
	e.at(2, 55, 2, 2)
	e.Press("end")
	e.at(2, 104, 51, 2)
	e.Press("end")
	e.at(2, 160, 3, 4)
	e.Press("home")
	e.at(2, 157, 0, 4)
	e.Press("home")
	e.at(2, 1, 0, 1)
	e.Press("shift+end")
	e.expectSelected("51")
	e.expectSelectionBg(0, 1, 51)
	e.expectNoSelectionBg(0, 2)
	e.Press("shift+down")
	e.expectSelected("103")
	e.expectSelectionBg(0, 2, 51)
	e.Press("esc", "home", "down", "down", "down", "down", "down")
	e.at(3, 104, 2, 7)
	e.Press("right", "home")
	e.at(3, 104, 2, 7)
	e.Press("home")
	e.at(3, 1, 0, 5)
	e.Press("down", "shift+home")
	e.expectSelected("51")
	quit(t, e.Term)
}

func TestSelectTypingInsideWrappedLineRewraps(t *testing.T) {
	t.Parallel()
	long := wrapWords()
	e := openCompactEditor(t, long+"\nend\n", "")
	e.Press("down")
	e.at(1, 53, 0, 1)
	e.Type("NEW ")
	e.expectRow(1, "NEW w14 w15 w16 w17 w18 w19 w20 w21 w22 w23 w24 w25")
	e.expectRow(2, "w26 w27 w28 w29 w30 w31 w32 w33 w34 w35 w36 w37 w38")
	e.expectRow(3, "w39 w40")
	e.expectRow(4, "end")
	e.at(1, 57, 4, 1)
	e.Press("end", "end")
	e.Type(" tail-that-is-long-enough-to-need-another-display-row-here")
	e.expectRow(4, "tail-that-is-long-enough-to-need-another-display-row-")
	e.expectRow(5, "here")
	e.cursor(4, 5)
	e.expectSaved(strings.Replace(long, "w14", "NEW w14", 1) + " tail-that-is-long-enough-to-need-another-display-row-here\nend\n")
	quit(t, e.Term)
}

func TestSelectToggleWrapWithAltZ(t *testing.T) {
	t.Parallel()
	long := wrapWords()
	e := openCompactEditor(t, "short\n"+long+"\nend\n", "")
	e.expectRow(5, "end")
	e.Press("down", "end", "end")
	e.at(2, 160, 3, 4)
	e.Press("alt+z")
	e.expectRow(2, "")
	e.status(2, 160)
	scr := e.cursor(49, 1)
	if got := e.textOf(scr, 1); got != "8 w29 w30 w31 w32 w33 w34 w35 w36 w37 w38 w39 w40" {
		t.Fatalf("scrolled row = %q", got)
	}
	if got := e.textOf(scr, 2); got != "" {
		t.Fatalf("the short line scrolled out of view shows %q", got)
	}
	e.Press("home")
	e.at(2, 1, 0, 1)
	e.expectRow(1, "w01 w02 w03 w04 w05 w06 w07 w08 w09 w10 w11 w12 w13 w1")
	e.expectRow(2, "end")
	e.Press("down")
	e.at(3, 1, 0, 2)
	e.Press("up", "end")
	e.cursor(49, 1)
	e.Press("alt+z")
	e.expectRow(5, "end")
	e.at(2, 160, 3, 4)
	quit(t, e.Term)
}

func TestSelectNoWrapScrollsHorizontallyWhileTyping(t *testing.T) {
	t.Parallel()
	e := openCompactEditor(t, "\nshort\n", "[editor]\nsoft_wrap = false\n")
	text := strings.Repeat("0123456789", 6)
	e.Type(text[:50])
	e.at(1, 51, 49, 0)
	e.expectRow(0, text[1:50])
	e.expectRow(1, "hort")
	e.Type(text[50:])
	e.at(1, 61, 49, 0)
	e.expectRow(0, text[11:])
	e.expectRow(1, "")
	e.Press("left")
	e.at(1, 60, 48, 0)
	for i := 0; i < 50; i++ {
		e.Press("left")
	}
	e.at(1, 10, 4, 0)
	e.expectRow(0, text[5:59])
	e.Press("home")
	e.at(1, 1, 0, 0)
	e.expectRow(0, text[:54])
	e.expectRow(1, "short")
	e.Press("shift+end")
	e.expectSelected("60")
	e.cursor(49, 0)
	e.expectSelectionBg(0, 0, 49)
	e.expectSaved(text + "\nshort\n")
	quit(t, e.Term)
}

func TestSelectNoWrapWideCharactersAtScrolledEdges(t *testing.T) {
	t.Parallel()
	e := openCompactEditor(t, "ab"+strings.Repeat("語", 40)+"\nshort\n", "[editor]\nsoft_wrap = false\n")
	e.expectRow(0, "ab"+strings.Repeat("語", 26))
	e.Wheel(e.x+10, e.y, 1, rig.Shift)
	scr := e.WaitForFunc("the row to scroll three cells", func(s *rig.Screen) bool {
		return !s.CursorVisible && s.Cell(e.x+1, e.y).Content == "語"
	})
	if c := scr.Cell(e.x, e.y); c.Content != " " || c.Width != 1 {
		t.Fatalf("left edge shows half a wide character: %s", c)
	}
	if c := scr.Cell(e.x+53, e.y); c.Content != " " || c.Width != 1 {
		t.Fatalf("right edge shows half a wide character: %s", c)
	}
	if c := scr.Cell(e.x+54, e.y); c.Content == "語" {
		t.Fatalf("a wide character spilled into the scrollbar column: %s", c)
	}
	if got := e.textOf(scr, 1); got != "rt" {
		t.Fatalf("second row scrolled to %q", got)
	}
	e.WheelH(e.x+10, e.y, -1)
	e.expectRow(0, "ab"+strings.Repeat("語", 26))
	e.cursor(0, 0)
	e.Press("end")
	e.at(1, 43, 49, 0)
	scr = e.Screen()
	if c := scr.Cell(e.x, e.y); c.Content != " " {
		t.Fatalf("left edge after End shows %s", c)
	}
	if c := scr.Cell(e.x+47, e.y); c.Content != "語" || c.Width != 2 {
		t.Fatalf("last character is %s", c)
	}
	e.Type("語")
	e.at(1, 44, 49, 0)
	e.Press("left", "left")
	e.at(1, 42, 45, 0)
	e.expectSaved("ab" + strings.Repeat("語", 41) + "\nshort\n")
	quit(t, e.Term)
}

func TestSelectScrollLineKeysLeaveTheCursorAlone(t *testing.T) {
	t.Parallel()
	e := openEditor(t, numberedLines(200), launch{})
	e.Press("down", "down", "down", "down", "down")
	e.at(6, 1, 0, 5)
	e.Press("ctrl+down", "ctrl+down")
	e.expectRow(0, "line 3")
	e.at(6, 1, 0, 3)
	e.Press("ctrl+up")
	e.expectRow(0, "line 2")
	e.at(6, 1, 0, 4)
	e.Press("ctrl+up", "ctrl+up", "ctrl+up")
	e.expectRow(0, "line 1")
	e.at(6, 1, 0, 5)
	for i := 0; i < 8; i++ {
		e.Press("ctrl+down")
	}
	scr := e.expectRow(0, "line 9")
	if scr.CursorVisible {
		t.Fatal("the cursor is drawn although its line scrolled out of view")
	}
	e.status(6, 1)
	e.Press("right")
	e.at(6, 2, 1, 3)
	e.expectRow(0, "line 3")
	quit(t, e.Term)
}
