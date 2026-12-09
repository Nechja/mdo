package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVaultOfAFileOpenedFromTheShell(t *testing.T) {
	base := filepath.ToSlash(t.TempDir())
	for _, dir := range []string{"obsidian/.obsidian", "obsidian/journal/2026", "notes/sub", "notes2", "plain/sub"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		file, configured, want string
	}{
		{"obsidian/journal/2026/today.md", "", "obsidian"},
		{"obsidian/top.md", "", "obsidian"},
		{"plain/sub/x.md", "", "plain/sub"},
		{"notes/sub/x.md", base + "/notes", "notes"},
		{"notes2/x.md", base + "/notes", "notes2"},
		{"plain/sub/x.md", base + "/notes", "plain/sub"},
	} {
		if got, _ := vaultOf(base+"/"+tc.file, tc.configured); got != base+"/"+tc.want {
			t.Errorf("vaultOf(%s, %q) = %s, want %s", tc.file, tc.configured, got, base+"/"+tc.want)
		}
	}
}
