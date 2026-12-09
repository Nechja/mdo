package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const mouseDoc = "hello world\n日本語 text\n\tTabbed\n\nend\none two three four\n"

func (e *editorRig) expectCopied(want string) {
	e.t.Helper()
	e.Press("ctrl+c")
	e.ExpectClipboard(want)
}

func (e *editorRig) barX() int {
	cols, _ := e.Screen().Size()
	return cols - 1
}

func (e *editorRig) height() int {
	_, rows := e.Screen().Size()
	return rows - e.y - 1
}

func (e *editorRig) expectThumb(first, last int) {
	e.t.Helper()
	x := e.barX()
	h := e.height()
	e.WaitForFunc(fmt.Sprintf("the scrollbar thumb on rows %d..%d", first, last), func(s *rig.Screen) bool {
		for y := 0; y < h; y++ {
			if (s.Cell(x, e.y+y).Content == "▐") != (y >= first && y <= last) {
				return false
			}
		}
		return true
	})
}

func TestMouseClickPlacesCursor(t *testing.T) {
	t.Parallel()
	e := openEditor(t, mouseDoc, launch{})
	e.Click(e.x+4, e.y)
	e.at(1, 5, 4, 0)
	e.Click(e.x+2, e.y+1)
	e.at(2, 2, 2, 1)
	e.Click(e.x+5, e.y+1)
	e.at(2, 4, 6, 1)
	e.Click(e.x+3, e.y+1)
	e.at(2, 3, 4, 1)
	e.Click(e.x+4, e.y+2)
	e.at(3, 2, 4, 2)
	e.Click(e.x+1, e.y+2)
	e.at(3, 1, 0, 2)
	e.Click(e.x+2, e.y+2)
	e.at(3, 2, 4, 2)
	e.Click(e.x+40, e.y)
	e.at(1, 12, 11, 0)
	e.Click(e.x+10, e.y+3)
	e.at(4, 1, 0, 3)
	e.Click(e.x+10, e.y+20)
	e.at(7, 1, 0, 6)
	e.Click(e.x+70, e.y+4)
	e.at(5, 4, 3, 4)
	e.Type("!")
	e.expectRow(4, "end!")
	e.expectSaved(strings.Replace(mouseDoc, "end", "end!", 1))
	quit(t, e.Term)
}

func TestMouseClickOnWrappedAndScrolledRows(t *testing.T) {
	t.Parallel()
	long := wrapWords()
	e := openCompactEditor(t, long+"\n- item "+long+"\n", "")
	e.Click(e.x+4, e.y+1)
	e.at(1, 57, 4, 1)
	e.Click(e.x+50, e.y+3)
	e.at(1, 160, 3, 3)
	e.Click(e.x, e.y+5)
	e.at(2, 52, 2, 5)
	e.Click(e.x+6, e.y+6)
	e.at(2, 108, 6, 6)
	e.Press("ctrl+home")
	e.at(1, 1, 0, 0)
	e.Press("alt+z")
	e.expectRow(1, "- item w01 w02 w03 w04 w05 w06 w07 w08 w09 w10 w11 w12")
	e.Wheel(e.x+3, e.y, 2, rig.Shift)
	e.expectRow(0, "2 w03 w04 w05 w06 w07 w08 w09 w10 w11 w12 w13 w14 w15")
	e.Click(e.x+10, e.y)
	e.at(1, 17, 10, 0)
	e.Click(e.x, e.y+1)
	e.at(2, 7, 0, 1)
	quit(t, e.Term)
}

func TestMouseShiftClickExtendsSelection(t *testing.T) {
	t.Parallel()
	e := openEditor(t, mouseDoc, launch{})
	e.Click(e.x+2, e.y)
	e.at(1, 3, 2, 0)
	e.Click(e.x+7, e.y, rig.Shift)
	e.expectSelected("5")
	e.expectSelectionBg(2, 0, 5)
	e.expectCopied("llo w")
	e.Click(e.x, e.y+1, rig.Shift)
	e.expectSelected("2 lines, 10 chars")
	e.expectCopied("llo world\n")
	e.Click(e.x, e.y, rig.Shift)
	e.expectSelected("2")
	e.expectCopied("he")
	e.at(1, 1, 0, 0)
	quit(t, e.Term)
}

