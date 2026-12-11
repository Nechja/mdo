package deck

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const afterNewSlide = "# One\n\nalpha\n\n---\n\n## New slide\n\n---\n\n## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n"

func expectOps(t *testing.T, tm *rig.Term, want, context string) {
	t.Helper()
	tm.Press("ctrl+s")
	waitFile(t, filepath.Join(tm.Dir(), opsName), want, context)
}

func undo(t *testing.T, tm *rig.Term, context string) {
	t.Helper()
	tm.Press("ctrl+z")
	tm.WaitFor("Slide 1/3")
	expectOps(t, tm, opsSource, "undo after "+context)
}

func TestNewSlideByKeyMenuAndPalette(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	tm.Press("alt+shift+n")
	s := tm.WaitFor("Added slide 2")
	if !s.Contains("Slide 2/4") || !s.Contains("Ln 7, Col 13") {
		t.Fatalf("the new slide title should be selected:\n%s", s.Text())
	}
	tm.Type("Fresh")
	tm.WaitFor("## Fresh")
	expectOps(t, tm, strings.Replace(afterNewSlide, "New slide", "Fresh", 1), "alt+shift+n then typing")
	tm.Press("ctrl+z", "ctrl+z")
	tm.WaitFor("Slide 1/3")
	expectOps(t, tm, opsSource, "undo of typing and the new slide")

	clickMenu(t, tm, "Insert")
	s = tm.WaitFor("New Slide")
	if _, y := find(t, s, "New Slide"); !strings.Contains(s.Line(y), "Alt+Shift+N") {
		t.Fatalf("Insert menu does not show Alt+Shift+N: %q", s.Line(y))
	}
	tm.ClickText("New Slide")
	tm.WaitFor("Slide 2/4")
	expectOps(t, tm, afterNewSlide, "Insert > New Slide")
	undo(t, tm, "Insert > New Slide")

	goToLine(tm, 15)
	tm.WaitFor("Slide 3/3")
	runPalette(tm, "new slide", "Deck: New Slide")
	tm.WaitFor("Slide 4/4")
	expectOps(t, tm, opsSource+"\n---\n\n## New slide\n", "palette New Slide on the last slide")
	tm.Press("ctrl+z")
	tm.WaitFor("Slide 3/3")
	expectOps(t, tm, opsSource, "undo after the palette")
	quit(t, tm)
}

func deckMenu(t *testing.T, tm *rig.Term, item string) {
	t.Helper()
	clickMenu(t, tm, "Tools")
	tm.WaitFor("Deck")
	tm.ClickText("Deck")
	tm.WaitFor("Present from Current Slide")
	tm.ClickText(item)
	tm.WaitGone("Present from Current Slide")
}

func TestDuplicateDeleteAndMoveSlideCommands(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	goToLine(tm, 9)
	tm.WaitFor("Slide 2/3")

	runPalette(tm, "duplicate slide", "Deck: Duplicate Slide")
	tm.WaitFor("Duplicated slide 2")
	tm.WaitFor("Slide 3/4")
	expectOps(t, tm, "# One\n\nalpha\n\n---\n\n## Two\n\nbeta\n\n---\n\n## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n", "duplicate by palette")
	undo2 := func(context string) {
		t.Helper()
		tm.Press("ctrl+z")
		tm.WaitFor("/3")
		expectOps(t, tm, opsSource, "undo after "+context)
	}
	undo2("duplicate")

	goToLine(tm, 9)
	deckMenu(t, tm, "Duplicate Slide")
	tm.WaitFor("Slide 3/4")
	undo2("duplicate by menu")

	goToLine(tm, 9)
	runPalette(tm, "delete slide", "Deck: Delete Slide")
	tm.WaitFor("Deleted slide 2")
	tm.WaitFor("/2")
	expectOps(t, tm, "# One\n\nalpha\n\n---\n\n## Three\n\ngamma\n", "delete by palette")
	undo2("delete")

	goToLine(tm, 9)
	deckMenu(t, tm, "Delete Slide")
	tm.WaitFor("/2")
	undo2("delete by menu")

	goToLine(tm, 9)
	runPalette(tm, "move slide up", "Deck: Move Slide Up")
	tm.WaitFor("Moved slide 2 to 1")
	tm.WaitFor("Slide 1/3")
	expectOps(t, tm, "## Two\n\nbeta\n\n---\n\n# One\n\nalpha\n\n---\n\n## Three\n\ngamma\n", "move up by palette")
	runPalette(tm, "move slide up", "Deck: Move Slide Up")
	tm.ExpectText("Slide 1/3")
	undo2("move up")

	goToLine(tm, 9)
	deckMenu(t, tm, "Move Slide Down")
	tm.WaitFor("Moved slide 2 to 3")
	tm.WaitFor("Slide 3/3")
	expectOps(t, tm, "# One\n\nalpha\n\n---\n\n## Three\n\ngamma\n\n---\n\n## Two\n\nbeta\n", "move down by menu")
	deckMenu(t, tm, "Move Slide Down")
	tm.ExpectText("Slide 3/3")
	undo2("move down")
	quit(t, tm)
}

