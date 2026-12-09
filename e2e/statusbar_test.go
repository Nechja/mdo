package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func statusLine(s *rig.Screen) string {
	_, rows := s.Size()
	return s.Line(rows - 1)
}

func statusVault(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := sampleVault(t)
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	return dir
}

func statusAfterFile(line, file string) string {
	_, rest, _ := strings.Cut(line, file)
	return strings.TrimSpace(rest)
}

func TestStatusSegmentsDropWholeInPriorityOrderAsTheWindowNarrows(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{
		"notes/deep/plan.md": "one two three teh\nfour five\n",
		"linker.md":          "see [[plan]]\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"README.md", "notes/deep/plan.md"}, cols: 120, rows: 20})
	const file = "notes/deep/plan.md"
	widths := []struct {
		cols int
		want string
	}{
		{120, "en  LF  Spaces: 4  Grammar: off  ◐ Rainbow Dark  ↗ 1 backlink   Spelling: 1   6 words  Ln 1, Col 1"},
		{80, "↗ 1 backlink   Spelling: 1   6 words  Ln 1, Col 1"},
		{60, "Spelling: 1   6 words  Ln 1, Col 1"},
		{40, "Ln 1, Col 1"},
		{100, "◐ Rainbow Dark  ↗ 1 backlink   Spelling: 1   6 words  Ln 1, Col 1"},
	}
	for _, w := range widths {
		tm.Resize(w.cols, 20)
		scr := tm.WaitForFunc("status bar at this width", func(s *rig.Screen) bool {
			cols, _ := s.Size()
			return cols == w.cols && statusAfterFile(statusLine(s), file) == w.want
		})
		line := statusFits(t, scr, w.cols)
		if !strings.HasPrefix(line, " "+file+"  ") {
			t.Fatalf("at %d columns the file path stays whole: %q", w.cols, line)
		}
		tm.SnapshotPNG("status")
	}
	tm.Resize(80, 20)
	tm.Press("shift+right", "shift+right", "shift+right")
	chromeStatusHas(tm, file+"              Spelling: 1   6 words  3 selected  Ln 1, Col 4")
}

func TestStatusSegmentsShowFileAndDocumentState(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{"notes/deep/plan.md": "one two three\nfour five\n"})
	tm := start(t, launch{dir: dir, args: []string{"README.md", "notes/deep/plan.md"}})
	scr := chromeStatusHas(tm, "Spelling: OK  5 words  Ln 1, Col 1")
	line := statusLine(scr)
	if !strings.HasPrefix(line, " notes/deep/plan.md  ") {
		t.Fatalf("the left segment is the vault-relative path: %q", line)
	}
	if got, want := statusAfterFile(line, "notes/deep/plan.md"), "en  LF  Spaces: 4  Grammar: off  ◐ Rainbow Dark  ↗ 0 backlinks  Spelling: OK  5 words  Ln 1, Col 1"; got != want {
		t.Fatalf("right segments: got %q want %q", got, want)
	}
	cols, rows := scr.Size()
	if last := scr.Cell(cols-2, rows-1); last.Content != "1" {
		t.Fatalf("the right segments are flush with the right edge (one cell of padding): %s", last)
	}
	mode := chromeBg(chromeDark, theme.StatusMode)
	bar := chromeBg(chromeDark, theme.StatusBar)
	if c := scr.Cell(1, rows-1); c.Bg != mode {
		t.Fatalf("the file segment uses status.mode: %s", c)
	}
	if c := scr.Cell(40, rows-1); c.Bg != bar {
		t.Fatalf("the gap uses the status bar background: %s", c)
	}
	tm.Type("x")
	scr = chromeStatusHas(tm, "notes/deep/plan.md ●")
	if !strings.Contains(statusLine(scr), "Ln 1, Col 2") {
		t.Fatalf("the cursor segment follows typing: %q", statusLine(scr))
	}
	tm.Press("ctrl+s")
	chromeStatusLacks(tm, "●")
	tm.Press("ctrl+n")
	scr = chromeStatusHas(tm, "Untitled-1")
	if !strings.Contains(statusLine(scr), " Untitled-1  ") {
		t.Fatalf("an untitled document shows its name: %q", statusLine(scr))
	}
}

