package pixels

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJNewPictureEscStepsBackKeepingTheAnswers(t *testing.T) {
	t.Parallel()
	tm := openArt(t, artNote, harness.Launch{Cols: 120, Rows: 36})
	runFromPalette(tm, "New Picture")
	tm.WaitFor("Picture name")
	tm.Press("ctrl+a")
	tm.Type("Logo")
	tm.Press("enter")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("ctrl+a")
	tm.Type("24x12")
	tm.Press("enter")
	tm.WaitFor("Palette for the")
	tm.Press("esc")
	s := tm.WaitFor("Canvas size in pixels")
	if !s.Contains("24x12") {
		t.Fatalf("Esc on the palette lost the size:\n%s", s.Text())
	}
	tm.Press("esc")
	s = tm.WaitFor("Picture name")
	if !s.Contains("Logo") {
		t.Fatalf("Esc on the size lost the name:\n%s", s.Text())
	}
	tm.Press("enter")
	s = tm.WaitFor("Canvas size in pixels")
	if !s.Contains("24x12") {
		t.Fatalf("going forward again lost the size:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Palette for the")
	tm.Press("enter")
	tm.WaitFor("24×12 px")
	s = tm.WaitFor("Logo.md")
	if s.Contains("Untitled-1") {
		t.Fatalf("the picture tab is not named from the answer:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("size: 24x12")
	tm.Press("ctrl+s")
	path := filepath.Join(tm.Dir(), "Logo.md")
	tm.WaitForFunc("Logo.md on disk", func(*rig.Screen) bool {
		data, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(data), "# Logo") && strings.Contains(string(data), "```pixels")
	})
	harness.Quit(t, tm)
}

func TestUJNewPictureInAHomeFolderAsksWhereToSave(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	harness.WriteFile(t, filepath.Join(home, "Art.md"), artNote)
	tm := start(t, harness.Launch{Dir: home, Home: home, Args: []string{"Art.md"}, Cols: 120, Rows: 36})
	tm.WaitFor("```pixels")
	runFromPalette(tm, "New Picture")
	tm.WaitFor("Picture name")
	tm.Press("ctrl+a")
	tm.Type("Logo")
	tm.Press("enter")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("enter")
	tm.WaitFor("Palette for the")
	tm.Press("enter")
	tm.WaitFor("Save As")
	if _, err := os.Stat(filepath.Join(home, "Logo.md")); err == nil {
		t.Fatal("the picture was saved straight into the home folder")
	}
	tm.Press("ctrl+a")
	tm.Type("pictures/Logo.md")
	tm.Press("enter")
	tm.WaitForFunc("Logo.md saved where asked", func(*rig.Screen) bool {
		data, err := os.ReadFile(filepath.Join(home, "pictures", "Logo.md"))
		return err == nil && strings.Contains(string(data), "```pixels")
	})
	if _, err := os.Stat(filepath.Join(home, "Logo.md")); err == nil {
		t.Fatal("the picture was also saved into the home folder")
	}
	harness.Quit(t, tm)
}
