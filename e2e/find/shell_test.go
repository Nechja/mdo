package find_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func (f *findRig) barRow(s *rig.Screen) int {
	f.t.Helper()
	_, y := f.locate(s, barMarker)
	return y
}

func (f *findRig) clickInBar(text string) {
	f.t.Helper()
	s := f.Screen()
	y := f.barRow(s)
	for _, hit := range s.FindAll(text) {
		if hit.Y == y {
			f.Click(hit.X+1, y)
			return
		}
	}
	f.t.Fatalf("%q is not in the bar:\n%s", text, s.Text())
}

func TestTabMovesThroughFieldsAndButtons(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.Press("tab")
	f.status("Match Case (Alt+C)")
	focused := f.bg(theme.ButtonFocused)
	f.label("Aa", func(c rig.Cell) bool { return c.Bg.Near(focused, 2) }, "focused")
	f.Press("space")
	f.pressed("Aa")
	f.WaitFor("[Aa]")
	f.WaitFor("1 of 8")
	f.SnapshotPNG("focused-pressed-toggle")
	f.Press("enter")
	f.released("Aa")
	f.WaitFor("1 of 9")
	f.Press("x", "delete", "ctrl+d")
	f.ExpectText("# Find Me")
	f.Press("shift+tab")
	f.cursorInField("fox")

	f.Press("shift+tab")
	f.status("Toggle Replace")
	f.Press("enter")
	f.WaitFor("Replace")
	f.Press("tab", "tab")
	f.Type("cat")
	f.cursorInField("cat")
	f.Press("shift+tab")
	f.cursorInField("fox")
	f.Press("tab", "tab", "tab", "tab", "tab", "tab")
	f.status("Previous Match (Shift+F3)")
	f.Press("enter")
	f.WaitFor("9 of 9")
	f.Press("right")
	f.status("Next Match (F3)")
	f.Press("space")
	f.WaitFor("1 of 9")
	f.Press("tab", "tab")
	f.status("Preserve Case (Alt+P)")
	f.Press("tab")
	f.status("Replace (Enter)")
	f.Press("enter")
	f.WaitFor("The quick brown cat jumps")
	f.Press("tab")
	f.status("Replace All (Alt+A)")
	f.Press("enter")
	f.WaitFor("Replaced 8 occurrences")
	f.Press("ctrl+z", "ctrl+z")
	f.WaitFor("The quick brown fox jumps")
	f.Press("shift+tab", "shift+tab", "shift+tab")
	f.status("Close (Esc)")
	f.Press("enter")
	f.barClosed()
	f.save(note)
}

func TestClickingTheEditorKeepsTheBarOpenAndMatchesFollowEdits(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.Click(f.x, f.y+8)
	f.status("Ln 9, Col 1")
	f.WaitFor("1 of 9")
	f.Type("fox ")
	f.WaitFor("fox Nothing to see")
	f.WaitFor("1 of 10")
	f.span(8, 0, 3, theme.FindMatch)
	f.Paste("fox ")
	f.WaitFor("fox fox Nothing to see")
	f.WaitFor("1 of 11")
	f.span(8, 4, 7, theme.FindMatch)
	f.Press("f3")
	f.WaitFor("11 of 11")
	f.status("Ln 10, Col 10")
	f.Press("ctrl+z", "ctrl+z", "ctrl+z")
	f.WaitFor("of 9")
	f.ExpectNoText("foxNothing")

	s := f.Screen()
	x, y := f.locate(s, barMarker)
	f.Click(x-12, y)
	f.cursorInField("fox")
	f.Press("end")
	f.Type("es")
	f.WaitFor("1 of 1")
	f.status("Ln 4, Col 25")

	f.Click(f.x, f.y+8)
	f.status("Ln 9, Col 1")
	f.Press("esc")
	f.barClosed()
	f.status("Ln 9, Col 1")
	f.cellNotBg(24, 3, theme.FindMatch)
	f.save(note)
}