func TestStatusSelectionSizeAppearsWhileSelecting(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{"sel.md": "héllo wörld\nsecond line\nthird\n"})
	tm := start(t, launch{dir: dir, args: []string{"sel.md"}})
	scr := chromeStatusHas(tm, "Ln 1, Col 1")
	if strings.Contains(statusLine(scr), "selected") {
		t.Fatalf("nothing is selected yet: %q", statusLine(scr))
	}
	tm.Press("shift+right", "shift+right", "shift+right")
	scr = chromeStatusHas(tm, "3 selected  Ln 1, Col 4")
	accent := chromeBg(chromeDark, theme.StatusAccent)
	row := chromeLastRow(tm)
	if c := scr.Cell(chromeFindOnRow(t, scr, row, "3 selected"), row); c.Bg != accent {
		t.Fatalf("the selection segment uses status.accent: %s", c)
	}
	tm.Press("shift+end")
	chromeStatusHas(tm, "11 selected  Ln 1, Col 12")
	tm.Press("shift+down")
	chromeStatusHas(tm, "2 lines, 23 chars selected  Ln 2, Col 12")
	tm.Press("left")
	chromeStatusLacks(tm, "selected")
	tm.Press("ctrl+a")
	chromeStatusHas(tm, "4 lines, 30 chars selected")
	tm.Press("esc")
	chromeStatusLacks(tm, "selected")
}

func TestStatusWordCountUpdatesAndOpensStatistics(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{"count.md": "alpha beta gamma\n"})
	tm := start(t, launch{dir: dir, args: []string{"count.md"}})
	chromeStatusHas(tm, "3 words")
	tm.Type("delta epsilon ")
	chromeStatusHas(tm, "5 words")
	tm.Press("ctrl+a")
	tm.Type("solo")
	scr := chromeStatusHas(tm, "1 word ")
	row := chromeLastRow(tm)
	tm.Click(chromeFindOnRow(t, scr, row, "1 word"), row)
	scr = tm.WaitFor("Statistics: count.md")
	tm.SnapshotPNG("statistics")
	for _, want := range []string{"Words: 1", "Characters: 4", "Characters without spaces: 4", "Lines: 1", "Reading time: under a minute", "OK"} {
		if !scr.Contains(want) {
			t.Fatalf("the statistics dialog must show %q:\n%s", want, scr.Text())
		}
	}
	tm.Type("zzz")
	tm.Press("enter")
	tm.ExpectNoText("Statistics: count.md")
	chromeStatusHas(tm, "1 word ")
	tm.Type(" more")
	chromeStatusHas(tm, "2 words")
	tm.Press("alt+t")
	menuTitleOpen(t, tm, "Tools")
	tm.WaitFor("Document Statistics")
	tm.ClickText("Document Statistics")
	tm.WaitFor("Words: 2")
	tm.Press("esc")
	tm.ExpectNoText("Words: 2")
}

func TestStatusIndentationSegmentOpensPickerAndPersists(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{"indent.md": "line\n"})
	tm := start(t, launch{dir: dir, args: []string{"indent.md"}})
	scr := chromeStatusSettled(tm, "Spaces: 4")
	row := chromeLastRow(tm)
	tm.Click(chromeFindOnRow(t, scr, row, "Spaces: 4")+4, row)
	tm.WaitFor("Indent using")
	pickerRowSelected(tm, "Spaces: 4")
	tm.Type("tabs 8")
	pickerRowSelected(tm, "Tabs, width 8")
	tm.Press("enter")
	tm.ExpectNoText("Indent using")
	chromeStatusHas(tm, "Tabs: 8")
	config := chromeWaitConfig(t, tm, "tab_width = 8")
	if !strings.Contains(config, "soft_tabs = false") {
		t.Fatalf("soft_tabs must be persisted as false:\n%s", config)
	}
	tm.Press("tab")
	tm.Type("x")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved indent.md")
	if got := readFile(t, filepath.Join(dir, "indent.md")); got != "\txline\n" {
		t.Fatalf("Tab must insert a real tab now, file is %q", got)
	}
	scr = chromeStatusHas(tm, "Ln 1, Col 3")
	if scr.Cursor.X-chromeFindOnRow(t, scr, 2, "x") != 1 {
		t.Fatalf("the cursor sits right after x")
	}
	x := chromeFindOnRow(t, scr, 2, "xline")
	gutterEnd := chromeFindOnRow(t, scr, 2, "1 ") + 2
	if x-gutterEnd != 8 {
		t.Fatalf("a tab is 8 cells wide now, x is %d cells after the gutter", x-gutterEnd)
	}
}

