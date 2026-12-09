package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/settings"
)

func TestUJSetupStartingFolderWinsOverTheVaultSetting(t *testing.T) {
	base := filepath.ToSlash(t.TempDir())
	home := base + "/home"
	for _, dir := range []string{"home/Notes", "home/code/proj", "home/Notes/Projects"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	configured := home + "/Notes"
	for _, tc := range []struct{ cwd, configured, want, why string }{
		{home + "/code/proj", configured, home + "/code/proj", "the folder you started mdo in"},
		{home, configured, configured, "your notes folder setting"},
		{home, "", home, "the folder you started mdo in"},
		{"/", configured, configured, "your notes folder setting"},
	} {
		root, why := startingRoot(tc.cwd, tc.configured)
		if root != tc.want || !strings.Contains(why, tc.why) {
			t.Errorf("startingRoot(%s, %q) = %s (%s), want %s (%s)", tc.cwd, tc.configured, root, why, tc.want, tc.why)
		}
	}
}

func TestUJSetupOpeningAFileExplainsWhichFolderOpened(t *testing.T) {
	base := filepath.ToSlash(t.TempDir())
	t.Setenv("HOME", base+"/home")
	for _, dir := range []string{"home/Notes/.git", "home/Notes/Projects", "home/loose", "home/marked/.mdo", "home/marked/deep"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ file, want, why string }{
		{"home/Notes/Projects/garden.md", "home/Notes", "the nearest folder with .git"},
		{"home/marked/deep/a.md", "home/marked", "the nearest folder with .mdo"},
		{"home/loose/a.md", "home/loose", "the file's own folder"},
	} {
		if err := os.WriteFile(filepath.Join(base, tc.file), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		root, _, why, err := resolveTargets([]target{{path: base + "/" + tc.file}}, settings.Default(), "/")
		if err != nil || root != base+"/"+tc.want || !strings.Contains(why, tc.why) {
			t.Errorf("open %s: vault %s (%s, %v), want %s (%s)", tc.file, root, why, err, tc.want, tc.why)
		}
	}
	root, _, why, err := resolveTargets([]target{{path: base + "/home/loose"}}, settings.Default(), "/")
	if err != nil || root != base+"/home/loose" || !strings.Contains(why, "the folder you named") {
		t.Errorf("open a folder: %s (%s, %v)", root, why, err)
	}
}

func TestUJSetupHelpSaysWhichFolderOpens(t *testing.T) {
	for _, want := range []string{"open the current folder", "home folder: the notes folder set in Preferences", ".mdo, .obsidian or .git", "notes folder set in Preferences if it"} {
		if !strings.Contains(usage, want) {
			t.Errorf("--help does not say %q:\n%s", want, usage)
		}
	}
}