func TestDeleteTheOnlySlide(t *testing.T) {
	t.Parallel()
	solo := "---\ndeck: true\n---\n\n# Solo\n\ntext\n"
	tm := start(t, launch{files: map[string]string{"solo.md": solo}})
	tm.WaitFor("# Solo")
	runPalette(tm, "delete slide", "Deck: Delete Slide")
	tm.WaitGone("# Solo")
	runPalette(tm, "delete slide", "Deck: Delete Slide")
	tm.WaitFor("The only slide is already empty")
	tm.Press("ctrl+z")
	tm.WaitFor("# Solo")
	tm.Press("ctrl+s")
	waitFile(t, filepath.Join(tm.Dir(), "solo.md"), solo, "undo of deleting the only slide")
	quit(t, tm)
}

func TestSeparatorDecorationNamesTheSlide(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"rainbow-dark", "rainbow-light"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			tm := startTalk(t, launch{theme: id})
			th := themeNamed(id)
			s := tm.WaitFor("Slide 2 · Why plain text")
			tm.SnapshotPNG("write")
			x, y := find(t, s, "Slide 2 · Why plain text")
			if !strings.Contains(s.Line(y), "---  Slide 2 · Why plain text  ────") {
				t.Fatalf("separator line: %q", s.Line(y))
			}
			if c := s.Cell(x, y); c.Fg != rigColor(th.On(theme.TextMuted, theme.EditorBG).FG) {
				t.Fatalf("separator label colour %v", c.Fg)
			}
			ruleX := x + len([]rune("Slide 2 · Why plain text")) + 3
			if c := s.Cell(ruleX, y); c.Content != "─" || c.Fg != rigColor(th.On(theme.MDHorizontalRule, theme.EditorBG).FG) {
				t.Fatalf("separator rule cell %q %v", c.Content, c.Fg)
			}
			if strings.Contains(s.Line(2), "Slide 1") || strings.Contains(s.Line(8), "Slide") {
				t.Fatalf("front matter fences must not be decorated:\n%s", s.Text())
			}
			tm.Press("ctrl+end")
			s = tm.WaitFor("Slide 7 · Thank You")
			if !s.Contains("Slide 6 · 你好，世界 🌍") {
				t.Fatalf("CJK slide title annotation:\n%s", s.Text())
			}
			quit(t, tm)
		})
	}
}

func TestStatusSegmentOpensTheOverview(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	goToLine(tm, lineNumber(t, talkSource(t), "## Numbers add up"))
	s := tm.WaitFor("Slide 4/7")
	x, y := find(t, s, "Slide 4/7")
	tm.Click(x+2, y)
	s = tm.WaitFor("4 of 7")
	if !s.Contains("Overview") {
		t.Fatalf("clicking the status segment should open the overview:\n%s", s.Text())
	}
	tm.Press("right", "enter")
	tm.WaitFor("5 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 5/7")

	runPalette(tm, "slide overview", "Deck: Slide Overview")
	tm.WaitFor("5 of 7")
	tm.Press("esc")
	tm.WaitFor("5 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 5/7")
	deckMenu(t, tm, "Slide Overview")
	tm.WaitFor("5 of 7")
	tm.Press("esc", "esc")
	tm.WaitFor("Slide 5/7")
	quit(t, tm)
}

func openPanel(tm *rig.Term) *rig.Screen {
	runPalette(tm, "slides panel", "Deck: Slides Panel")
	return tm.WaitFor("+ New slide")
}