func TestStatusTransientMessageAppearsAndExpires(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{"msg.md": "text\n"})
	tm := start(t, launch{dir: dir, args: []string{"msg.md"}})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Type("x")
	tm.Press("ctrl+s")
	scr := chromeStatusHas(tm, "Saved msg.md")
	line := statusLine(scr)
	if !strings.HasPrefix(line, " Saved msg.md  msg.md  ") {
		t.Fatalf("the message is at the left, before the file segment: %q", line)
	}
	if !strings.Contains(line, "Ln 1, Col 2") {
		t.Fatalf("the right segments stay while a message shows: %q", line)
	}
	accent := chromeBg(chromeDark, theme.StatusAccent)
	if c := scr.Cell(1, chromeLastRow(tm)); c.Bg != accent {
		t.Fatalf("the message uses status.accent: %s", c)
	}
	began := time.Now()
	scr = tm.WaitForFunc("the message expires by itself", func(s *rig.Screen) bool {
		return !strings.Contains(statusLine(s), "Saved")
	}, 10*time.Second)
	if elapsed := time.Since(began); elapsed < 2*time.Second {
		t.Fatalf("the message must stay readable for a few seconds, it vanished after %s", elapsed)
	}
	if !strings.HasPrefix(statusLine(scr), " msg.md  ") {
		t.Fatalf("the file segment moves back to the left edge: %q", statusLine(scr))
	}
}

func statusFits(t testing.TB, s *rig.Screen, cols int) string {
	t.Helper()
	gotCols, rows := s.Size()
	line := statusLine(s)
	if gotCols != cols || len([]rune(line)) > cols {
		t.Fatalf("the status bar must fit %d columns: %q", cols, line)
	}
	bar := chromeBg(chromeDark, theme.StatusBar)
	editor := chromeBg(chromeDark, theme.EditorBG)
	for x := 0; x < cols; x++ {
		if s.Cell(x, rows-2).Bg == bar && bar != editor {
			t.Fatalf("the status bar must not wrap onto the row above:\n%s", s.Text())
		}
	}
	return line
}

func TestStatusBarTruncatesGracefullyWhenNarrow(t *testing.T) {
	t.Parallel()
	name := "a-rather-long-file-name-for-the-status-bar.md"
	dir := statusVault(t, map[string]string{name: "alpha beta\n"})
	tm := start(t, launch{dir: dir, args: []string{name}, cols: 120, rows: 20})
	scr := chromeStatusHas(tm, "Ln 1, Col 1")
	if !strings.Contains(statusLine(scr), name+"  ") {
		t.Fatalf("at 120 columns everything fits: %q", statusLine(scr))
	}
	tm.Resize(60, 20)
	scr = tm.WaitForFunc("status bar at 60 columns", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		return cols == 60 && strings.HasSuffix(strings.TrimRight(statusLine(s), " "), "md  Ln 1, Col 1")
	})
	line := statusFits(t, scr, 60)
	if line != " "+name+"  Ln 1, Col 1" {
		t.Fatalf("at 60 columns the file name and the cursor position fill the bar exactly: %q", line)
	}
	if strings.Contains(line, "Rainbow") || strings.Contains(line, "Markdown") {
		t.Fatalf("low-priority segments are dropped first: %q", line)
	}
	tm.Type("x")
	scr = chromeStatusHas(tm, "… ●  Ln 1, Col 2")
	if line := statusFits(t, scr, 60); !strings.HasPrefix(line, " a-rather-long-file-name-for-the-status-b") {
		t.Fatalf("a modified long name is cut with an ellipsis but keeps its dot: %q", line)
	}
	tm.Resize(40, 20)
	scr = tm.WaitForFunc("status bar at 40 columns", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		return cols == 40 && strings.Contains(statusLine(s), "Ln 1, Col 2")
	})
	line = statusFits(t, scr, 40)
	if !strings.HasPrefix(line, " a-rather-long-") || !strings.Contains(line, "… ●") {
		t.Fatalf("at 40 columns the name is cut but the modified dot survives: %q", line)
	}
	if strings.Contains(line, "LF") || strings.Contains(line, "Spaces") {
		t.Fatalf("only the highest-priority right segment fits at 40 columns: %q", line)
	}
	x := chromeFindOnRow(t, scr, 19, "Ln 1, Col 2")
	if gap := scr.Cell(x-2, 19).Content; gap != " " {
		t.Fatalf("segments must not touch or overlap: %q", line)
	}
	tm.Press("ctrl+s")
	scr = chromeStatusHas(tm, "Saved")
	statusFits(t, scr, 40)
	tm.Resize(120, 20)
	chromeStatusHas(tm, name+"  ")
}