func TestMouseDragSelects(t *testing.T) {
	t.Parallel()
	e := openEditor(t, mouseDoc, launch{})
	e.Drag(e.x, e.y, e.x+5, e.y)
	e.expectSelected("5")
	e.expectSelectionBg(0, 0, 5)
	e.expectNoSelectionBg(5, 0)
	e.expectCopied("hello")
	e.Drag(e.x+2, e.y+1, e.x+6, e.y)
	e.expectSelected("2 lines, 7 chars")
	e.at(1, 7, 6, 0)
	e.expectCopied("world\n日")
	e.Drag(e.x+6, e.y+2, e.x+60, e.y+5)
	e.expectCopied("bbed\n\nend\none two three four")
	e.Click(e.x+20, e.y+3)
	e.ExpectNoText("selected")
	quit(t, e.Term)
}

func TestMouseDoubleClickSelectsWordAndDragExtendsByWords(t *testing.T) {
	t.Parallel()
	e := openEditor(t, mouseDoc, launch{})
	e.DoubleClick(e.x+8, e.y)
	e.expectSelected("5")
	e.expectSelectionBg(6, 0, 5)
	e.expectNoSelectionBg(5, 0)
	e.expectCopied("world")
	e.at(1, 12, 11, 0)
	e.DoubleClick(e.x+2, e.y+1)
	e.expectCopied("日本語")
	e.Click(e.x+5, e.y+5)
	e.Drag(e.x+5, e.y+5, e.x+11, e.y+5)
	e.expectSelected("9")
	e.expectCopied("two three")
	e.Click(e.x+9, e.y+5)
	e.status(6, 10)
	e.Drag(e.x+9, e.y+5, e.x+1, e.y+5)
	e.expectSelected("13")
	e.expectCopied("one two three")
	e.at(6, 1, 0, 5)
	e.Click(e.x+15, e.y+5)
	e.Drag(e.x+15, e.y+5, e.x+8, e.y)
	e.expectCopied("world\n日本語 text\n\tTabbed\n\nend\none two three four")
	quit(t, e.Term)
}

func TestMouseTripleClickSelectsLine(t *testing.T) {
	t.Parallel()
	e := openEditor(t, mouseDoc, launch{})
	e.TripleClick(e.x+3, e.y)
	e.expectSelected("2 lines, 12 chars")
	e.expectSelectionBg(0, 0, 12)
	e.expectCopied("hello world\n")
	e.TripleClick(e.x+1, e.y+2)
	e.expectCopied("\tTabbed\n")
	e.Click(e.x+2, e.y+4)
	e.DoubleClick(e.x+2, e.y+4)
	e.expectCopied("end\n")
	e.Type("gone\n")
	e.expectRow(4, "gone")
	e.expectRow(5, "one two three four")
	e.expectSaved(strings.Replace(mouseDoc, "end", "gone", 1))
	quit(t, e.Term)
}

func TestMouseLineNumbersSelectLines(t *testing.T) {
	t.Parallel()
	e := openEditor(t, mouseDoc, launch{})
	e.Click(e.x-3, e.y+1)
	e.expectSelected("2 lines, 9 chars")
	e.expectSelectionBg(0, 1, 9)
	e.expectCopied("日本語 text\n")
	e.at(3, 1, 0, 2)
	e.Drag(e.x-3, e.y, e.x-3, e.y+2)
	e.expectCopied("hello world\n日本語 text\n\tTabbed\n")
	e.Drag(e.x-2, e.y+4, e.x-2, e.y+2)
	e.expectCopied("\tTabbed\n\nend\n")
	e.at(3, 1, 0, 2)
	e.Click(e.x-3, e.y)
	e.expectCopied("hello world\n")
	e.Click(e.x-3, e.y+4, rig.Shift)
	e.expectCopied("hello world\n日本語 text\n\tTabbed\n\nend\n")
	e.Click(e.x-4, e.y+5)
	e.expectCopied("one two three four\n")
	quit(t, e.Term)
}

func TestMouseWheelScrollsThreeLinesPerNotch(t *testing.T) {
	t.Parallel()
	e := openEditor(t, numberedLines(200), launch{})
	h := e.height()
	e.Wheel(e.x+5, e.y+5, 1)
	scr := e.expectRow(0, "line 4")
	if scr.CursorVisible {
		t.Fatal("the cursor is drawn although line 1 scrolled out of view")
	}
	e.status(1, 1)
	e.Wheel(e.x+5, e.y+5, 2)
	e.expectRow(0, "line 10")
	e.Wheel(e.x-2, e.y+5, -1)
	e.expectRow(0, "line 7")
	e.Wheel(e.x+5, e.y+5, -5)
	e.expectRow(0, "line 1")
	e.cursor(0, 0)
	e.Wheel(e.x+5, e.y+5, 100)
	e.expectRow(h-2, "line 200")
	e.expectRow(h-1, "")
	e.Wheel(e.x+5, e.y+5, -40)
	e.expectRow(0, fmt.Sprintf("line %d", 201-h+1-120))
	e.Type("x")
	e.expectRow(0, "xline 1")
	e.cursor(1, 0)
	e.expectSaved("x" + numberedLines(200))
	quit(t, e.Term)
}

