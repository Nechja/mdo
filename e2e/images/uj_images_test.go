package images

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func waitSaved(t *testing.T, tm *rig.Term, path, want string) {
	t.Helper()
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool { return readFile(t, path) == want })
}

func TestUJOutsidePictureSelectsTheAltText(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"notes/Day.md": "\n"}, nil)
	from := filepath.Join(t.TempDir(), "cat.png")
	writeBytes(t, from, flag(8, 4))
	tm := open(t, dir, "notes/Day.md", harness.Launch{})
	runCommand(tm, "Insert Image from File")
	tm.WaitFor("Search pictures in this folder")
	tm.Type("outside")
	tm.WaitFor("Image from Outside This Folder")
	tm.Press("enter")
	tm.WaitFor("Path to a png, jpeg or gif")
	tm.Type(from)
	tm.Press("enter")
	tm.WaitFor("3 selected")
	tm.Type("Our cat")
	waitSaved(t, tm, filepath.Join(dir, "notes/Day.md"), "![Our cat](assets/cat.png)\n")
	harness.Quit(t, tm)
}

func TestUJTypingAPathInTheImagePickerInsertsThatPicture(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeBytes(t, filepath.Join(home, "Pictures", "dog.png"), flag(8, 4))
	dir := vault(t, map[string]string{"notes/Day.md": "\n"}, map[string][]byte{"pics/a.png": flag(4, 4)})
	tm := open(t, dir, "notes/Day.md", harness.Launch{Home: home})
	runCommand(tm, "Insert Image from File")
	tm.WaitFor("Search pictures in this folder")
	tm.Type("~/Pictures/dog.png")
	tm.WaitFor("Insert ~/Pictures/dog.png")
	tm.Press("enter")
	tm.WaitFor("3 selected")
	if _, err := os.Stat(filepath.Join(dir, "notes", "assets", "dog.png")); err != nil {
		t.Fatalf("the typed picture was not copied: %v", err)
	}
	tm.Press("end")
	waitSaved(t, tm, filepath.Join(dir, "notes/Day.md"), "![dog](assets/dog.png)\n")
	harness.Quit(t, tm)
}

func TestUJTypingAFolderPathInTheImagePickerOpensThePathPrompt(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeBytes(t, filepath.Join(home, "Pictures", "dog.png"), flag(8, 4))
	dir := vault(t, map[string]string{"notes/Day.md": "\n"}, nil)
	tm := open(t, dir, "notes/Day.md", harness.Launch{Home: home})
	runCommand(tm, "Insert Image from File")
	tm.WaitFor("Search pictures in this folder")
	tm.Type("~/Pictures/")
	tm.WaitFor("Insert ~/Pictures/")
	tm.Press("enter")
	s := tm.WaitFor("Path to a png, jpeg or gif")
	if !strings.Contains(s.Text(), "~/Pictures/") {
		t.Fatalf("the path prompt lost the typed folder:\n%s", s.Text())
	}
	tm.Press("tab")
	tm.WaitFor("~/Pictures/dog.png")
	harness.Quit(t, tm)
}
