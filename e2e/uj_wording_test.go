package e2e

import (
	"strings"
	"testing"
)

const wordingArt = "# Art\n\n```pixels\nsize: 8x2\npalette:\n  .: transparent\n  r: #E40303 red\n---\n.rr.....\n........\n```\n"

func TestUJWordingPictureStatusHasNoBacklinksOrWords(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Art.md": wordingArt})
	tm := start(t, launch{dir: dir, args: []string{"Art.md"}, cols: 140, config: "[plugins.pixels]\nfold_source = false\n"})
	tm.WaitFor("```pixels")
	tm.WaitFor("backlinks")
	tm.Press("alt+u")
	tm.WaitFor("Zoom ")
	s := tm.WaitStable(300e6)
	if line := statusLine(s); strings.Contains(line, "backlink") || strings.Contains(line, " words") {
		t.Fatalf("the picture view shows note counters: %q", line)
	}
}

func TestUJWordingNoProjectSearchInANotesFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/notes.md", "# Notes\n")
	tm := start(t, launch{dir: dir, args: []string{"notes.md"}, cols: 120, rows: 40})
	tm.WaitFor("# Notes")
	tm.Press("alt+e")
	menuTitleOpen(t, tm, "Edit")
	s := tm.WaitStable(200e6)
	if s.Contains("Search Project Files") {
		t.Fatalf("a notes folder offers project search:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}
