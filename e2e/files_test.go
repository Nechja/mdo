package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	tabRow     = 1
	dirtyGlyph = "●"
	closeGlyph = "×"
	slowWait   = 15 * time.Second
)

func vaultWith(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := sampleVault(t)
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	return dir
}

func statusRow(tm *rig.Term) int {
	_, rows := tm.Screen().Size()
	return rows - 1
}

func rowContains(tm *rig.Term, row int, text string) *rig.Screen {
	return tm.WaitForFunc("row "+itoa(row)+" contains "+text, func(s *rig.Screen) bool {
		return strings.Contains(s.Line(row), text)
	})
}

func rowLacks(tm *rig.Term, row int, text string) *rig.Screen {
	return tm.WaitForFunc("row "+itoa(row)+" lacks "+text, func(s *rig.Screen) bool {
		return !strings.Contains(s.Line(row), text)
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for ; n > 0; n /= 10 {
		digits = string(rune('0'+n%10)) + digits
	}
	return digits
}

func findOnRow(t testing.TB, s *rig.Screen, row int, text string) int {
	t.Helper()
	for _, p := range s.FindAll(text) {
		if p.Y == row {
			return p.X
		}
	}
	t.Fatalf("%q not found on row %d: %q", text, row, s.Line(row))
	return -1
}

func clickOnRow(t testing.TB, tm *rig.Term, row int, text string) {
	t.Helper()
	rowContains(tm, row, text)
	s := tm.WaitStable(250 * time.Millisecond)
	tm.Click(findOnRow(t, s, row, text), row)
}

func themeColor(id string, role theme.Role) (fg, bg rig.Color) {
	st := theme.NewRegistry().GetOrDefault(id).Style(role)
	fr, fgG, fb := st.FG.RGB8()
	br, bgG, bb := st.BG.RGB8()
	return rig.RGB(fr, fgG, fb), rig.RGB(br, bgG, bb)
}

func expectFile(t testing.TB, path, want string) {
	t.Helper()
	if got := readFile(t, path); got != want {
		t.Fatalf("%s:\n got %q\nwant %q", filepath.Base(path), got, want)
	}
}

func expectNoFile(t testing.TB, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("%s should not exist", path)
	}
}

func waitFileContains(t testing.TB, path, want string) {
	t.Helper()
	deadline := time.Now().Add(slowWait)
	for {
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never contained %q (last %q, err %v)", filepath.Base(path), want, data, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFileSaveWritesExactBytesAndClearsModifiedDot(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "one\ntwo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	tm.Type("X")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	rowContains(tm, statusRow(tm), "a.md "+dirtyGlyph)
	expectFile(t, filepath.Join(dir, "a.md"), "one\ntwo\n")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved a.md")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	rowLacks(tm, statusRow(tm), dirtyGlyph)
	expectFile(t, filepath.Join(dir, "a.md"), "Xone\ntwo\n")
	quit(t, tm)
}

func TestFileSaveKeepsCRLF(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"win.md": "one\r\ntwo\r\n"})
	tm := start(t, launch{dir: dir, args: []string{"win.md"}})
	rowContains(tm, statusRow(tm), "CRLF")
	tm.Press("end", "enter")
	tm.Type("mid")
	tm.ExpectText("mid")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved win.md")
	expectFile(t, filepath.Join(dir, "win.md"), "one\r\nmid\r\ntwo\r\n")
	quit(t, tm)
}

func TestFileSaveKeepsMissingFinalNewline(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"bare.md": "one\ntwo"})
	tm := start(t, launch{dir: dir, args: []string{"bare.md"}})
	tm.WaitFor("two")
	tm.Press("ctrl+end")
	tm.Type("!")
	tm.ExpectText("two!")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved bare.md")
	expectFile(t, filepath.Join(dir, "bare.md"), "one\ntwo!")
	quit(t, tm)
}