func TestMouseWheelHonoursScrollSpeed(t *testing.T) {
	t.Parallel()
	e := openEditor(t, numberedLines(200), launch{config: "[editor]\nscroll_speed = 5\n"})
	e.Wheel(e.x+5, e.y+5, 1)
	e.expectRow(0, "line 6")
	e.Wheel(e.x+5, e.y+5, 2)
	e.expectRow(0, "line 16")
	e.Wheel(e.x+5, e.y+5, -1)
	e.expectRow(0, "line 11")
	e.Wheel(e.barX(), e.y+5, 1)
	e.expectRow(0, "line 16")
	e.Wheel(e.x-2, e.y+5, -2)
	e.expectRow(0, "line 6")
	quit(t, e.Term)
}

func TestMouseShiftWheelScrollsHorizontallyOnlyWithoutWrap(t *testing.T) {
	t.Parallel()
	long := wrapWords()
	e := openCompactEditor(t, long+"\n"+numberedLines(60), "")
	e.Wheel(e.x+5, e.y+5, 1, rig.Shift)
	e.expectRow(0, "w40")
	e.Wheel(e.x+5, e.y+5, -1, rig.Shift)
	e.expectRow(0, "w01 w02 w03 w04 w05 w06 w07 w08 w09 w10 w11 w12 w13")
	e.Press("alt+z")
	e.expectRow(1, "line 1")
	e.Wheel(e.x+5, e.y+5, 1, rig.Shift)
	e.expectRow(0, " w02 w03 w04 w05 w06 w07 w08 w09 w10 w11 w12 w13 w14 w")
	e.expectRow(1, "e 1")
	e.WheelH(e.x+5, e.y+5, 1)
	e.expectRow(1, "")
	e.expectRow(0, "2 w03 w04 w05 w06 w07 w08 w09 w10 w11 w12 w13 w14 w15")
	e.WheelH(e.x+5, e.y+5, 100)
	e.expectRow(0, long[106:])
	e.WheelH(e.x+5, e.y+5, -100)
	e.expectRow(1, "line 1")
	quit(t, e.Term)
}

func TestMouseScrollbarTrackPagesAndThumbDrags(t *testing.T) {
	t.Parallel()
	e := openEditor(t, numberedLines(200), launch{})
	if h := e.height(); h != 33 {
		t.Fatalf("editor is %d rows high, the thumb arithmetic below assumes 33", h)
	}
	bar := e.barX()
	e.expectThumb(0, 4)
	e.ExpectCellFg(bar, e.y, themeFg(theme.ScrollbarThumb))
	e.Click(bar, e.y+20)
	e.expectRow(0, "line 34")
	e.expectThumb(6, 10)
	e.Click(bar, e.y+21)
	e.expectRow(0, "line 67")
	e.expectThumb(11, 15)
	e.Click(bar, e.y+1)
	e.expectRow(0, "line 34")
	e.expectThumb(6, 10)
	e.Drag(bar, e.y+7, bar, e.y+15)
	e.expectRow(0, "line 85")
	e.expectThumb(14, 18)
	e.Drag(bar, e.y+16, bar, e.y+32)
	e.expectRow(0, "line 169")
	e.expectRow(31, "line 200")
	e.expectThumb(28, 32)
	e.Drag(bar, e.y+30, bar, e.y)
	e.expectRow(0, "line 1")
	e.expectThumb(0, 4)
	e.status(1, 1)
	e.cursor(0, 0)
	quit(t, e.Term)
}

