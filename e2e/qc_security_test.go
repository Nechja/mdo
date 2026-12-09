package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAFileNameCannotInjectEscapesThroughTheWindowTitle(t *testing.T) {
	t.Parallel()
	dir := sampleVault(t)
	folder := "evil\x1b]2;pwned\a"
	name := "x\a\x1b]52;c;aGFja2Vk\ay.md"
	writeFile(t, filepath.Join(dir, folder, name), "# Evil\n")
	writeFile(t, filepath.Join(dir, "other", name), "# Twin\n")
	tm := start(t, launch{dir: dir, args: []string{filepath.Join(folder, name), filepath.Join("other", name)}})
	tm.WaitFor("# Twin")
	tm.Press("alt+1")
	s := tm.WaitFor("# Evil")
	if strings.Contains(s.Title, "pwned") || strings.ContainsAny(s.Title, "\a\x1b") {
		t.Fatalf("the title was taken over by the file name: %q", s.Title)
	}
	tm.Press("ctrl+n")
	s = tm.WaitFor("Untitled-1")
	if len(s.Clipboard) > 0 {
		t.Fatalf("a file name wrote to the clipboard through the title: %+v", s.Clipboard)
	}
	quit(t, tm)
}