func TestFileLineEndingSegmentTogglesAndSaves(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.sh": "one\ntwo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.sh"}})
	row := statusRow(tm)
	rowContains(tm, row, " LF ")
	rowLacks(tm, row, "CRLF")
	clickOnRow(t, tm, row, "LF")
	rowContains(tm, row, "CRLF")
	rowContains(tm, tabRow, "a.sh "+dirtyGlyph)
	tm.Press("ctrl+s")
	tm.ExpectText("Saved a.sh")
	expectFile(t, filepath.Join(dir, "a.sh"), "one\r\ntwo\r\n")
	clickOnRow(t, tm, row, "CRLF")
	rowLacks(tm, row, "CRLF")
	rowContains(tm, tabRow, "a.sh "+dirtyGlyph)
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "a.sh "+closeGlyph)
	expectFile(t, filepath.Join(dir, "a.sh"), "one\ntwo\n")
	quit(t, tm)
}

func TestFileNewUntitledNumbersAndSaveAs(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	rowLacks(tm, tabRow, "Welcome")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-2")
	tm.Press("ctrl+pgup")
	rowContains(tm, statusRow(tm), "Untitled-1")
	tm.Type("hello")
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.ExpectText("hello.md")
	tm.SnapshotPNG("save-as")
	tm.Press("enter")
	tm.ExpectText("Saved hello.md")
	rowContains(tm, tabRow, "hello.md "+closeGlyph)
	expectFile(t, filepath.Join(tm.Dir(), "hello.md"), "hello\n")
	rowContains(tm, tabRow, "Untitled-2")
	quit(t, tm)
}

func TestFileSaveAsPromptCompletesFoldersAndValidates(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("body")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Press("backspace")
	tm.ExpectText("Enter a file name")
	tm.SnapshotPNG("save-as-empty")
	tm.Press("enter")
	tm.ExpectText("Save As")
	tm.Type("pro")
	tm.Press("tab")
	tm.ExpectText("projects/")
	tm.ExpectText("That is a folder")
	tm.SnapshotPNG("save-as-folder")
	tm.Type("new")
	tm.Press("enter")
	tm.ExpectText("Saved new.md")
	tm.ExpectNoText("Save As")
	rowContains(tm, tabRow, " new.md "+closeGlyph)
	expectFile(t, filepath.Join(tm.Dir(), "projects", "new.md"), "body\n")
	quit(t, tm)
}

func TestFileSaveAsEscCancels(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("body")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Press("esc")
	tm.WaitGone("Save As")
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	expectNoFile(t, filepath.Join(tm.Dir(), "Untitled-1.md"))
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText(dontSave)
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	expectNoFile(t, filepath.Join(tm.Dir(), "Untitled-1.md"))
}

func TestFileSaveAsOverExistingAsksToReplace(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	roadmap := filepath.Join(tm.Dir(), "Roadmap.md")
	original := readFile(t, roadmap)
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("fresh")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Type("Roadmap.md")
	tm.Press("enter")
	tm.WaitFor("Replace file?")
	tm.ExpectText("Roadmap.md already exists")
	tm.SnapshotPNG("replace")
	tm.Press("enter")
	tm.WaitGone("Replace file?")
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	expectFile(t, roadmap, original)
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Type("Roadmap.md")
	tm.Press("enter")
	tm.WaitFor("Replace file?")
	tm.ClickText("Replace  ")
	tm.ExpectText("Saved Roadmap.md")
	rowContains(tm, tabRow, "Roadmap.md "+closeGlyph)
	expectFile(t, roadmap, "fresh\n")
	quit(t, tm)
}

func TestFileSaveAsCopiesExistingFileAndRebindsTab(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}})
	tm.WaitFor("# Roadmap")
	original := readFile(t, filepath.Join(tm.Dir(), "Roadmap.md"))
	tm.Press("f12")
	tm.WaitFor("Save As")
	tm.ExpectText("Roadmap.md")
	tm.Type("projects/Copy.md")
	tm.Press("enter")
	tm.ExpectText("Saved Copy.md")
	rowContains(tm, tabRow, "Copy.md "+closeGlyph)
	rowLacks(tm, tabRow, "Roadmap.md")
	rowContains(tm, statusRow(tm), "projects/Copy.md")
	expectFile(t, filepath.Join(tm.Dir(), "projects", "Copy.md"), original)
	tm.Type("Z")
	rowContains(tm, tabRow, "Copy.md "+dirtyGlyph)
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "Copy.md "+closeGlyph)
	expectFile(t, filepath.Join(tm.Dir(), "projects", "Copy.md"), "Z"+original)
	expectFile(t, filepath.Join(tm.Dir(), "Roadmap.md"), original)
	quit(t, tm)
}

