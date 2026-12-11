package e2e

import (
	"strings"
	"testing"
	"time"
)

func TestQCQuickOpenPreviewClearsWhenNothingMatches(t *testing.T) {
	tm := start(t, launch{dir: sampleVault(t), args: []string{"Roadmap.md"}, cols: 140, rows: 36})
	tm.WaitFor("# Roadmap")
	tm.Press("ctrl+p")
	tm.WaitFor("Search files by name")
	tm.Type("readme")
	tm.WaitFor("Markdown Office sample vault")
	tm.Type("qqqzzz")
	tm.WaitFor("No matching files")
	tm.ExpectNoText("Markdown Office sample vault")
	tm.Close()
}

func TestQCTreeTypeAheadStatusEndsWithTheTypeAhead(t *testing.T) {
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.Press("ctrl+e")
	tm.Type("ro")
	tm.WaitFor("Go to file: ro")
	shown := time.Now()
	tm.WaitGone("Go to file: ro")
	if gone := time.Since(shown); gone > 2500*time.Millisecond {
		t.Fatalf("the type-ahead hint outlived the type-ahead by far: %v", gone)
	}
	tm.Close()
}

func TestQCPreferencesShowAutoForTheDefaultZenWidth(t *testing.T) {
	tm := start(t, launch{args: []string{"Long.md"}, cols: 120, rows: 36})
	tm.WaitFor("# Long file")
	tm.Press("shift+f9")
	s := tm.WaitFor("Zen width")
	_, row, _ := s.Find("Zen width")
	if line := s.Line(row); !strings.Contains(line, "Auto") {
		t.Fatalf("the automatic zen width reads as Auto: %q", line)
	}
	tm.Close()
}

func TestQCQuickOpenLeavesRoomForThePreview(t *testing.T) {
	tm := start(t, launch{dir: sampleVault(t), args: []string{"Roadmap.md"}, cols: 200, rows: 60})
	tm.WaitFor("# Roadmap")
	tm.Press("ctrl+p")
	tm.WaitFor("Search files by name")
	tm.Type("long")
	tm.WaitFor("Line 10: the quick")
	tm.Close()
}

func TestQCTheProductIsCalledMDOEverywhereAUserLooks(t *testing.T) {
	help := runToExit(t, launch{args: []string{"--help"}}, "Usage:", 0)
	if s := help.Screen().Text(); strings.Contains(strings.ToLower(s), "markdown office") {
		t.Fatalf("--help still names Markdown Office:\n%s", s)
	}
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "hello\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 120, rows: 36})
	tm.WaitFor("hello")
	tm.ExpectTitle("notes.md — " + tm.Folder() + " — MDO")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("about")
	tm.WaitFor("Help: About MDO")
	tm.Press("enter")
	s := tm.WaitFor("Write, Mathlines, Deck and Pixels")
	if strings.Contains(strings.ToLower(s.Text()), "markdown office") {
		t.Fatalf("the About dialog still says Markdown Office:\n%s", s.Text())
	}
	tm.Press("esc")
	clickTitleMark(tm)
	s = tm.WaitFor("Color Theme…")
	if strings.Contains(strings.ToLower(s.Text()), "markdown office") {
		t.Fatalf("the Welcome screen still says Markdown Office:\n%s", s.Text())
	}
	tm.Close()
}
