//go:build linux

package osfs

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWritingKeepsSetgidAndExtendedAttributes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.md")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, 0o2664|os.ModeSetgid); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(p)
	xattr := syscall.Setxattr(p, "user.mdo.test", []byte("kept"), 0) == nil
	if !xattr {
		t.Log("extended attributes unsupported here")
	}
	if err := New(dir).WriteFile("a.md", []byte("y")); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(p)
	if after.Mode() != before.Mode() {
		t.Fatalf("mode %v became %v", before.Mode(), after.Mode())
	}
	if xattr {
		value := make([]byte, 16)
		n, err := syscall.Getxattr(p, "user.mdo.test", value)
		if err != nil || string(value[:n]) != "kept" {
			t.Fatalf("extended attribute lost: %q %v", value[:max(n, 0)], err)
		}
	}
}