func TestFileOpenPromptOpensExistingFile(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("jou")
	tm.Press("tab")
	tm.ExpectText("journal/")
	tm.Press("tab")
	tm.ExpectText("journal/2026-12-01.md")
	tm.Press("enter")
	tm.WaitFor("Started the")
	rowContains(tm, tabRow, "2026-12-01.md")
	rowContains(tm, statusRow(tm), "journal/2026-12-01.md")
	quit(t, tm)
}

func TestFileOpenPromptCompletionListsCandidates(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("projects/")
	tm.Press("tab")
	tm.ExpectText("projects/Budget.md  projects/Slides.md")
	tm.SnapshotPNG("open-candidates")
	tm.Type("S")
	tm.Press("tab")
	tm.ExpectText("projects/Slides.md")
	tm.Press("enter")
	rowContains(tm, tabRow, "Slides.md")
	quit(t, tm)
}

func TestFileOpenPromptNewNameCreatesOnSave(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("fresh/deep/idea.md")
	tm.Press("enter")
	rowContains(tm, tabRow, "idea.md")
	target := filepath.Join(tm.Dir(), "fresh", "deep", "idea.md")
	expectNoFile(t, target)
	tm.Type("spark")
	tm.ExpectText("spark")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved idea.md")
	expectFile(t, target, "spark\n")
	quit(t, tm)
}

func TestFileQuickOpenFuzzyMatchPreviewAndRecents(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	listed := tm.WaitForFunc("picker lists the vault", func(s *rig.Screen) bool {
		return s.Contains("projects/Budget.md") && s.Contains("projects/Slides.md")
	})
	if listed.Contains("Recent") {
		t.Fatalf("nothing was opened yet, but a Recent section is shown:\n%s", listed.Text())
	}
	tm.Type("bdg")
	tm.WaitGone("projects/Slides.md")
	s := tm.ExpectText("Back to [[Roadmap]]")
	tm.SnapshotPNG("quick-open")
	x, y, _ := s.Find("projects/Budget.md")
	match, _ := themeColor("rainbow-dark", theme.PickerMatch)
	bx := x + len("projects/")
	for _, offset := range []int{0, 2, 3} {
		tm.ExpectCellFg(bx+offset, y, match)
	}
	if plain := tm.Screen().Cell(bx+1, y); plain.Fg == match {
		t.Fatalf("unmatched letter %q carries the match colour", plain.Content)
	}
	tm.Press("enter")
	tm.WaitFor("# Budget")
	rowContains(tm, tabRow, "Budget.md")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("road")
	tm.WaitFor("# Roadmap")
	tm.Press("enter")
	rowContains(tm, tabRow, "Roadmap.md")
	tm.Press("ctrl+p")
	tm.WaitForFunc("Recent section lists Roadmap.md then projects/Budget.md, followed by the Files section", func(s *rig.Screen) bool {
		_, recentY, found := s.Find("Recent")
		if !found {
			return false
		}
		filesY := -1
		for _, p := range s.FindAll("Files") {
			if p.Y > recentY && filesY < 0 {
				filesY = p.Y
			}
		}
		return filesY == recentY+3 && strings.Contains(s.Line(recentY+1), "Roadmap.md") &&
			strings.Contains(s.Line(recentY+2), "projects/Budget.md") && s.Contains("projects/Slides.md")
	})
	tm.SnapshotPNG("quick-open-recent")
	tm.Press("esc")
	tm.WaitGone("Quick Open")
	quit(t, tm)
}

func TestFileOpenRecentSubmenu(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md", "projects/Budget.md"}})
	tm.WaitFor("# Budget")
	tm.Press("ctrl+w")
	rowLacks(tm, tabRow, "Budget.md")
	tm.Press("f10")
	tm.WaitFor("Open Recent")
	tm.ClickText("Open Recent")
	tm.WaitFor("projects/Budget.md")
	tm.SnapshotPNG("open-recent")
	tm.ClickText("projects/Budget.md")
	tm.WaitFor("# Budget")
	rowContains(tm, tabRow, "Budget.md")
	quit(t, tm)
}

func TestFileExternalChangeReloadsCleanBuffer(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "one\ntwo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	tm.WaitFor("one")
	writeFile(t, filepath.Join(dir, "a.md"), "from outside\n")
	tm.WaitFor("from outside", slowWait)
	tm.ExpectText("Reloaded a.md")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	quit(t, tm)
}