func TestSlidesPanelListsAndJumps(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	th := themeNamed("rainbow-dark")
	s := openPanel(tm)
	tm.SnapshotPNG("panel")
	for _, want := range []string{"1 One", "2 Two", "3 Three", "beta", "gamma"} {
		if !s.Contains(want) {
			t.Fatalf("panel lacks %q:\n%s", want, s.Text())
		}
	}
	selected := rigColor(th.Style(theme.SidebarItemSelected).BG)
	x, y := find(t, s, "1 One")
	_, y2 := find(t, s, "2 Two")
	if s.Cell(x, y).Bg != selected || s.Cell(x, y2).Bg == selected {
		t.Fatalf("the current slide is not highlighted in the panel")
	}

	tm.ClickText("3 Three")
	s = tm.WaitFor("Slide 3/3")
	tm.WaitFor("Ln 13, Col 1")
	x, y = find(t, s, "3 Three")
	tm.WaitForFunc("slide 3 to be highlighted", func(s *rig.Screen) bool { return s.Cell(x, y).Bg == selected })
	tm.Type("X")
	tm.WaitFor("X## Three")
	tm.Press("ctrl+z")
	tm.WaitFor("ops.md ×")

	runPalette(tm, "focus slides", "Deck: Focus Slides Panel")
	tm.Press("up")
	tm.Press("enter")
	tm.WaitFor("Slide 2/3")
	tm.WaitFor("Ln 7, Col 1")
	tm.Type("Y")
	tm.WaitFor("Y## Two")
	tm.Press("ctrl+z")
	tm.WaitFor("ops.md ×")

	runPalette(tm, "focus slides", "Deck: Focus Slides Panel")
	tm.Press("home", "enter")
	tm.WaitFor("Slide 1/3")
	runPalette(tm, "focus slides", "Deck: Focus Slides Panel")
	tm.Press("end", "enter")
	tm.WaitFor("Slide 3/3")
	runPalette(tm, "focus slides", "Deck: Focus Slides Panel")
	tm.Press("pgup", "pgdown", "up", "up", "down", "enter")
	tm.WaitFor("Slide 2/3")

	clickMenu(t, tm, "View")
	s = tm.WaitFor("Slides Panel")
	if _, y := find(t, s, "Slides Panel"); !strings.Contains(s.Line(y), "✓") {
		t.Fatalf("View > Slides Panel is not checked while the panel is open: %q", s.Line(y))
	}
	tm.ClickText("Slides Panel")
	tm.WaitGone("+ New slide")
	clickMenu(t, tm, "Go")
	tm.WaitFor("Focus Slides Panel")
	tm.ClickText("Focus Slides Panel")
	tm.WaitFor("+ New slide")
	tm.Press("esc")
	quit(t, tm)
}

func TestSlidesPanelReordersAndEdits(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	openPanel(tm)
	focus := func() { runPalette(tm, "focus slides", "Deck: Focus Slides Panel") }
	restore := func(context string) {
		t.Helper()
		tm.Press("ctrl+z")
		tm.WaitFor("/3")
		expectOps(t, tm, opsSource, "undo after "+context)
	}

	focus()
	tm.Press("alt+down")
	tm.WaitFor("Moved slide 1 to 2")
	s := tm.WaitFor("1 Two")
	if !s.Contains("2 One") || !s.Contains("Slide 2/3") {
		t.Fatalf("panel after moving slide 1 down:\n%s", s.Text())
	}
	tm.Press("alt+down")
	tm.WaitFor("Moved slide 2 to 3")
	tm.WaitFor("3 One")
	tm.Press("alt+down")
	tm.ExpectText("Moved slide 2 to 3")
	expectOps(t, tm, "## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n\n---\n\n# One\n\nalpha\n", "two alt+down presses")
	tm.Press("ctrl+z")
	tm.WaitFor("2 One")
	restore("alt+down")

	goToLine(tm, 13)
	focus()
	tm.Press("alt+up")
	tm.WaitFor("Moved slide 3 to 2")
	tm.WaitFor("2 Three")
	expectOps(t, tm, "# One\n\nalpha\n\n---\n\n## Three\n\ngamma\n\n---\n\n## Two\n\nbeta\n", "alt+up")
	restore("alt+up")

	goToLine(tm, 7)
	focus()
	tm.Press("delete")
	tm.WaitFor("Deleted slide 2")
	tm.WaitGone("3 Three")
	expectOps(t, tm, "# One\n\nalpha\n\n---\n\n## Three\n\ngamma\n", "delete in the panel")
	restore("delete in the panel")

	tm.ClickText("+ New slide")
	tm.WaitFor("Added slide 4")
	tm.WaitFor("4 New slide")
	tm.Type("Last")
	tm.WaitFor("4 Last")
	expectOps(t, tm, opsSource+"\n---\n\n## Last\n", "+ New slide")
	tm.Press("ctrl+z", "ctrl+z")
	tm.WaitGone("4 Last")
	expectOps(t, tm, opsSource, "undo after + New slide")
	quit(t, tm)
}

