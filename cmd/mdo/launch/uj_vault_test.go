package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUJVaultOfWalksUpToAMarkedFolder(t *testing.T) {
	base := filepath.ToSlash(t.TempDir())
	for _, dir := range []string{"marked/.mdo", "marked/some/dir", "repo/.git", "repo/docs/guide", "nested/.git", "nested/inner/.obsidian", "nested/inner/a"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ file, want string }{
		{"marked/some/dir/file.md", "marked"},
		{"repo/docs/guide/x.md", "repo"},
		{"nested/inner/a/x.md", "nested/inner"},
	} {
		if got, _ := vaultOf(base+"/"+tc.file, ""); got != base+"/"+tc.want {
			t.Errorf("vaultOf(%s) = %s, want %s", tc.file, got, base+"/"+tc.want)
		}
	}
	if isRepoTop("/", "/home/someone") || isRepoTop("/home/someone", "/home/someone") || isRepoTop("/home", "/home/someone") {
		t.Error("a git repository at or above the home folder must not become the vault")
	}
}
