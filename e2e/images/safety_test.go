package images

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestCopyingAPictureNeverWritesThroughALinkedAssetsFolderOrCopiesAFakePicture(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Day.md": "\n"}, nil)
	outside, elsewhere := t.TempDir(), t.TempDir()
	real := filepath.Join(outside, "drop.png")
	writeBytes(t, real, flag(16, 8))
	fake := filepath.Join(outside, "environ.png")
	harness.WriteFile(t, fake, "HOME=/home/me\nTOKEN=secret\n")
	tm := open(t, dir, "Day.md", harness.Launch{})

	tm.Paste(fake)
	tm.WaitFor("not a picture MDO can read")
	if _, err := os.Stat(filepath.Join(dir, "assets", "environ.png")); err == nil {
		t.Fatal("a file that is not a picture was copied into the vault")
	}

	if err := os.Symlink(elsewhere, filepath.Join(dir, "assets")); err != nil {
		t.Fatal(err)
	}
	tm.Paste(real)
	tm.WaitFor("Copy the picture: the assets folder")
	if entries, _ := os.ReadDir(elsewhere); len(entries) > 0 {
		t.Fatalf("the copy went through the linked assets folder: %v", entries)
	}
	harness.Quit(t, tm)
}
