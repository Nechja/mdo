package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
)

func TestUJStartFolderHomeMdoIsNotAVaultMarker(t *testing.T) {
	base := filepath.ToSlash(t.TempDir())
	home := base + "/home"
	t.Setenv("HOME", home)
	for _, dir := range []string{"home/.mdo", "home/loose"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got, why := vaultOf(home+"/loose/a.md", ""); got != home+"/loose" {
		t.Errorf("a .mdo in the home folder made %s the vault (%s)", got, why)
	}
}

func TestUJStartFolderContainingTheFileWins(t *testing.T) {
	base := filepath.ToSlash(t.TempDir())
	t.Setenv("HOME", base+"/home")
	novel := base + "/home/novel"
	if err := os.MkdirAll(novel+"/manuscript", 0o755); err != nil {
		t.Fatal(err)
	}
	file := novel + "/manuscript/03 Letters.md"
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root, _, why, err := resolveTargets([]target{{path: file}}, settings.Default(), novel)
	if err != nil || root != novel || !strings.Contains(why, "the folder you started mdo in") {
		t.Errorf("open manuscript/03 Letters.md from novel/: vault %s (%s, %v), want %s", root, why, err, novel)
	}
	root, _, _, _ = resolveTargets([]target{{path: file}}, settings.Default(), base+"/home")
	if root != novel+"/manuscript" {
		t.Errorf("started in the home folder: vault %s, want the file's own folder", root)
	}
}

func TestUJStartFolderHostileMdoGetsOneNotice(t *testing.T) {
	one := []ports.ConfigWarning{{File: "/abs/notes/.mdo", Message: `daily.folder = "../x" must stay inside this folder; ignoring it`}}
	if got := folderNotice(one); got != `.mdo: daily.folder = "../x" must stay inside this folder; ignoring it` {
		t.Errorf("one warning: %q", got)
	}
	four := append(one, one[0], one[0], one[0])
	if got := folderNotice(four); got != "4 settings in .mdo ignored" {
		t.Errorf("four warnings: %q", got)
	}
	if folderNotice(nil) != "" {
		t.Error("no warnings should give no notice")
	}
}