func TestFileExternalChangeReloadsOnFocus(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "one\ntwo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	tm.WaitFor("one")
	tm.Blur()
	writeFile(t, filepath.Join(dir, "a.md"), "seen on focus\n")
	tm.Focus()
	tm.WaitFor("seen on focus", slowWait)
	quit(t, tm)
}

func externalConflict(t *testing.T) (*rig.Term, string) {
	t.Helper()
	dir := vaultWith(t, map[string]string{"a.md": "one\ntwo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff})
	tm.WaitFor("one")
	tm.Type("mine ")
	tm.ExpectText("mine one")
	writeFile(t, filepath.Join(dir, "a.md"), "theirs\n")
	tm.WaitFor("File changed on disk", slowWait)
	tm.ExpectText("Reload from disk")
	tm.ExpectText("Keep This Version")
	return tm, filepath.Join(dir, "a.md")
}

func TestFileExternalChangeDialogReloadDiscardsLocalEdits(t *testing.T) {
	t.Parallel()
	tm, _ := externalConflict(t)
	tm.SnapshotPNG("external-change")
	tm.ClickText("Reload from disk")
	tm.WaitFor("theirs")
	tm.ExpectNoText("mine one")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	quit(t, tm)
}

func TestFileExternalChangeDialogKeepThenSaveOverwrites(t *testing.T) {
	t.Parallel()
	tm, file := externalConflict(t)
	tm.ClickText("Keep This Version")
	tm.WaitGone("File changed on disk")
	tm.ExpectText("mine one")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	expectFile(t, file, "theirs\n")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved a.md")
	expectFile(t, file, "mine one\ntwo\n")
	tm.WaitStable(1500*time.Millisecond, 5*time.Second)
	tm.ExpectNoText("File changed on disk")
	quit(t, tm)
}

func TestFileAutosaveAfterDelay(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "one\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: "[autosave]\nmode = \"after-delay\"\ndelay_ms = 300\n"})
	tm.WaitFor("one")
	tm.Type("auto ")
	qa3Eventually(t, "a.md autosaved", func() bool { return readFile(t, filepath.Join(dir, "a.md")) == "auto one\n" })
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	tm.ExpectNoText("Autosaved")
	quit(t, tm)
}

func TestFileAutosaveOnFocusChange(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "one\n", "b.md": "bee\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, config: "[autosave]\nmode = \"on-focus-change\"\n"})
	tm.WaitFor("bee")
	tm.Type("blur ")
	tm.ExpectText("blur bee")
	rowContains(tm, tabRow, "b.md "+dirtyGlyph)
	tm.Blur()
	qa3Eventually(t, "b.md autosaved on blur", func() bool { return readFile(t, filepath.Join(dir, "b.md")) == "blur bee\n" })
	rowContains(tm, tabRow, "b.md "+closeGlyph)
	tm.Focus()
	tm.Press("alt+1")
	tm.WaitFor("one")
	tm.Type("switch ")
	tm.ExpectText("switch one")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	tm.Press("alt+2")
	qa3Eventually(t, "a.md autosaved on tab switch", func() bool { return readFile(t, filepath.Join(dir, "a.md")) == "switch one\n" })
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	quit(t, tm)
}

func TestFileAutosaveOffNeverSaves(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "one\n", "b.md": "bee\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, config: autosaveOff})
	tm.WaitFor("bee")
	tm.Type("kept ")
	tm.ExpectText("kept bee")
	tm.Blur()
	tm.Focus()
	tm.Press("alt+1")
	tm.WaitFor("one")
	tm.Press("alt+2")
	tm.WaitFor("kept bee")
	tm.WaitStable(1200*time.Millisecond, 5*time.Second)
	rowContains(tm, tabRow, "b.md "+dirtyGlyph)
	tm.ExpectNoText("Autosaved")
	expectFile(t, filepath.Join(dir, "b.md"), "bee\n")
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.ClickText(dontSave)
	tm.WaitExit()
	expectFile(t, filepath.Join(dir, "b.md"), "bee\n")
}