func TestSlidesPanelContextMenu(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	openPanel(tm)
	menu := func(row, item string) {
		t.Helper()
		x, y := find(t, tm.WaitFor(row), row)
		tm.RightClick(x+2, y)
		tm.WaitFor("Present from Here")
		tm.ClickText(item)
		tm.WaitGone("Present from Here")
	}
	restore := func(context string) {
		t.Helper()
		tm.Press("ctrl+z")
		tm.WaitFor("/3")
		expectOps(t, tm, opsSource, "undo after "+context)
	}

	menu("2 Two", "Present from Here")
	tm.WaitFor("2 / 3")
	tm.Press("esc")
	tm.WaitFor("Slide 2/3")

	menu("1 One", "New Slide After")
	tm.WaitFor("2 New slide")
	expectOps(t, tm, afterNewSlide, "context New Slide After")
	restore("context new slide")

	menu("3 Three", "Duplicate Slide")
	tm.WaitFor("4 Three")
	restore("context duplicate")

	menu("1 One", "Delete Slide")
	tm.WaitFor("1 Two")
	expectOps(t, tm, "## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n", "context delete")
	restore("context delete")

	menu("3 Three", "Move Slide Up")
	tm.WaitFor("2 Three")
	restore("context move up")

	menu("1 One", "Move Slide Down")
	tm.WaitFor("2 One")
	restore("context move down")
	tm.WaitFor("1 One")

	x, y := find(t, tm.Screen(), "1 One")
	tm.RightClick(x+2, y)
	tm.WaitFor("Present from Here")
	tm.ClickText("Move Slide Up")
	tm.Press("esc")
	tm.WaitGone("Present from Here")
	x, y = find(t, tm.Screen(), "2 Two")
	tm.RightClick(x+2, y)
	tm.WaitFor("Present from Here")
	tm.Press("esc")
	tm.WaitGone("Present from Here")
	expectOps(t, tm, opsSource, "a disabled item and a cancelled menu")
	quit(t, tm)
}

func TestSlidesPanelSmallLightAndASCII(t *testing.T) {
	t.Parallel()
	t.Run("tiny", func(t *testing.T) {
		t.Parallel()
		tm := startTalk(t, launch{cols: 70, rows: 16, theme: "rainbow-light"})
		runPalette(tm, "slides panel", "Deck: Slides Panel")
		s := tm.WaitFor("2 Why plain text")
		tm.SnapshotPNG("panel")
		th := themeNamed("rainbow-light")
		x, y := find(t, s, "1 Plain Text")
		if s.Cell(x, y).Bg != rigColor(th.Style(theme.SidebarItemSelected).BG) {
			t.Fatalf("light panel selection colour %v", s.Cell(x, y).Bg)
		}
		tm.Resize(120, 36)
		tm.WaitFor("5 Pixels welcome")
		tm.Resize(60, 16)
		tm.WaitGone("2 Why plain text")
		tm.Resize(70, 16)
		tm.WaitFor("2 Why plain text")
		tm.ClickText("2 Why plain text")
		tm.WaitFor("Slide 2/7")
		quit(t, tm)
	})
	t.Run("ascii", func(t *testing.T) {
		t.Parallel()
		tm := startTalk(t, launch{env: []string{"MDO_ICONS=ascii"}})
		runPalette(tm, "slides panel", "Deck: Slides Panel")
		s := tm.WaitFor("2 Why plain text")
		tm.SnapshotPNG("panel")
		x, _ := find(t, s, "2 Why plain text")
		cols, rows := s.Size()
		for y := 3; y < rows-1; y++ {
			for cx := 0; cx < min(x+24, cols); cx++ {
				if c := s.Cell(cx, y).Content; len(c) > 0 && c[0] >= 0x80 && !strings.ContainsAny(c, "你好，世界🌍日本語") {
					if strings.ContainsAny(c, "▀▄█•◦▪│─┌┐└┘▌▐…") {
						t.Fatalf("ascii panel draws %q at (%d,%d):\n%s", c, cx, y, s.Text())
					}
				}
			}
		}
		quit(t, tm)
	})
}

func TestNewPresentationFromPaletteMenuAndWelcome(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{files: map[string]string{"other.md": "x\n"}, open: "-"})
	s := tm.WaitFor("Slide shows you can present")
	tm.SnapshotPNG("welcome")
	if !s.Contains("Deck") {
		t.Fatalf("Deck is not in the welcome app list:\n%s", s.Text())
	}
	tm.ClickText("Slide shows you can present")
	s = tm.WaitFor("# Presentation title")
	if !s.Contains("Slide 1/3") || !s.Contains("Untitled-1") {
		t.Fatalf("starter deck:\n%s", s.Text())
	}
	tm.Type("My Talk")
	tm.WaitFor("# My Talk")
	tm.Press("f5")
	s = tm.WaitFor("1 / 3")
	if !s.Contains("A subtitle worth reading") {
		t.Fatalf("starter deck title slide:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 1/3")

	runPalette(tm, "new presentation", "Deck: New Presentation")
	tm.WaitFor("Untitled-2")
	clickMenu(t, tm, "File")
	harness.ClickMenuItem(t, tm, "New")
	harness.ClickMenuItem(t, tm, "Presentation")
	tm.WaitFor("Untitled-3")
	tm.Type("Third")
	tm.WaitFor("# Third")
	quitDiscarding(t, tm, "Untitled-1", "Untitled-2", "Untitled-3")
}

