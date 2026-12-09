package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestAFileNameCannotInjectEscapesThroughTheWindowTitle(t *testing.T) {
	t.Parallel()
	dir := sampleVault(t)
	name := "x\a\x1b]52;c;aGFja2Vk\ay.md"
	writeFile(t, filepath.Join(dir, "evil\x1b]2;pwned\a", name), "# Evil\n")
	tm := start(t, launch{dir: dir, args: []string{filepath.Join("evil\x1b]2;pwned\a", name)}})
	tm.WaitFor("# Evil")
	s := tm.WaitForFunc("the window title to name the file", func(s *rig.Screen) bool { return strings.Contains(s.Title, "y.md") })
	if len(s.Clipboard) > 0 {
		t.Fatalf("a file name wrote to the clipboard: %+v", s.Clipboard)
	}
	if strings.ContainsAny(s.Title, "\a\x1b") || strings.Contains(s.Title, "pwned") && !strings.Contains(s.Title, "y.md") {
		t.Fatalf("the title carries control characters or was replaced: %q", s.Title)
	}
	quit(t, tm)
}
