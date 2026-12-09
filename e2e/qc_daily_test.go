package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

func TestQCMigratedAutosaveSurvivesALayoutSave(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	note := filepath.Join(dir, "a.md")
	writeFile(t, note, "hello\n")
	config := "[ui]\nreduced_motion = true\n[autosave]\nmode = \"off\"\ndelay_ms = 1500\n"
	tm := start(t, launch{dir: dir, home: home, args: []string{"a.md"}, config: config})
	tm.WaitFor("hello")
	tm.Press("ctrl+\\")
	tm.WaitGone("▤ Files")
	tm.Press("ctrl+\\")
	tm.WaitFor("▤ Files")
	quit(t, tm)
	written := readFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))
	if !strings.Contains(written, `mode = "after-delay"`) {
		t.Fatalf("a layout save wrote the old autosave default back:\n%s", written)
	}

	tm = start(t, launch{dir: dir, home: home, args: []string{"a.md"}})
	tm.WaitFor("hello")
	tm.Press("ctrl+end")
	tm.Type("typed")
	waitFileContains(t, note, "hello\ntyped\n")
	quit(t, tm)
}

func TestQCTreeRenameCannotMoveANoteOutOfTheVault(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "vault")
	writeFile(t, filepath.Join(dir, "notes", "keep.md"), "keep\n")
	tm := start(t, launch{dir: dir, cols: 80, rows: 24})
	tm.WaitFor("notes")
	tm.Press("ctrl+e")
	tm.Press("right")
	tm.WaitFor("keep.md")
	tm.Press("down")
	tm.Press("f2")
	tm.WaitFor("New name for keep.md")
	tm.Press("ctrl+a")
	tm.Type("../../escaped.md")
	tm.ExpectText("outside the notes folder")
	tm.Press("enter")
	tm.ExpectText("outside the notes folder")
	expectNoFile(t, filepath.Join(parent, "escaped.md"))
	expectFile(t, filepath.Join(dir, "notes", "keep.md"), "keep\n")
	tm.Press("esc")
	tm.Press("ctrl+e")
	tm.Close()
}

func TestQCTreeNewFileCannotLandOutsideTheVault(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "vault")
	writeFile(t, filepath.Join(dir, "a.md"), "a\n")
	tm := start(t, launch{dir: dir, cols: 80, rows: 24})
	tm.WaitFor("a.md")
	tm.Press("f1")
	tm.Type("New File in Folder")
	tm.WaitFor("New File in Folder…")
	tm.Press("enter")
	tm.WaitFor("Create in the top of the notes folder")
	tm.Type("../stray")
	tm.ExpectText("outside the notes folder")
	tm.Press("enter")
	tm.ExpectText("outside the notes folder")
	expectNoFile(t, filepath.Join(parent, "stray.md"))
	tm.Close()
}

func TestQCDailyNoteNameStaysOneFileWhateverTheDateFormat(t *testing.T) {
	for _, layout := range []string{"01/02/2006", "Mon Jan 2 15:04"} {
		t.Run(strings.ReplaceAll(layout, "/", "-"), func(t *testing.T) {
			dir := t.TempDir()
			config := "date_format = \"" + layout + "\"\n[ui]\n"
			tm := start(t, launch{dir: dir, config: config, keyboard: rig.KeyboardKitty, cols: 80, rows: 24})
			tm.WaitFor("Welcome")
			tm.Press("alt+shift+d")
			now := time.Now()
			midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			today := midnight.Format("2006-01-02")
			tm.WaitFor(today + ".md ×")
			expectFile(t, filepath.Join(dir, "journal", today+".md"), "# "+midnight.Format(layout)+"\n\n")
			quit(t, tm)
		})
	}
}

func TestQCRecoveredUntitledDraftKeepsItsExactText(t *testing.T) {
	dir := t.TempDir()
	home := t.TempDir()
	tm := start(t, launch{dir: dir, home: home, cols: 80, rows: 24})
	tm.WaitFor("Welcome")
	tm.Press("ctrl+n")
	tm.Type("draft without newline")
	qa3Eventually(t, "the draft reaches the recovery folder", func() bool {
		return qa3RecoveryHolding(home, "draft without newline")
	})
	tm.Close()

	tm = start(t, launch{dir: dir, home: home, cols: 80, rows: 24})
	tm.WaitFor("Restored unsaved documents")
	tm.ExpectText("1 draft without newline")
	tm.ExpectNoText("   2 ", 300*time.Millisecond)
	tm.Close()
}