func TestExportToHTML(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{theme: "rainbow-light"})
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("Exported talk.html")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "talk.html"))
	th := themeNamed("rainbow-light")
	for _, want := range []string{
		"<!DOCTYPE html>", "<title>Plain text slides</title>", `id="slide-7"`, "<h1", "Why plain text",
		`<aside class="notes" hidden>Welcome everyone.`, `src="data:image/png;base64,`, "<td", ">5250<", "你好，世界 🌍",
		"--bg:" + th.Style(theme.EditorBG).BG.Hex(), "MDO", "ArrowRight",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("exported HTML lacks %q", want)
		}
	}
	for _, leak := range []string{"=SUM(", "<!-- notes", "palette:", "<script src", "<link ", "http://", "@import"} {
		if strings.Contains(out, leak) {
			t.Fatalf("exported HTML contains %q", leak)
		}
	}
	if strings.Count(out, "<section") != 7 {
		t.Fatalf("exported HTML has %d sections", strings.Count(out, "<section"))
	}
	if got := readTalk(t, tm); got != talkSource(t) {
		t.Fatalf("export changed the document")
	}

	deckMenu(t, tm, "Export…")
	tm.WaitFor("Slides (HTML)")
	tm.Press("2")
	tm.WaitFor("Exported talk.html")

	runPalette(tm, "new presentation", "Deck: New Presentation")
	tm.WaitFor("# Presentation title")
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("Save the presentation first")
	tm.WaitFor("Save As")
	tm.Press("esc")
	tm.WaitGone("Save As")
	quitDiscarding(t, tm, "Untitled-1")
}

func TestAuthoringStaysInstantOnAHugeDocument(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	for i := 1; i <= 2500; i++ {
		if i > 1 {
			b.WriteString("\n---\n\n")
		}
		b.WriteString("## Part\n\n")
		for j := 0; j < 16; j++ {
			b.WriteString("a line of filler text for the huge document\n")
		}
	}
	tm := start(t, launch{files: map[string]string{"huge.md": b.String()}, config: autosaveOff})
	tm.WaitFor("## Part")
	tm.WaitFor("Slide 1/2500")
	tm.Press("ctrl+end")
	tm.WaitFor("Slide 2500/2500")
	tm.Press("enter")
	tm.Type("typed at the end")
	tm.WaitFor("typed at the end")
	tm.WaitFor("Slide 2500/2500")
	tm.Press("shift+f5")
	s := tm.WaitFor("2500 / 2500")
	if !s.Contains("typed at the end") && !s.Contains("▼ more") {
		t.Fatalf("last slide of the huge deck:\n%s", s.Text())
	}
	tm.Press("home")
	tm.WaitFor("1 / 2500")
	tm.Press("esc")
	tm.WaitFor("Slide 1/2500")
	quitDiscarding(t, tm, "huge.md")
}

func TestDeckKeysWithTheKittyProtocol(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{keyboard: rig.KeyboardKitty})
	tm.Press("alt+shift+n")
	tm.WaitFor("Slide 2/4")
	tm.Press("shift+f5")
	tm.WaitFor("2 / 4")
	tm.Press("space", "backspace")
	tm.WaitFor("2 / 4")
	tm.Press("esc")
	tm.WaitFor("Slide 2/4")
	tm.Press("f5")
	tm.WaitFor("1 / 4")
	tm.Type("q")
	tm.WaitFor("Slide 1/4")
	tm.Press("ctrl+z")
	tm.WaitFor("Slide 1/3")
	openPanel(tm)
	runPalette(tm, "focus slides", "Deck: Focus Slides Panel")
	tm.Press("alt+down")
	tm.WaitFor("2 One")
	tm.Press("ctrl+z")
	tm.WaitFor("1 One")
	tm.Press("ctrl+y")
	tm.WaitFor("2 One")
	tm.Press("alt+up")
	tm.WaitFor("1 One")
	tm.Press("ctrl+s")
	waitFile(t, filepath.Join(tm.Dir(), opsName), opsSource, "kitty reorder round trip")
	quit(t, tm)
}