func TestPasteAndClipboardKeysWorkInTheFindField(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.DoubleClick(f.x+36, f.y+2)
	f.status("4 selected")
	f.Press("ctrl+c")
	f.Press("ctrl+home")
	f.status("Ln 1, Col 1")
	f.openFind()
	f.Press("ctrl+a")
	f.Paste("quick")
	f.WaitFor("1 of 1")
	f.status("Ln 3, Col 5")
	f.Press("ctrl+a", "ctrl+v")
	f.cursorInField("lazy")
	f.status("Ln 3, Col 36")
	f.Press("ctrl+a", "ctrl+x")
	f.WaitGone("1 of 1")
	f.Type("f")
	f.Press("ctrl+v")
	f.cursorInField("flazy")
	f.WaitFor("No results")
	f.ExpectText("over the lazy dog")
}

func TestFindCommandsFromThePalette(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.DoubleClick(f.x+2, f.y+3)
	f.status("3 selected")
	f.runFromPalette("Use Selection for Find")
	f.status("Find: fox")
	f.runFromPalette("Find Next")
	f.status("Ln 4, Col 19")
	f.status("3 selected")
	f.ExpectNoText(barMarker)
	f.runFromPalette("Find Previous")
	f.status("Ln 4, Col 6")
	f.runFromPalette("Find Previous")
	f.status("Ln 3, Col 20")
	f.runFromPalette("Find: Replace")
	f.WaitFor(" All ")
	f.WaitFor("1 of 9")
	f.Press("esc")
	f.barClosed()
	f.runFromPalette("Find: Find")
	f.WaitFor("1 of 9")
	f.ExpectNoText(" All ")
	f.runFromPalette("Find Next")
	f.WaitFor("2 of 9")
	f.runFromPalette("Find Previous")
	f.WaitFor("1 of 9")
}

func TestFindCommandsFromTheEditMenu(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.DoubleClick(f.x+36, f.y+2)
	f.status("4 selected")
	f.runFromMenu("Use Selection for Find")
	f.status("Find: lazy")
	f.Press("ctrl+home")
	f.status("Ln 1, Col 1")
	f.runFromMenu("Find Next")
	f.status("Ln 3, Col 40")
	f.status("4 selected")
	f.runFromMenu("Find Previous")
	f.status("Ln 3, Col 40")
	f.runFromMenu("Find…")
	f.WaitFor("1 of 1")
	f.ExpectNoText(" All ")
	f.runFromMenu("Replace…")
	f.WaitFor(" All ")
	f.Type("eager")
	f.cursorInField("eager")
	s := f.Screen()
	for _, shortcut := range []string{"Ctrl+F", "Ctrl+R", "F3", "Shift+F3", "Ctrl+F3"} {
		if !strings.Contains(openEditMenu(f).Text(), shortcut) {
			t.Fatalf("the Edit menu does not show %s:\n%s", shortcut, s.Text())
		}
		f.Press("esc")
		f.WaitGone("Use Selection for Find")
	}
}

func openEditMenu(f *findRig) *rig.Screen {
	f.t.Helper()
	bar := f.Screen().Line(0)
	at := strings.Index(bar, " Edit ")
	f.Click(len([]rune(bar[:at]))+2, 0)
	return f.WaitFor("Use Selection for Find")
}

func TestFindNextWorksWithoutTheBar(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.Press("f3")
	f.WaitFor(barMarker)
	f.Type("fox")
	f.WaitFor("1 of 9")
	f.Press("esc")
	f.barClosed()
	f.status("Ln 3, Col 20")
	f.Press("f3")
	f.status("Ln 4, Col 6")
	f.cellBg(2, 3, theme.Selection)
	f.Press("f3", "f3")
	f.status("Ln 4, Col 28")
	f.Press("shift+f3")
	f.status("Ln 4, Col 19")
	f.Press("ctrl+end")
	f.status("Ln 11, Col 1")
	f.Press("f3")
	f.status("Ln 3, Col 20")
	f.Press("shift+f3")
	f.status("Ln 10, Col 13")
	f.ExpectNoText(barMarker)

	f.DoubleClick(f.x+36, f.y+2)
	f.status("4 selected")
	f.Press("ctrl+f3")
	f.status("Find: lazy")
	f.Press("ctrl+home", "f3")
	f.status("Ln 3, Col 40")
	f.Press("ctrl+home")
	f.Click(f.x+1, f.y+4)
	f.status("Ln 5, Col 1")
	f.Press("ctrl+f3")
	f.Press("f3")
	f.status("Ln 3, Col 40")
}