func TestQCMultiLinePasteIntoReplaceKeepsEveryLine(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "f.md")
	writeFile(t, note, "one\nx one y\n")
	tm := start(t, launch{dir: dir, args: []string{"f.md"}, config: autosaveOff, cols: 80, rows: 24})
	tm.WaitFor("x one y")
	tm.Press("ctrl+r")
	tm.WaitFor("Replace   All")
	tm.Press("tab")
	tm.Paste("a$1\\b\nc")
	tm.WaitFor(`a$$1\\b\nc`)
	tm.Press("alt+a")
	tm.WaitFor("Replaced 2 occurrences")
	tm.Press("esc")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved f.md")
	expectFile(t, note, "a$1\\b\nc\nx a$1\\b\nc y\n")
	quit(t, tm)
}

func TestQCMixedLineEndingsStayVisibleAndClickableAt80Columns(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "m.md")
	writeFile(t, note, "a\r\nb\nc\r\n")
	tm := start(t, launch{dir: dir, args: []string{"m.md"}, config: autosaveOff, cols: 80, rows: 24})
	tm.WaitFor("m.md ×")
	rowContains(tm, statusRow(tm), "Mixed")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved m.md")
	expectFile(t, note, "a\r\nb\nc\r\n")
	x := findOnRow(t, tm.Screen(), statusRow(tm), "Mixed")
	tm.Click(x+1, statusRow(tm))
	rowLacks(tm, statusRow(tm), "Mixed")
	tm.WaitFor("m.md ●")
	tm.Press("ctrl+s")
	tm.WaitFor("m.md ×")
	expectFile(t, note, "a\r\nb\r\nc\r\n")
	quit(t, tm)
}

func TestQCOpenErrorsNameTheFileWithoutRawGoErrors(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "home.md"), "see [[locked]]\n")
	writeFile(t, filepath.Join(dir, "blob.md"), "abc\x00def")
	writeFile(t, filepath.Join(dir, "locked.md"), "secret\n")
	if err := os.Chmod(filepath.Join(dir, "locked.md"), 0); err != nil {
		t.Fatal(err)
	}
	tm := start(t, launch{dir: dir, args: []string{"home.md"}, cols: 100, rows: 30})
	tm.WaitFor("see [[locked]]")
	tm.Press("ctrl+p")
	tm.Type("blob")
	tm.WaitFor("blob.md")
	tm.Press("enter")
	tm.WaitFor("blob.md: file looks binary")
	tm.Press("right", "right", "right", "right", "right", "right", "right")
	tm.Press("ctrl+]")
	tm.WaitFor("Could not open locked.md: permission denied")
	tm.ExpectNoText("Create note")
	if s := tm.Screen().Text(); strings.Contains(s, "open "+dir) || strings.Contains(s, "open /") {
		t.Fatalf("a raw Go error reached the screen:\n%s", s)
	}
	quit(t, tm)
}

func TestQCQuittingDuringACellEditAsksInsteadOfLosingIt(t *testing.T) {
	dir := sampleVault(t)
	budget := filepath.Join(dir, "projects", "Budget.md")
	tm := start(t, launch{dir: dir, args: []string{"projects/Budget.md"}, cols: 100, rows: 30})
	tm.WaitFor("Back to")
	tm.Press("ctrl+end", "up", "up")
	tm.Press("alt+a")
	tm.WaitFor("Cell A3")
	tm.Press("f2")
	tm.Press("ctrl+a")
	tm.Type("999")
	tm.WaitFor("fx 999")
	tm.Press("ctrl+q")
	tm.WaitFor("Edit in progress")
	tm.Press("enter")
	tm.WaitGone("Edit in progress")
	tm.Press("enter")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if got := readFile(t, budget); !strings.Contains(got, "| 999 ") {
		t.Fatalf("the finished cell edit was not saved on quit:\n%s", got)
	}
}

func TestQCCtrlSRightAfterAnOutsideWriteAsksInsteadOfOverwriting(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "a.md")
	writeFile(t, note, "hello\n")
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, config: autosaveOff, cols: 80, rows: 24})
	tm.WaitFor("hello")
	tm.Type("mine ")
	tm.WaitFor("a.md ●")
	writeFile(t, note, "theirs\n")
	tm.Press("ctrl+s")
	tm.WaitFor("File changed on disk")
	expectFile(t, note, "theirs\n")
	tm.ClickText("Keep This Version")
	tm.WaitGone("File changed on disk")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved a.md")
	expectFile(t, note, "mine hello\n")
	quit(t, tm)
}

