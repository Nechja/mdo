package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func TestUJLastExportStaysReachableAfterTheToast(t *testing.T) {
	t.Parallel()
	opener := t.TempDir()
	script, log := filepath.Join(opener, "opener.sh"), filepath.Join(opener, "opened.log")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$1\" >> '"+log+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Env: []string{"MDO_OPENER=" + script}}, "Note.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Note.html")
	tm.WaitFor("Open or Copy Path  Alt+Shift+A")
	tm.WaitGone("Open or Copy Path", 10*time.Second)
	runFromPalette(tm, "Copy Path of Last Export")
	want := filepath.Join(ujRealDir(t, dir), "exports", "Note.html")
	tm.ExpectClipboard(filepath.ToSlash(want))
	runFromPalette(tm, "Open Last Export")
	tm.WaitFor("Opened Note.html")
	if got := harness.ReadFile(t, log); got != want+"\n" {
		t.Fatalf("the opener got %q, want %q", got, want)
	}
}

func TestUJPDFRowShowsAndChangesPaperAndStyle(t *testing.T) {
	if exportChrome() == "" {
		t.Skip("no Chrome or Chromium on PATH")
	}
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Env: []string{"LC_ALL=", "LC_PAPER=en_US.UTF-8"}}, "Note.md")
	exportOpenChooser(tm)
	tm.Type("pdf")
	tm.WaitFor("Letter · Plain")
	tm.WaitFor("Find: pdf")
	tm.Press("esc")
	tm.WaitFor("← → paper · Space style")
	tm.Press("right")
	tm.WaitFor("A4 · Plain")
	tm.Press("space")
	tm.WaitFor("A4 · Light")
	tm.Press("esc")
	tm.WaitGone("A4 · Light")
	config := configFile(t, tm)
	if !strings.Contains(config, `paper = "A4"`) || !strings.Contains(config, `pdf_style = "light"`) {
		t.Fatalf("the PDF choices were not saved:\n%s", config)
	}
}

func TestUJPageBreakAtTheStartOfALineGoesAboveIt(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Quiz.md": "# Quiz\n\n1. One?\n## Answer key\n\n1. Yes.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Quiz.md")
	harness.GoToLine(tm, "4")
	tm.Press("home")
	runFromPalette(tm, "Insert Page Break")
	s := tm.WaitFor("── page break ──")
	x, y := harness.Find(t, s, "── page break ──")
	if cell := s.Cell(x+len([]rune("── page break ──")), y); !cell.Conceal && cell.Fg != cell.Bg {
		t.Fatalf("the raw marker still shows beside the page break line:\n%s", s.Line(y))
	}
	tm.Press("ctrl+s")
	tm.WaitGone("Quiz.md ●")
	got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Quiz.md"))
	if want := "# Quiz\n\n1. One?\n\n<!-- pagebreak -->\n\n## Answer key\n\n1. Yes.\n"; got != want {
		t.Fatalf("file:\n%q\nwant\n%q", got, want)
	}
	tm.Press("up")
	tm.WaitFor("<!-- pagebreak -->")
}