func TestFindIsDisabledOnTheWelcomeTab(t *testing.T) {
	t.Parallel()
	tm := harness.Start(t, harness.Launch{Cmd: binary, Args: []string{"--theme", darkTheme}})
	tm.WaitFor("Start")
	tm.Press("ctrl+f", "ctrl+r", "f3", "shift+f3", "ctrl+f3")
	f := &findRig{Term: tm, t: t, theme: mustTheme(t, darkTheme)}
	s := openEditMenu(f)
	disabled := f.fg(theme.MenuItemDisabled)
	for _, title := range []string{"Find Next", "Find Previous", "Replace", "Use Selection for Find"} {
		x, y := f.locate(s, title)
		if got := s.Cell(x, y).Fg; !got.Near(disabled, 2) {
			t.Fatalf("%s is drawn %v on the welcome tab, want the disabled colour %v", title, got, disabled)
		}
	}
	x, y := f.locate(s, "Replace")
	tm.Click(x, y)
	tm.Press("esc")
	tm.WaitGone("Use Selection for Find")
	tm.ExpectNoText(barMarker)
	tm.ExpectText("Start")
}

func mustTheme(t testing.TB, id string) *theme.Theme {
	t.Helper()
	th, ok := theme.NewRegistry().Get(id)
	if !ok {
		t.Fatalf("no theme %s", id)
	}
	return th
}

func TestTheBarFollowsTheActiveDocumentAndClosesWithoutOne(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.Press("ctrl+n")
	f.WaitFor("Untitled-1")
	f.WaitFor("No results")
	f.Press("ctrl+pgdown")
	f.WaitFor("9 found")
	f.span(3, 2, 5, theme.FindMatch)
	f.Press("enter")
	f.WaitFor("of 9")
	cols, _ := f.Screen().Size()
	f.Click(cols-2, 0)
	f.WaitFor("Start")
	f.barClosed()
}

func TestTheBarMovesAwayFromAMatchItWouldCover(t *testing.T) {
	t.Parallel()
	text := "# Heading " + strings.Repeat("filler ", 8) + "needle\n\n" + strings.Repeat("plain line\n", 6) + "needle below\n"
	f := open(t, text, setup{})
	top := f.barRow(f.openFind())
	if top > f.y+1 {
		t.Fatalf("the bar opens on row %d, want the top of the editor at row %d", top, f.y)
	}
	f.Type("needle")
	f.WaitFor("1 of 2")
	f.span(0, 66, 72, theme.FindMatchActive)
	_, rows := f.Screen().Size()
	f.WaitForFunc("the bar to dock at the bottom", func(s *rig.Screen) bool {
		_, y, ok := s.Find(barMarker)
		return ok && y > rows-6
	})
	f.cursorInField("needle")
	f.SnapshotPNG("docked-bottom")
	f.Press("enter")
	f.WaitFor("2 of 2")
	f.span(8, 0, 6, theme.FindMatchActive)
	f.Press("esc")
	f.barClosed()
	if again := f.barRow(f.openFind()); again != top {
		t.Fatalf("the bar reopens on row %d, want row %d", again, top)
	}
}

func largeDocument(lines int) string {
	var b strings.Builder
	for i := 1; i <= lines; i++ {
		if i%100 == 1 {
			fmt.Fprintf(&b, "## Section %05d\n", i)
			continue
		}
		fmt.Fprintf(&b, "Line %05d of the **large** document, with *some* markdown.\n", i)
	}
	return b.String()
}

