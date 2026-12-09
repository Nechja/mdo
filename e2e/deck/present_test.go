package deck

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestPresentHidesChromeAndNavigatesWithKeys(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	s := present(tm, 7)
	tm.SnapshotPNG("title")
	cols, rows := s.Size()
	if strings.Contains(s.Line(0), "File") || s.Contains("Ln 1, Col 1") || s.Contains("talk.md") {
		t.Fatalf("the shell chrome is still visible while presenting:\n%s", s.Text())
	}
	if !hasBlockGlyphs(s) || !s.Contains("Ada Lovelace  ·  December 2026") || !strings.Contains(s.Line(rows-2), "Markdown Office") {
		t.Fatalf("title slide lacks the big title, byline or footer:\n%s", s.Text())
	}
	if s.Contains("# Plain") || s.Contains("notes:") || s.Contains("Welcome everyone") {
		t.Fatalf("source markup or speaker notes leaked onto the slide:\n%s", s.Text())
	}
	if got := strings.Count(s.Line(rows-1), "━"); got != cols {
		t.Fatalf("progress bar covers %d of %d cells", got, cols)
	}

	tm.Press("right")
	s = tm.WaitFor("2 / 7")
	if !s.Contains("Diffs, reviews and version control for free") || s.Contains("Works over SSH") || s.Contains("No excuses") {
		t.Fatalf("first build step of slide 2:\n%s", s.Text())
	}
	tm.Press("space")
	s = tm.WaitFor("Works over SSH, in a terminal")
	if s.Contains("No excuses") || s.Contains("example.com") {
		t.Fatalf("second build step of slide 2:\n%s", s.Text())
	}
	tm.Press("enter")
	s = tm.WaitFor("No excuses")
	tm.SnapshotPNG("bullets")
	if !s.Contains("2 / 7") || !s.Contains("Simplicity is prerequisite for reliability.") {
		t.Fatalf("last build step of slide 2:\n%s", s.Text())
	}
	tm.Press("pgdown")
	tm.WaitFor("3 / 7")
	tm.WaitFor("func greet(names []string) {")

	tm.Press("left")
	tm.WaitFor("2 / 7")
	tm.WaitFor("No excuses")
	tm.Press("backspace")
	tm.WaitGone("No excuses")
	tm.ExpectText("Works over SSH")
	tm.Press("pgup")
	tm.WaitGone("Works over SSH")
	tm.ExpectText("2 / 7")
	tm.Press("left")
	tm.WaitFor("1 / 7")
	tm.Press("left")
	tm.ExpectText("1 / 7")

	tm.Press("end")
	tm.WaitFor("7 / 7")
	tm.Press("right")
	tm.WaitFor("End of the deck")
	tm.Press("home")
	tm.WaitFor("1 / 7")

	tm.Type("5")
	tm.WaitFor("Go to slide 5")
	tm.Press("enter")
	tm.WaitFor("5 / 7")
	tm.WaitFor("Edit them in Pixels")
	tm.Type("99")
	tm.WaitFor("Go to slide 99")
	tm.Press("enter")
	tm.WaitFor("7 / 7")
	tm.Type("3")
	tm.WaitFor("Go to slide 3")
	tm.Press("esc")
	tm.WaitGone("Go to slide")
	tm.ExpectText("7 / 7")
	tm.Type("12")
	tm.WaitFor("Go to slide 12")
	tm.Press("backspace")
	tm.WaitGone("Go to slide 12")
	tm.Press("enter")
	tm.WaitFor("1 / 7")

	tm.Press("f5", "shift+f5")
	tm.ExpectText("1 / 7")
	tm.Press("esc")
	s = tm.WaitFor(fmt.Sprintf("Ln %d, Col 1", lineNumber(t, talkSource(t), "# Plain Text Slides")))
	if !strings.Contains(s.Line(0), "File") || !s.Contains("Slide 1/7") {
		t.Fatalf("the shell chrome did not come back:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestPresentFromCursorByKeyPaletteAndMenu(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	source := talkSource(t)
	tm.Press("ctrl+end")
	tm.WaitFor("Slide 7/7")
	tm.Press("shift+f5")
	tm.WaitFor("7 / 7")
	tm.WaitFor("Questions?")
	tm.Press("left")
	tm.WaitFor("6 / 7")
	tm.Type("q")
	tm.WaitFor("Slide 6/7")
	tm.WaitFor(fmt.Sprintf("Ln %d, Col 1", lineNumber(t, source, "## 你好，世界 🌍")))

	runPalette(tm, "present current", "Deck: Present from Current Slide")
	tm.WaitFor("6 / 7")
	tm.Press("pgup")
	tm.WaitFor("5 / 7")
	tm.Press("ctrl+e")
	tm.WaitFor("Slide 5/7")
	tm.WaitFor(fmt.Sprintf("Ln %d, Col 1", lineNumber(t, source, "<!-- layout: split -->")))

	runPalette(tm, "present first", "Deck: Present from First Slide")
	tm.WaitFor("1 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 1/7")

	tm.Press("ctrl+end")
	tm.WaitFor("Slide 7/7")
	clickMenu(t, tm, "Tools")
	tm.WaitFor("Deck")
	tm.ClickText("Deck")
	s := tm.WaitFor("Present from Current Slide")
	if _, y := find(t, s, "Present from First Slide"); !strings.Contains(s.Line(y), "F5") {
		t.Fatalf("the menu does not show the F5 shortcut: %q", s.Line(y))
	}
	if _, y := find(t, s, "Present from Current Slide"); !strings.Contains(s.Line(y), "Shift+F5") {
		t.Fatalf("the menu does not show the Shift+F5 shortcut: %q", s.Line(y))
	}
	tm.ClickText("Present from Current Slide")
	tm.WaitFor("7 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 7/7")

	clickMenu(t, tm, "View")
	tm.WaitFor("Open As")
	tm.ClickText("Open As")
	tm.WaitFor("• Write")
	tm.ClickText("Deck")
	tm.WaitFor("7 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 7/7")
	quit(t, tm)
}

func TestPresentMouseNavigates(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	s := present(tm, 7)
	cols, rows := s.Size()
	tm.Click(40, 10)
	tm.WaitFor("2 / 7")
	tm.Click(40, 10)
	tm.WaitFor("Works over SSH")
	tm.RightClick(40, 10)
	tm.WaitGone("Works over SSH")
	tm.RightClick(40, 10)
	tm.WaitFor("1 / 7")
	tm.Wheel(40, 10, 1)
	tm.WaitFor("2 / 7")
	tm.Wheel(40, 10, 1)
	tm.WaitFor("Works over SSH")
	tm.Wheel(40, 10, -1)
	tm.WaitGone("Works over SSH")
	tm.Wheel(40, 10, -1)
	tm.WaitFor("1 / 7")
	tm.Click(cols-2, rows-1)
	tm.WaitFor("7 / 7")
	tm.Click(cols/2, rows-1)
	tm.WaitFor("4 / 7")
	tm.Click(0, rows-1)
	tm.WaitFor("1 / 7")
	tm.Click(cols-2, rows-1)
	tm.WaitFor("7 / 7")
	tm.Click(40, 10)
	tm.WaitFor("End of the deck · click again or press Esc to go back")
	tm.Click(40, 10)
	tm.WaitFor("Slide 7/7")
	quit(t, tm)
}

func TestPresentOverviewPicksWithKeysAndMouse(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	th := themeNamed("rainbow-dark")
	present(tm, 7)
	tm.Type("o")
	s := tm.WaitFor("1 of 7")
	tm.SnapshotPNG("overview")
	if !s.Contains("Overview") || s.Contains("1 / 7") {
		t.Fatalf("overview header:\n%s", s.Text())
	}
	for i, title := range []string{"Plain Text Slides", "Why plain text", "Code stays readable", "Numbers add up", "Pixels welcome"} {
		if !s.Contains(fmt.Sprintf("%d %s", i+1, title)) {
			t.Fatalf("overview lacks the label of slide %d:\n%s", i+1, s.Text())
		}
	}
	if !s.Contains("5250") || !s.Contains("package main") {
		t.Fatalf("thumbnails are not miniature renders:\n%s", s.Text())
	}
	focused := rigColor(th.On(theme.BorderFocused, theme.EditorBG).FG)
	plain := rigColor(th.On(theme.Border, theme.EditorBG).FG)
	corners := s.FindAll("╭")
	if len(corners) < 6 || s.Cell(corners[0].X, corners[0].Y).Fg != focused || s.Cell(corners[1].X, corners[1].Y).Fg != plain {
		t.Fatalf("the selected thumbnail is not framed in the focus colour:\n%s", s.Text())
	}
	tm.Press("right")
	tm.WaitFor("2 of 7")
	tm.Press("down")
	tm.WaitFor("5 of 7")
	tm.Press("left", "up")
	tm.WaitFor("1 of 7")
	tm.Press("end")
	tm.WaitFor("7 of 7")
	tm.Press("up")
	tm.WaitFor("4 of 7")
	tm.Press("down", "home", "right", "right", "down")
	tm.WaitFor("6 of 7")
	tm.Press("enter")
	tm.WaitFor("6 / 7")
	tm.WaitGone("Overview")

	tm.Type("o")
	s = tm.WaitFor("6 of 7")
	x, y := find(t, s, "2 Why plain text")
	tm.Click(x+3, y-3)
	tm.WaitFor("2 / 7")
	tm.WaitGone("Overview")

	tm.Type("o")
	tm.WaitFor("2 of 7")
	tm.Press("right")
	tm.WaitFor("3 of 7")
	tm.Press("esc")
	tm.WaitFor("2 / 7")
	tm.Type("o")
	tm.WaitFor("2 of 7")
	tm.Type("o")
	tm.WaitFor("2 / 7")
	tm.Type("o")
	tm.WaitFor("2 of 7")
	tm.RightClick(10, 10)
	tm.WaitFor("2 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 2/7")
	quit(t, tm)
}

func TestPresentNotesBlankThemeHelpAndPicker(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	dark := themeNamed("rainbow-dark")
	present(tm, 7)
	tm.Type("n")
	s := tm.WaitFor("Elapsed 00:")
	tm.SnapshotPNG("presenter")
	for _, want := range []string{"NEXT", "NOTES", "Welcome everyone. Mention that the whole", "Why plain text", "1 / 7"} {
		if !s.Contains(want) {
			t.Fatalf("presenter view lacks %q:\n%s", want, s.Text())
		}
	}
	tm.WaitForFunc("the timer to tick", func(s *rig.Screen) bool { return s.Contains("Elapsed 00:") && !s.Contains("Elapsed 00:00:00") }, 8e9)
	tm.Press("pgdown")
	s = tm.WaitFor("Pause after the first two bullets.")
	if !s.Contains("Ask who still uses slide software.") || !s.Contains("Code stays readable") {
		t.Fatalf("notes and next preview of slide 2:\n%s", s.Text())
	}
	tm.Press("end")
	s = tm.WaitFor("End of the deck")
	if !s.Contains("No notes for this slide") {
		t.Fatalf("a slide without notes should say so:\n%s", s.Text())
	}
	tm.Type("n")
	tm.WaitGone("Elapsed")
	tm.ExpectText("7 / 7")

	tm.Type("b")
	tm.WaitForFunc("a blank screen", func(s *rig.Screen) bool { return strings.TrimSpace(s.Text()) == "" })
	tm.Type("x")
	tm.WaitFor("7 / 7")
	tm.Type("b")
	tm.WaitGone("7 / 7")
	tm.Click(5, 5)
	tm.WaitFor("7 / 7")

	next := theme.NewRegistry().Next("rainbow-dark")
	tm.Type("t")
	tm.WaitFor("Theme: " + next.Name)
	tm.ExpectCellBg(0, 0, rigColor(next.Style(theme.EditorBG).BG))

	tm.Type("?")
	s = tm.WaitFor("Deck help")
	tm.SnapshotPNG("help")
	for _, want := range []string{"next step or slide", "speaker notes and timer", "<!-- pause -->", "<!-- layout: title -->", "theme, align, footer, author,", "Any key closes"} {
		if !s.Contains(want) {
			t.Fatalf("help lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Type("x")
	tm.WaitGone("Deck help")
	tm.ExpectText("7 / 7")
	tm.Type("?")
	tm.WaitFor("Deck help")
	tm.Click(2, 2)
	tm.WaitGone("Deck help")

	tm.Type("g")
	s = tm.WaitFor("Go to Slide")
	if !s.Contains("4  Numbers add up") || !s.Contains("6  你好，世界 🌍") {
		t.Fatalf("slide picker does not list the titles:\n%s", s.Text())
	}
	tm.Type("numbers")
	tm.Press("enter")
	tm.WaitFor("4 / 7")
	tm.Type("g")
	tm.WaitFor("Go to Slide")
	tm.Press("esc")
	tm.WaitGone("Go to Slide")
	tm.ExpectText("4 / 7")

	tm.Press("esc")
	tm.WaitFor("Slide 4/7")
	tm.WaitFor("Rainbow Dark")
	tm.ExpectCellBg(60, 2, rigColor(dark.Style(theme.EditorBG).BG))
	quit(t, tm)
}

func stylesOnEverySlide(t *testing.T, id string) {
	tm := startTalk(t, launch{theme: id})
	th := themeNamed(id)
	fg := func(r theme.Role) rig.Color { return rigColor(th.On(r, theme.EditorBG).FG) }
	paper := rigColor(th.Style(theme.EditorBG).BG)
	stripes := th.Stripes()

	s := present(tm, 7)
	cols, rows := s.Size()
	if c := s.Cell(1, 1); c.Bg != paper {
		t.Fatalf("slide background %v, want %v", c.Bg, paper)
	}
	band := false
	for y := 0; y < rows && !band; y++ {
		for x := 0; x < cols; x++ {
			c := s.Cell(x, y)
			if c.Content == "▀" && c.Fg == rigColor(stripes[0]) && c.Bg == rigColor(stripes[1]) {
				band = true
				break
			}
		}
	}
	if !band {
		t.Fatalf("the title slide has no flag stripe band in the theme stripes:\n%s", s.Text())
	}
	gradient := th.StripeGradient(cols)
	if c := s.Cell(0, rows-1); c.Fg != rigColor(gradient[0]) {
		t.Fatalf("progress bar starts with %v, want the stripe gradient %v", c.Fg, rigColor(gradient[0]))
	}
	if c := s.Cell(cols-1, rows-1); c.Fg == rigColor(gradient[cols-1]) {
		t.Fatalf("progress bar is already full on the first slide")
	}
	if c := cellAt(t, s, "Write it like code"); c.Fg != fg(theme.TextMuted) || c.Bg != paper {
		t.Fatalf("title slide paragraph is %v on %v", c.Fg, c.Bg)
	}

	tm.Press("right", "right", "right")
	s = tm.WaitFor("No excuses")
	if c := cellAt(t, s, "version control"); !c.Bold {
		t.Fatalf("bold text is not bold")
	}
	if c := cellAt(t, s, "notes,"); !c.Italic {
		t.Fatalf("italic text is not italic")
	}
	if c := cellAt(t, s, "No lock-in"); !c.Strike {
		t.Fatalf("a done task is not struck through")
	}
	if c := cellAt(t, s, "terminal"); c.Fg != fg(theme.MDLinkText) {
		t.Fatalf("link colour %v, want %v", c.Fg, fg(theme.MDLinkText))
	}
	if c := cellAt(t, s, "• Diffs"); c.Fg != fg(theme.MDListMarker) {
		t.Fatalf("bullet colour %v, want %v", c.Fg, fg(theme.MDListMarker))
	}
	if c := cellAt(t, s, "▌ Simplicity"); c.Fg != fg(theme.MDBlockquoteMarker) {
		t.Fatalf("quote bar colour %v, want %v", c.Fg, fg(theme.MDBlockquoteMarker))
	}
	if c := cellAt(t, s, "Diffs"); c.Fg != fg(theme.Text) {
		t.Fatalf("body text colour %v, want %v", c.Fg, fg(theme.Text))
	}

	tm.Press("right")
	s = tm.WaitFor("3 / 7")
	codeBG := rigColor(th.Style(theme.MDCodeBlock).BG)
	if c := cellAt(t, s, "func greet"); c.Fg != fg(theme.CodeKeyword) || c.Bg != codeBG {
		t.Fatalf("keyword is %v on %v, want %v on %v", c.Fg, c.Bg, fg(theme.CodeKeyword), codeBG)
	}
	if c := cellAt(t, s, "// greet says"); c.Fg != fg(theme.CodeComment) {
		t.Fatalf("comment colour %v, want %v", c.Fg, fg(theme.CodeComment))
	}
	if c := cellAt(t, s, `"%d: hello`); c.Fg != fg(theme.CodeString) {
		t.Fatalf("string colour %v, want %v", c.Fg, fg(theme.CodeString))
	}
	if x, y := find(t, s, "go"); !s.Cell(x, y).Italic || s.Cell(x, y).Bg != codeBG {
		t.Fatalf("the language label is not on the code panel")
	}

	tm.Press("right")
	s = tm.WaitFor("4 / 7")
	if s.Contains("=SUM") || s.Contains("=B2") || !s.Contains("│ Total   │   540 │       │    5250 │") {
		t.Fatalf("table does not show computed values:\n%s", s.Text())
	}
	if c := cellAt(t, s, "Revenue"); !c.Bold || c.Fg != fg(theme.MDTableHeader) {
		t.Fatalf("table header is %v bold=%v", c.Fg, c.Bold)
	}
	if c := cellAt(t, s, "┌"); c.Fg != fg(theme.MDTablePipe) {
		t.Fatalf("table border colour %v, want %v", c.Fg, fg(theme.MDTablePipe))
	}
	if c := cellAt(t, s, "The same engine"); c.Fg != fg(theme.TextMuted) {
		t.Fatalf("footnote is not dimmed: %v", c.Fg)
	}

	tm.Press("right")
	s = tm.WaitFor("5 / 7")
	red := rig.RGB(0xE4, 0x03, 0x03)
	if s.Contains("palette:") || !screenHas(s, func(c rig.Cell) bool { return c.Fg == red || c.Bg == red }) {
		t.Fatalf("the pixels block is not drawn as art:\n%s", s.Text())
	}
	artX := -1
	for x := 0; x < cols && artX < 0; x++ {
		for y := 0; y < rows-2; y++ {
			if c := s.Cell(x, y); c.Fg == red || c.Bg == red {
				artX = x
				break
			}
		}
	}
	textX, _ := find(t, s, "Drawings live")
	if artX <= textX+20 {
		t.Fatalf("split layout did not put the art beside the text: %d vs %d", textX, artX)
	}
	tm.SnapshotPNG("pixels")

	tm.Press("right")
	s = tm.WaitFor("6 / 7")
	tm.SnapshotPNG("cjk")
	if !s.Contains("你好，世界 🌍") || !s.Contains("Width aware") {
		t.Fatalf("CJK slide:\n%s", s.Text())
	}
	if c := cellAt(t, s, "Width aware"); !c.Bold || c.Fg != fg(theme.MDTaskChecked) {
		t.Fatalf("tip callout title is %v bold=%v", c.Fg, c.Bold)
	}
	tm.Press("esc")
	tm.WaitFor("Slide 6/7")
	quit(t, tm)
}

func TestPresentStylesComeFromTheDarkTheme(t *testing.T) {
	t.Parallel()
	stylesOnEverySlide(t, "trans-dark")
}

func TestPresentStylesComeFromTheLightTheme(t *testing.T) {
	t.Parallel()
	stylesOnEverySlide(t, "rainbow-light")
}

func TestPresentUsesTheDeckThemeAndRestoresIt(t *testing.T) {
	t.Parallel()
	source := "---\ndeck:\n  theme: trans-light\n  paginate: false\n  footer: Custom footer\n---\n# Themed\n\n---\n\n## Second\n"
	tm := start(t, launch{files: map[string]string{"themed.md": source}})
	tm.WaitFor("# Themed")
	dark, light := themeNamed("rainbow-dark"), themeNamed("trans-light")
	tm.ExpectCellBg(60, 20, rigColor(dark.Style(theme.EditorBG).BG))
	tm.Press("f5")
	s := tm.WaitFor("Custom footer")
	if s.Contains("1 / 2") {
		t.Fatalf("paginate: false still shows the slide number:\n%s", s.Text())
	}
	tm.ExpectCellBg(60, 20, rigColor(light.Style(theme.EditorBG).BG))
	tm.Press("esc")
	tm.WaitFor("Slide 1/2")
	tm.ExpectCellBg(60, 20, rigColor(dark.Style(theme.EditorBG).BG))
	quit(t, tm)
}

func TestPresentFollowsDocumentChanges(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	path := filepath.Join(tm.Dir(), talkName)
	present(tm, 7)
	tm.Press("end")
	tm.WaitFor("Questions?")
	harness.WriteFile(t, path, strings.Replace(talkSource(t), "Questions?", "Any answers?", 1))
	tm.Blur()
	tm.Focus()
	tm.WaitFor("Any answers?")
	tm.ExpectText("7 / 7")
	harness.WriteFile(t, path, "# Rewritten\n\n---\n\n## Shorter deck\n\nfresh words\n")
	tm.Blur()
	tm.Focus()
	tm.WaitFor("2 / 2")
	tm.WaitFor("fresh words")
	tm.Press("esc")
	tm.WaitFor("Slide 2/2")
	quit(t, tm)
}

func TestPresentResizeRelaysOut(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	s := present(tm, 7)
	if !hasBlockGlyphs(s) {
		t.Fatalf("the title is not drawn in the block font at 120x36:\n%s", s.Text())
	}
	tm.Resize(60, 16)
	s = tm.WaitFor("P L A I N   T E X T   S L I D E S")
	tm.SnapshotPNG("tiny-title")
	if strings.Contains(s.Text(), "█") || !strings.Contains(s.Line(15), "━") || !s.Contains("1 / 7") {
		t.Fatalf("tiny title slide:\n%s", s.Text())
	}
	tm.Type("o")
	s = tm.WaitFor("1 of 7")
	if !s.Contains("2 Why plain text") {
		t.Fatalf("tiny overview has no second column:\n%s", s.Text())
	}
	tm.Resize(200, 60)
	tm.WaitForFunc("the overview to use the wide screen", func(s *rig.Screen) bool { return s.Contains("5 Pixels welcome") && s.Contains("7 Thank You") })
	tm.SnapshotPNG("huge-overview")
	tm.Press("esc")
	s = tm.WaitFor("1 / 7")
	if !hasBlockGlyphs(s) || !strings.Contains(s.Line(58), "Markdown Office") {
		t.Fatalf("huge title slide:\n%s", s.Text())
	}
	tm.SnapshotPNG("huge-title")
	tm.Press("pgdown", "pgdown", "pgdown")
	tm.WaitFor("No excuses")
	tm.SnapshotPNG("huge-bullets")
	tm.Type("n")
	tm.WaitFor("Elapsed")
	tm.Resize(70, 20)
	s = tm.WaitFor("Next: Code stays readable")
	tm.SnapshotPNG("narrow-presenter")
	if !s.Contains("Pause after the first two bullets.") || !s.Contains("2 / 7") {
		t.Fatalf("narrow presenter view:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 2/7")
	quit(t, tm)
}

func TestPresentInATinyTerminal(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{cols: 60, rows: 16})
	present(tm, 7)
	tm.Type("?")
	s := tm.WaitFor("Deck help")
	tm.SnapshotPNG("tiny-help")
	if !s.Contains("Up/Down scroll") || s.Contains("Front matter") {
		t.Fatalf("tiny help should scroll:\n%s", s.Text())
	}
	tm.Press("pgdown", "pgdown", "pgdown", "pgdown", "pgdown")
	tm.WaitFor("Front matter")
	tm.Press("up")
	tm.Wheel(30, 8, 1)
	tm.ExpectText("Front matter")
	tm.Press("esc")
	tm.WaitGone("Deck help")
	tm.Type("4")
	tm.Press("enter")
	s = tm.WaitFor("4 / 7")
	tm.SnapshotPNG("tiny-table")
	if !s.Contains("5250") {
		t.Fatalf("tiny table slide:\n%s", s.Text())
	}
	tm.Type("n")
	s = tm.WaitFor("Elapsed")
	tm.SnapshotPNG("tiny-notes")
	if !s.Contains("No notes for this slide") || !s.Contains("4 / 7") {
		t.Fatalf("tiny presenter view:\n%s", s.Text())
	}
	tm.Type("n")
	tm.WaitGone("Elapsed")
	tm.Type("o")
	tm.WaitFor("4 of 7")
	tm.SnapshotPNG("tiny-overview")
	tm.Press("end", "enter")
	tm.WaitFor("7 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 7/7")
	quit(t, tm)
}

func TestPresentWithASCIIIcons(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{theme: "paper", env: []string{"MDO_ICONS=ascii"}})
	s := tm.WaitFor("Slide 2 - Why plain text")
	if strings.Contains(s.Text(), "─────") {
		t.Fatalf("the separator rule uses box glyphs with ascii icons:\n%s", s.Text())
	}
	s = present(tm, 7)
	tm.SnapshotPNG("ascii-title")
	if hasBlockGlyphs(s) || !s.Contains("P L A I N   T E X T   S L I D E S") || !s.Contains("Ada Lovelace  -  December 2026") {
		t.Fatalf("ascii title slide:\n%s", s.Text())
	}
	_, rows := s.Size()
	if !strings.HasPrefix(s.Line(rows-1), "====") {
		t.Fatalf("ascii progress bar: %q", s.Line(rows-1))
	}
	tm.Press("right", "right", "right")
	s = tm.WaitFor("[ ] No excuses")
	tm.SnapshotPNG("ascii-bullets")
	for _, want := range []string{"* Diffs, reviews", "- even on a very small one", "[x] No lock-in", "| Simplicity is"} {
		if !s.Contains(want) {
			t.Fatalf("ascii bullets lack %q:\n%s", want, s.Text())
		}
	}
	tm.Type("4")
	tm.Press("enter")
	s = tm.WaitFor("4 / 7")
	tm.SnapshotPNG("ascii-table")
	if !s.Contains("+---------+-------+-------+---------+") || !s.Contains("| Total   |   540 |       |    5250 |") || !s.Contains("live[calc].") {
		t.Fatalf("ascii table:\n%s", s.Text())
	}
	tm.Type("?")
	s = tm.WaitFor("Deck help")
	if !s.Contains("Right Space Enter PgDn") || strings.ContainsAny(s.Text(), "→←↑↓…╭") {
		t.Fatalf("ascii help uses non-ascii glyphs:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.Type("o")
	s = tm.WaitFor("4 of 7")
	tm.SnapshotPNG("ascii-overview")
	if strings.ContainsAny(s.Text(), "╭│─") {
		t.Fatalf("ascii overview uses box glyphs:\n%s", s.Text())
	}
	tm.Press("esc", "esc")
	tm.WaitFor("Slide 4/7")
	quit(t, tm)
}

func TestPresentTransitionsNeverBlockInput(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{motion: true})
	th := themeNamed("rainbow-dark")
	text := rigColor(th.On(theme.Text, theme.EditorBG).FG)
	settled := func(word string) {
		tm.WaitForFunc(word+" to finish fading in", func(s *rig.Screen) bool {
			x, y, ok := s.Find(word)
			return ok && s.Cell(x, y).Fg == text
		})
	}
	present(tm, 7)
	tm.Press("pgdown", "pgdown", "pgdown", "pgdown", "pgdown", "pgdown")
	tm.WaitFor("5 / 7")
	settled("Drawings live in the file too")
	tm.Press("end", "home", "end")
	tm.WaitFor("7 / 7")
	settled("Questions?")
	tm.Press("pgup")
	tm.Resize(90, 28)
	tm.WaitFor("6 / 7")
	settled("CJK and emoji never break the layout.")
	tm.Press("pgup")
	tm.Type("o")
	tm.WaitFor("5 of 7")
	tm.Press("esc")
	tm.WaitFor("5 / 7")
	settled("Edit them in Pixels")
	tm.Press("home", "esc")
	tm.WaitFor("Slide 1/7")
	quit(t, tm)
}

func tallDeck() string {
	var b strings.Builder
	b.WriteString("## Tall\n\n")
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&b, "- point %02d\n", i)
	}
	b.WriteString("\n---\n\n## After\n")
	return b.String()
}

func TestPresentTallSlideScrollsInsteadOfClipping(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 80, rows: 20, files: map[string]string{"tall.md": tallDeck()}})
	tm.WaitFor("## Tall")
	s := present(tm, 2)
	tm.SnapshotPNG("tall")
	if !s.Contains("▼ more") || s.Contains("▲ more") || !s.Contains("point 01") || s.Contains("point 40") {
		t.Fatalf("tall slide should start at the top with a scroll hint:\n%s", s.Text())
	}
	tm.Press("down", "down", "down", "down", "down")
	s = tm.WaitGone("point 02")
	if !s.Contains("▲ more") || !s.Contains("▼ more") || !s.Contains("point 04") {
		t.Fatalf("scrolled tall slide:\n%s", s.Text())
	}
	for i := 0; i < 12; i++ {
		tm.Wheel(40, 8, 1)
	}
	tm.WaitFor("point 3")
	tm.Press("down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down")
	s = tm.WaitFor("point 40")
	if s.Contains("▼ more") || !s.Contains("1 / 2") {
		t.Fatalf("bottom of the tall slide:\n%s", s.Text())
	}
	tm.Wheel(40, 8, 1)
	tm.WaitFor("2 / 2")
	tm.Wheel(40, 8, -1)
	s = tm.WaitFor("1 / 2")
	if !s.Contains("point 01") {
		t.Fatalf("coming back should start at the top:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 1/2")
	quit(t, tm)
}

func TestPresentEdgeDocuments(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"solo.md":    "Just one paragraph, no separators.\n\nAnd another.\n",
		"empty.md":   "",
		"fences.md":  "# Fences\n\n```\n---\n```\n\n~~~md\n---\n~~~\n\n---\n\n---\n\n## After the empty slide\n\ntail words\n",
		"matter.md":  "---\ntitle: Only front matter\n---\n",
		"layouts.md": "<!-- layout: center -->\nCentred words\n\n---\n<!-- align: right -->\nRight words\n\n---\n\n## Loose\n\n***\n\n1. one\n2. two\n\n$$\ne = mc^2\n$$\n\n![Chart of growth](img/chart.png)\n",
	}
	tm := start(t, launch{files: files, open: "solo.md"})
	s := tm.WaitFor("Just one paragraph")
	if s.Contains("Slide 1/1") {
		t.Fatalf("a single-slide document should not show a slide segment:\n%s", s.Text())
	}
	tm.Press("f5")
	s = tm.WaitFor("1 / 1")
	if !s.Contains("And another.") {
		t.Fatalf("single slide:\n%s", s.Text())
	}
	tm.Press("right")
	tm.WaitFor("End of the deck")
	tm.Type("o")
	tm.WaitFor("1 of 1")
	tm.Press("down", "right", "end", "pgdown", "enter")
	tm.WaitFor("1 / 1")
	tm.Press("esc")
	tm.WaitFor("Ln 1, Col 1")

	open := func(name string) {
		tm.Press("ctrl+p")
		tm.WaitFor("Quick Open")
		tm.Type(name)
		tm.WaitFor(name)
		tm.Press("enter")
		tm.WaitGone("Quick Open")
	}
	open("empty.md")
	tm.WaitFor("empty.md")
	tm.Press("f5")
	s = tm.WaitFor("Empty slide")
	if !s.Contains("1 / 1") {
		t.Fatalf("empty document:\n%s", s.Text())
	}
	tm.Type("n")
	tm.WaitFor("No notes for this slide")
	tm.Press("esc")
	tm.WaitGone("Empty slide")

	open("fences.md")
	s = tm.WaitFor("Slide 1/3")
	if got := len(s.FindAll("Slide 2 ·")) + len(s.FindAll("Slide 3 ·")); got != 2 {
		t.Fatalf("separators inside fences were annotated (%d annotations):\n%s", got, s.Text())
	}
	if !s.Contains("Slide 2 · Empty slide") || !s.Contains("Slide 3 · After the empty slide") {
		t.Fatalf("separator annotations:\n%s", s.Text())
	}
	tm.Press("f5")
	s = tm.WaitFor("1 / 3")
	if got := len(s.FindAll("---")); got != 2 {
		t.Fatalf("fenced --- lines should be shown as code, found %d:\n%s", got, s.Text())
	}
	tm.Press("right")
	tm.WaitFor("2 / 3")
	tm.WaitFor("Empty slide")
	tm.Press("right")
	tm.WaitFor("tail words")
	tm.Press("esc")
	tm.WaitFor("Slide 3/3")

	open("matter.md")
	tm.WaitFor("Only front matter")
	tm.Press("f5")
	s = tm.WaitFor("Empty slide")
	if s.Contains("title:") {
		t.Fatalf("front matter leaked onto the slide:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("Empty slide")

	open("layouts.md")
	tm.WaitFor("Slide 1/3")
	tm.Press("f5")
	s = tm.WaitFor("1 / 3")
	cols, _ := s.Size()
	if x, _ := find(t, s, "Centred words"); x != (cols-len("Centred words"))/2 {
		t.Fatalf("centre layout puts the text at column %d", x)
	}
	tm.Press("right")
	tm.WaitFor("Right words")
	tm.Press("right")
	s = tm.WaitFor("3 / 3")
	tm.SnapshotPNG("mixed")
	for _, want := range []string{"1. one", "2. two", "e = mc^2", "▣ Chart of growth", "chart.png · not found", "────"} {
		if !s.Contains(want) {
			t.Fatalf("mixed slide lacks %q:\n%s", want, s.Text())
		}
	}
	if s.Contains("$$") || s.Contains("![") || s.Contains("***") {
		t.Fatalf("mixed slide shows markup:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 3/3")
	quit(t, tm)
}

func manySlides(count int) string {
	var b strings.Builder
	for i := 1; i <= count; i++ {
		if i > 1 {
			b.WriteString("\n---\n\n")
		}
		fmt.Fprintf(&b, "## Topic %03d\n\n- detail of topic %d\n- second detail\n", i, i)
	}
	return b.String()
}

func TestPresentThreeHundredSlides(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{files: map[string]string{"many.md": manySlides(300)}})
	tm.WaitFor("## Topic 001")
	tm.WaitFor("Slide 1/300")
	tm.Press("f5")
	tm.WaitFor("1 / 300")
	tm.Type("300")
	tm.Press("enter")
	tm.WaitFor("300 / 300")
	tm.WaitFor("detail of topic 300")
	tm.Type("o")
	s := tm.WaitFor("300 of 300")
	tm.SnapshotPNG("overview-end")
	if !s.Contains("300 Topic 300") || s.Contains("1 Topic 001") {
		t.Fatalf("overview did not scroll to the last slide:\n%s", s.Text())
	}
	tm.Press("home")
	s = tm.WaitFor("1 of 300")
	if !s.Contains("1 Topic 001") || s.Contains("300 Topic 300") {
		t.Fatalf("overview did not scroll back:\n%s", s.Text())
	}
	tm.Press("pgdown", "pgdown", "pgdown")
	tm.WaitForFunc("page down to move the selection", func(s *rig.Screen) bool { return !s.Contains("1 of 300") && s.Contains(" of 300") })
	for i := 0; i < 5; i++ {
		tm.Wheel(60, 18, 1)
	}
	tm.WaitForFunc("the wheel to scroll the grid", func(s *rig.Screen) bool { return !s.Contains(" 1 Topic 001") && s.Contains("Topic 0") })
	tm.Press("end", "up", "enter")
	tm.WaitForFunc("a slide near the end", func(s *rig.Screen) bool { return s.Contains("297 / 300") })
	tm.Press("esc")
	tm.WaitFor("Slide 297/300")

	runPalette(tm, "slides panel", "Deck: Slides Panel")
	s = tm.WaitFor("297 Topic 297")
	tm.SnapshotPNG("panel-end")
	if s.Contains("  1 Topic 001") {
		t.Fatalf("the panel did not scroll to the current slide:\n%s", s.Text())
	}
	tm.Press("ctrl+home")
	tm.WaitFor("Slide 1/300")
	tm.WaitForFunc("the panel to follow the cursor", func(s *rig.Screen) bool { return s.Contains(" 1 Topic 001") && !s.Contains("297 Topic 297") })
	quit(t, tm)
}