func TestMouseDragBeyondEdgesAutoScrolls(t *testing.T) {
	t.Parallel()
	e := openEditor(t, numberedLines(200), launch{})
	_, rows := e.Screen().Size()
	topLine := func(s *rig.Screen) int {
		var n int
		fmt.Sscanf(e.textOf(s, 0), "line %d", &n)
		return n
	}
	e.MouseDown(e.x+2, e.y+5, rig.MouseLeft)
	e.status(6, 3)
	e.MouseMove(e.x+2, rows-1)
	e.WaitForFunc("the view to auto-scroll down past line 40", func(s *rig.Screen) bool { return topLine(s) > 40 })
	e.MouseUp(e.x+2, rows-1, rig.MouseLeft)
	rested := topLine(e.WaitStable(400 * time.Millisecond))
	if again := topLine(e.WaitStable(400 * time.Millisecond)); again != rested {
		t.Fatalf("the view kept scrolling after the button was released: line %d then %d", rested, again)
	}
	e.ExpectText("lines, ")
	e.Press("ctrl+c")
	e.WaitForFunc("the dragged selection on the clipboard", func(s *rig.Screen) bool {
		if len(s.Clipboard) == 0 {
			return false
		}
		text := s.Clipboard[len(s.Clipboard)-1].Text
		return strings.HasPrefix(text, "ne 6\nline 7\n") && strings.Contains(text, fmt.Sprintf("\nline %d\n", rested+10))
	})

	e.MouseDown(e.x+3, e.y+10, rig.MouseLeft)
	e.status(rested+10, 4)
	e.MouseMove(e.x+3, 0)
	e.WaitForFunc("the view to auto-scroll back to the top", func(s *rig.Screen) bool { return topLine(s) == 1 })
	e.status(1, 4)
	e.MouseUp(e.x+3, 0, rig.MouseLeft)
	e.Press("ctrl+c")
	e.WaitForFunc("the upward selection on the clipboard", func(s *rig.Screen) bool {
		text := s.Clipboard[len(s.Clipboard)-1].Text
		return strings.HasPrefix(text, "e 1\nline 2\n") && strings.HasSuffix(text, fmt.Sprintf("\nline %d\nlin", rested+9))
	})
	quit(t, e.Term)
}

func TestMouseContextMenuCutCopyPasteSelectAll(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "hello world\nsecond line\n", launch{})
	e.DoubleClick(e.x+7, e.y)
	e.expectSelected("5")
	e.RightClick(e.x+8, e.y)
	scr := e.ExpectText("Select All")
	for _, item := range []string{"Cut", "Copy", "Paste"} {
		if !scr.Contains(item) {
			t.Fatalf("context menu lacks %q:\n%s", item, scr.Text())
		}
	}
	e.expectSelected("5")
	e.SnapshotPNG("context-menu")
	e.ClickText("Copy")
	e.ExpectClipboard("world")
	e.ExpectNoText("Select All")
	e.expectSelected("5")

	e.RightClick(e.x+2, e.y+1)
	e.ExpectText("Select All")
	e.ExpectNoText("selected")
	e.status(2, 3)
	e.ClickText("Paste")
	e.expectRow(1, "seworldcond line")
	e.ExpectNoText("Select All")

	e.RightClick(e.x+30, e.y+1)
	e.ExpectText("Select All")
	e.Press("esc")
	e.ExpectNoText("Select All")
	e.status(2, 17)

	e.Press("shift+f10")
	e.ClickText("Select All")
	e.expectSelected("3 lines, 29 chars")
	e.RightClick(e.x+3, e.y)
	e.ExpectText("Select All")
	e.expectSelected("3 lines, 29 chars")
	e.ClickText("Cut")
	e.ExpectClipboard("hello world\nseworldcond line\n")
	e.expectRow(0, "")
	e.at(1, 1, 0, 0)
	e.expectSaved("")
	quit(t, e.Term)
}

func TestMouseDragPastRightEdgeAutoScrollsHorizontally(t *testing.T) {
	t.Parallel()
	long := wrapWords()[:99]
	e := openCompactEditor(t, long+"\nshort\n", "[editor]\nsoft_wrap = false\n")
	e.MouseDown(e.x+2, e.y, rig.MouseLeft)
	e.status(1, 3)
	e.MouseMove(e.barX(), e.y)
	e.WaitForFunc("the row to auto-scroll to its end", func(s *rig.Screen) bool {
		return strings.HasSuffix(e.textOf(s, 0), "w24 w25")
	})
	e.status(1, len(long)+1)
	e.MouseUp(e.barX(), e.y, rig.MouseLeft)
	e.expectCopied(long[2:])
	e.MouseDown(e.x+30, e.y, rig.MouseLeft)
	e.MouseMove(e.x-4, e.y)
	e.WaitForFunc("the row to auto-scroll back to its start", func(s *rig.Screen) bool {
		return strings.HasPrefix(e.textOf(s, 0), "w01 w02")
	})
	e.status(1, 1)
	e.MouseUp(e.x-4, e.y, rig.MouseLeft)
	e.expectRow(1, "short")
	quit(t, e.Term)
}

func TestMouseClickMovesFocusFromSidebarToEditor(t *testing.T) {
	t.Parallel()
	e := openEditor(t, "hello world\n", launch{})
	e.Press("ctrl+e")
	e.WaitForFunc("the editor cursor to hide while the sidebar has focus", func(s *rig.Screen) bool {
		return !s.CursorVisible || s.Cursor.X < e.x-5
	})
	e.Click(e.x+5, e.y)
	e.at(1, 6, 5, 0)
	e.Type(",")
	e.expectRow(0, "hello, world")
	e.expectSaved("hello, world\n")
	quit(t, e.Term)
}