func TestFindStaysResponsiveInAFiftyThousandLineDocument(t *testing.T) {
	t.Parallel()
	const lines = 50000
	f := open(t, largeDocument(lines), setup{})
	f.openFind()
	began := time.Now()
	f.Type("large")
	f.WaitFor("1 of 9999+")
	f.Press("enter")
	f.WaitFor("2 of 9999+")
	f.status("Ln 3, Col 21")
	f.span(1, 20, 25, theme.FindMatch)
	f.Press("ctrl+a")
	f.Type("Line 49999")
	f.WaitFor("1 of 1")
	f.status("Ln 49999, Col 1")
	f.Press("shift+f3")
	f.WaitFor("1 of 1")
	if took := time.Since(began); took > 6*time.Second {
		t.Fatalf("searching a %d-line document took %v", lines, took)
	}
	f.SnapshotPNG("large")

	f.Press("ctrl+a")
	f.Type("Section")
	f.WaitFor("of 500")
	f.openReplace()
	f.Type("Part")
	f.Press("alt+a")
	f.WaitFor("Replaced 500 occurrences")
	f.WaitFor("No results")
	f.Press("ctrl+z")
	f.WaitFor("500 found")
	f.Press("esc")
	f.barClosed()
}

func TestFindRevealsMatchesOnLongAndWrappedLines(t *testing.T) {
	t.Parallel()
	text := "start\n" + strings.Repeat("word ", 400) + "needle tail\nend\n"
	for name, wrap := range map[string]string{"wrapped": "true", "unwrapped": "false"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := open(t, text, setup{Launch: harness.Launch{Config: "[editor]\nsoft_wrap = " + wrap + "\n"}})
			f.search("needle")
			f.WaitFor("1 of 1")
			active := f.bg(theme.FindMatchActive)
			f.WaitForFunc("the match on the long line to be visible and active", func(s *rig.Screen) bool {
				for _, at := range s.FindAll("needle") {
					if s.Cell(at.X, at.Y).Bg.Near(active, 2) && s.Cell(at.X+5, at.Y).Bg.Near(active, 2) {
						return true
					}
				}
				return false
			})
			f.status("Ln 2, Col 2001")
			f.SnapshotPNG("long-line-" + name)
		})
	}
}

func TestTheBarFitsATinyTerminalAndSurvivesResizing(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{Launch: harness.Launch{Cols: 60, Rows: 16}})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.openReplace()
	f.Type("cat")
	s := f.WaitFor(" All ")
	for _, part := range []string{"Aa", "ab", ".*", "≡", "▲", "▼", "×", " Replace ", "1 of 9"} {
		f.locate(s, part)
	}
	f.SnapshotPNG("tiny")

	f.Resize(100, 30)
	f.WaitForFunc("the bar to follow the wider editor", func(s *rig.Screen) bool {
		hits := s.FindAll("×")
		return len(hits) == 2 && hits[1].X > 60 && s.Contains("1 of 9") && s.Contains(" All ")
	})
	f.Resize(40, 12)
	f.WaitForFunc("the compact bar", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		hits := s.FindAll("×")
		return cols == 40 && len(hits) == 2 && hits[1].Y > 1 && s.CursorVisible
	})
	f.SnapshotPNG("compact")
	f.Press("shift+tab")
	f.Press("ctrl+a")
	f.Type("lazy")
	f.Press("enter")
	f.status("Ln 3, Col 36")
	f.Resize(24, 6)
	f.WaitForFunc("the smallest terminal", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		return cols == 24
	})
	f.Resize(120, 36)
	f.WaitFor("1 of 1")
	f.cursorInField("lazy")
	f.Press("esc")
	f.barClosed()
	f.status("4 selected")
}

