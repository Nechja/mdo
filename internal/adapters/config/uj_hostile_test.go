package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUJHostileFolderLinksOutsideAreRejected(t *testing.T) {
	f, root := folderFixture(t, "", "[daily]\nfolder = \"Daily\"\ntemplate = \"Forms/Day.md\"\n[notes]\ntemplates_folder = \"Templates\"\n")
	outside := t.TempDir()
	for _, link := range []string{"Daily", "Forms"} {
		if err := os.Symlink(outside, filepath.Join(root, link)); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "Templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, warnings := f.LoadSettings()
	if dailyOption(s, "folder") != "" || dailyOption(s, "template") != "" {
		t.Errorf("a linked folder outside was accepted: %+v", s.Plugins["daily"])
	}
	if s.Notes.TemplatesFolder != "Templates" {
		t.Errorf("an ordinary folder was dropped: %q", s.Notes.TemplatesFolder)
	}
	if len(warnings) != 2 {
		t.Fatalf("want a warning per linked folder, got %v", warnings)
	}
	for _, w := range warnings {
		if strings.Contains(w.Message, outside) {
			t.Errorf("the warning names the absolute target: %s", w.Message)
		}
	}
}