func TestFileSaveAllWritesEveryModifiedFile(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n", "c.md": "charlie\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md", "c.md"}})
	tm.WaitFor("charlie")
	tm.Type("C")
	rowContains(tm, tabRow, "c.md "+dirtyGlyph)
	tm.Press("alt+1")
	tm.WaitFor("alpha")
	tm.Type("A")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("loose")
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	tm.Press("ctrl+alt+s")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	rowContains(tm, tabRow, "c.md "+closeGlyph)
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	tm.ExpectNoText("Save As")
	expectFile(t, filepath.Join(dir, "a.md"), "Aalpha\n")
	expectFile(t, filepath.Join(dir, "b.md"), "bravo\n")
	expectFile(t, filepath.Join(dir, "c.md"), "Ccharlie\n")
	quit2(t, tm, dontSave)
}

func TestFileSaveFailureKeepsBufferModifiedAndBlocksQuit(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := vaultWith(t, map[string]string{"locked/a.md": "alpha\n"})
	locked := filepath.Join(dir, "locked")
	tm := start(t, launch{dir: dir, args: []string{".", "locked/a.md"}, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Type("kept ")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	if err := os.Chmod(filepath.Join(locked, "a.md"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o755) })
	tm.Press("ctrl+s")
	tm.WaitFor("This folder can't be written to")
	tm.SnapshotPNG("save-failed")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	tm.ExpectNoText("Saved a.md")
	expectFile(t, filepath.Join(locked, "a.md"), "alpha\n")
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.Type("s")
	tm.WaitGone("Unsaved changes")
	tm.ExpectText("kept alpha")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	if err := os.Chmod(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(locked, "a.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	quit2(t, tm, "s")
	expectFile(t, filepath.Join(locked, "a.md"), "kept alpha\n")
}

func TestFileExternalDeleteKeepsBufferAndSaveRecreates(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	tm.WaitFor("alpha")
	if err := os.Remove(filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	tm.WaitFor("a.md was deleted on disk", slowWait)
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	tm.ExpectText("alpha")
	expectNoFile(t, filepath.Join(dir, "a.md"))
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
	quit(t, tm)
}

func TestFileExternalChangeDialogDoesNotStack(t *testing.T) {
	t.Parallel()
	tm, file := externalConflict(t)
	writeFile(t, file, "theirs again\n")
	tm.WaitStable(2500*time.Millisecond, 6*time.Second)
	if n := len(tm.Screen().FindAll("File changed on disk")); n != 1 {
		t.Fatalf("%d external-change dialogs are open", n)
	}
	tm.ClickText("Reload from disk")
	tm.WaitFor("theirs again")
	tm.ExpectNoText("File changed on disk")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	tm.WaitStable(1500*time.Millisecond, 5*time.Second)
	tm.ExpectNoText("File changed on disk")
	quit(t, tm)
}

func TestFileOpenSameFileTwiceReusesTab(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md", "README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	for _, spelling := range []string{"Roadmap.md", "./Roadmap.md", "projects/../Roadmap.md"} {
		tm.Press("alt+2")
		expectActive(tm, "README.md", "sample vault")
		tm.Press("ctrl+o")
		tm.WaitFor("Open File")
		tm.Type(spelling)
		tm.Press("enter")
		expectActive(tm, "Roadmap.md", "# Roadmap")
		expectTabs(tm, "Roadmap.md", "README.md")
	}
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("readme")
	tm.WaitFor("sample vault")
	tm.Press("enter")
	expectActive(tm, "README.md", "sample vault")
	expectTabs(tm, "Roadmap.md", "README.md")
	quit(t, tm)
}

func TestFileOpenPromptRefusesFolder(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("projects")
	tm.WaitFor("That is a folder")
	tm.Press("enter")
	tm.Type("/Slides.md")
	tm.WaitGone("That is a folder")
	tm.Press("enter")
	tm.WaitFor("A first slide")
	tm.ExpectNoText("path is a directory")
	expectTabs(tm, "Slides.md")
	quit(t, tm)
}

func TestFileQuickOpenEscAndEmptyResult(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}, config: autosaveOff})
	tm.WaitFor("# Roadmap")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("zzzqqq")
	tm.WaitFor("No matching files")
	tm.Press("enter")
	tm.Press("esc")
	tm.WaitGone("Quick Open")
	expectTabs(tm, "Roadmap.md")
	tm.Type("still here ")
	tm.ExpectText("still here # Roadmap")
	quit2(t, tm, dontSave)
}