func TestTheBarUsesOnlyAsciiWithAsciiIcons(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{Launch: harness.Launch{Env: []string{"MDO_ICONS=ascii"}}})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.openReplace()
	s := f.WaitFor(" All ")
	x, y := f.locate(s, barMarker)
	for _, row := range []int{y, y + 1} {
		cells := []rune(s.Line(row))
		left, right := x, x
		for cells[left] != '|' {
			left--
		}
		for cells[right] != '|' {
			right++
		}
		for _, r := range cells[left+1 : right] {
			if r > 127 {
				t.Fatalf("non-ASCII %q in the bar with ASCII icons: %q", r, string(cells[left+1:right]))
			}
		}
	}
	line := s.Line(y)
	for _, glyph := range []string{" ^ ", " v ", " x ", " = "} {
		if !strings.Contains(line, glyph) {
			t.Fatalf("the bar %q lacks %q", line, glyph)
		}
	}
	f.clickInBar(" ^ ")
	f.WaitFor("9 of 9")
	f.clickInBar(" v ")
	f.WaitFor("1 of 9")
	f.SnapshotPNG("ascii")
	f.clickInBar(" x ")
	f.barClosed()
}

func TestFindColoursInALightTheme(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{theme: lightTheme})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.Press("enter")
	f.WaitFor("2 of 9")
	f.span(3, 2, 5, theme.FindMatchActive)
	f.span(3, 15, 18, theme.FindMatch)
	f.span(2, 16, 19, theme.FindMatch)
	f.cellBg(0, 4, theme.EditorBG)
	s := f.Screen()
	input := f.bg(theme.Input)
	if got := s.Cell(s.Cursor.X, s.Cursor.Y).Bg; !got.Near(input, 2) {
		t.Fatalf("the find field is drawn on %v, want the input colour %v", got, input)
	}
	f.Press("alt+c", "alt+w")
	f.pressed("Aa")
	f.pressed("ab")
	f.released(".*")
	f.Press("tab", "tab", "tab")
	focused := f.bg(theme.ButtonFocused)
	f.label(".*", func(c rig.Cell) bool { return c.Bg.Near(focused, 2) }, "focused")
	f.openReplace()
	f.SnapshotPNG("light")
	f.Press("shift+tab")
	f.Type("zzz")
	failure := f.fg(theme.GutterError)
	f.ExpectStyleAt("No results", func(c rig.Cell) bool { return c.Fg.Near(failure, 2) })
	f.SnapshotPNG("light-no-results")
}

func TestMenusTakeTheKeyboardWhileTheBarIsOpen(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.Press("alt+e")
	f.WaitFor("Use Selection for Find")
	f.Press("esc")
	f.WaitGone("Use Selection for Find")
	f.ExpectText("1 of 9")
	f.cursorInField("fox")
	f.Press("alt+e")
	f.WaitFor("Use Selection for Find")
	f.Type("ff")
	f.Press("enter")
	f.WaitGone("Use Selection for Find")
	f.WaitFor("2 of 9")
	f.cursorInField("fox")
}

func TestFindAndReplaceKeysMoveBetweenTheFields(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.Press("ctrl+r")
	f.WaitFor(" All ")
	f.Type("fox")
	f.WaitFor("1 of 9")
	f.Press("ctrl+r")
	f.Type("cat")
	f.cursorInField("cat")
	f.Press("ctrl+f")
	f.Type("dog")
	f.cursorInField("dog")
	f.WaitFor("1 of 1")
	f.ExpectText(" All ")
	f.Press("ctrl+r")
	f.Press("enter")
	f.WaitFor("over the lazy cat.")
	f.WaitFor("No results")
	f.Press("esc")
	f.barClosed()
	f.Press("ctrl+z")
	f.WaitFor("over the lazy dog.")
	f.openFind()
	f.ExpectNoText(" All ")
	f.save(note)
}

func TestFocusingTheSidebarTakesTheKeyboardFromTheBar(t *testing.T) {
	t.Parallel()
	f := open(t, note, setup{})
	f.search("fox")
	f.WaitFor("1 of 9")
	f.Press("ctrl+e")
	f.WaitForFunc("the bar to give up the cursor", func(s *rig.Screen) bool {
		return !s.CursorVisible || s.Cursor.Y != f.barRow(s)
	})
	f.Type("zz")
	f.Press("ctrl+f")
	f.cursorInField("fox")
	f.ExpectNoText("foxzz")
	f.ExpectText("1 of 9")
}
