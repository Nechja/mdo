package images

import (
	"path/filepath"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func openPathPrompt(t *testing.T, home string) *rig.Term {
	dir := vault(t, map[string]string{"notes/Day.md": "\n"}, map[string][]byte{"pics/a.png": flag(4, 4)})
	tm := open(t, dir, "notes/Day.md", harness.Launch{Home: home})
	runCommand(tm, "Insert Image from File")
	tm.WaitFor("Search pictures in this folder")
	tm.Type("outside")
	tm.WaitFor("Image from Outside This Folder")
	tm.Press("enter")
	tm.WaitFor("Path to a png, jpeg or gif")
	return tm
}

func TestTabOnEmptyPathDoesNotCrash(t *testing.T) {
	tm := openPathPrompt(t, "")
	tm.Press("tab")
	s := tm.WaitStable(500 * time.Millisecond)
	if s.Contains("crashed and was disabled") {
		t.Fatalf("Tab on an empty path crashed the Images plugin:\n%s", s.Dump())
	}
}

func TestTabCompletesVaultFolder(t *testing.T) {
	tm := openPathPrompt(t, "")
	tm.Type("pics/")
	tm.Press("tab")
	s := tm.WaitStable(500 * time.Millisecond)
	if s.Contains("ppics/") || !s.Contains("pics/a.png") {
		t.Fatalf("Tab after pics/ should give pics/a.png:\n%s", s.Dump())
	}
}

func TestTabCompletesHomeFolder(t *testing.T) {
	home := t.TempDir()
	writeBytes(t, filepath.Join(home, "Pictures", "b.png"), flag(4, 4))
	tm := openPathPrompt(t, home)
	tm.Type("~/Pictures/")
	tm.Press("tab")
	s := tm.WaitStable(500 * time.Millisecond)
	if s.Contains("PPictures") || !s.Contains("~/Pictures/b.png") {
		t.Fatalf("Tab after ~/Pictures/ should give ~/Pictures/b.png:\n%s", s.Dump())
	}
}

func TestTabCompletesFolderWithoutSlash(t *testing.T) {
	tm := openPathPrompt(t, "")
	tm.Type("pic")
	tm.Press("tab")
	tm.WaitFor("pics/")
}