func TestQCLeavingASheetOnAGrownRowDoesNotSaveTheBlankRow(t *testing.T) {
	for _, leave := range []string{"ctrl+q", "close"} {
		t.Run(leave, func(t *testing.T) {
			dir := sampleVault(t)
			budget := filepath.Join(dir, "projects", "Budget.md")
			original := readFile(t, budget)
			tm := start(t, launch{dir: dir, args: []string{"projects/Budget.md", "Roadmap.md"}, cols: 100, rows: 30})
			tm.WaitFor("Roadmap.md")
			tm.Press("alt+1")
			tm.WaitFor("Back to")
			tm.Press("ctrl+end", "up", "up")
			tm.Press("alt+a")
			tm.WaitFor("Cell A3")
			tm.Type("Feb")
			tm.Press("tab")
			tm.WaitFor("Cell B3")
			tm.Type("1400")
			tm.Press("enter")
			tm.WaitFor("5  Total")
			if leave == "ctrl+q" {
				tm.Press("ctrl+q")
				if code := tm.WaitExit(); code != 0 {
					t.Fatalf("exit code %d", code)
				}
			} else {
				x := closeX(t, tm, "Budget.md")
				tm.Click(x, tabRow)
				tm.WaitGone("Budget.md ×")
				quit(t, tm)
			}
			if got := readFile(t, budget); !strings.Contains(got, "1400") || strings.Count(got, "\n") != strings.Count(original, "\n") {
				t.Fatalf("leaving the sheet wrote the unused row:\n%s", got)
			}
		})
	}
}

func TestQCCancellingTheCloseOfASheetKeepsTheGridOpen(t *testing.T) {
	dir := sampleVault(t)
	tm := start(t, launch{dir: dir, args: []string{"projects/Budget.md"}, config: autosaveOff, cols: 100, rows: 30})
	tm.WaitFor("Back to")
	tm.Press("ctrl+end", "up", "up")
	tm.Press("alt+a")
	tm.WaitFor("Cell A3")
	tm.Type("Mar")
	tm.Press("enter")
	tm.WaitFor("Budget.md ●")
	x := closeX(t, tm, "Budget.md")
	tm.Click(x, tabRow)
	tm.WaitFor("Save changes to Budget.md?")
	tm.Press("esc")
	tm.WaitGone("Save changes to Budget.md?")
	tm.WaitFor("Cell A")
	tm.ExpectText("3  Mar")
	tm.Close()
}

func TestQCAnEditJustBelowATableDoesNotRealignIt(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "t.md")
	table := "| a | b |\n|---|---|\n| longer | x |\n"
	writeFile(t, note, table+"teh end\n")
	tm := start(t, launch{dir: dir, args: []string{"t.md"}, config: autosaveOff, cols: 80, rows: 24})
	tm.WaitFor("teh end")
	tm.Press("down", "down", "end", "left")
	tm.Press("ctrl+r")
	tm.Type("teh")
	tm.Press("tab")
	tm.Type("the")
	tm.Press("alt+a")
	tm.WaitFor("the end")
	tm.Press("esc")
	tm.Press("left")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved t.md")
	expectFile(t, note, table+"the end\n")
	quit(t, tm)
}

func TestQCDiscardingAnOpenCellEditQuitsWithoutWritingIt(t *testing.T) {
	dir := sampleVault(t)
	budget := filepath.Join(dir, "projects", "Budget.md")
	original := readFile(t, budget)
	tm := start(t, launch{dir: dir, args: []string{"projects/Budget.md"}, cols: 100, rows: 30})
	tm.WaitFor("Back to")
	tm.Press("ctrl+end", "up", "up")
	tm.Press("alt+a")
	tm.WaitFor("Cell A3")
	tm.Press("f2")
	tm.Type("999")
	tm.Press("ctrl+q")
	tm.WaitFor("Discard Edit")
	tm.Click(tm.Screen().FindAll("Discard Edit")[0].X, tm.Screen().FindAll("Discard Edit")[0].Y)
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if got := readFile(t, budget); got != original {
		t.Fatalf("a discarded cell edit reached the file:\n%s", got)
	}
}

func clickTitleMark(tm *rig.Term) {
	if !strings.Contains(tm.Screen().Line(0), "▌") {
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type("Welcome")
		tm.WaitFor("Help: Welcome")
		tm.Press("enter")
		return
	}
	cols, _ := tm.Screen().Size()
	tm.Click(cols-2, 0)
}
