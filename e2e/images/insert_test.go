package images

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestInsertImagePicksAPictureFromTheVault(t *testing.T) {
	t.Parallel()
	dir := vault(t,
		map[string]string{"notes/Day.md": "Today:\n\na\nb\nc\nd\ne\nf\ng\nh\ni\nj\n"},
		map[string][]byte{"pics/sunset.png": flag(40, 20), "pics/other.gif": nil},
	)
	tm := open(t, dir, "notes/Day.md", harness.Launch{})
	tm.Press("down")
	runCommand(tm, "Insert Image from File")
	tm.WaitFor("Search pictures in this folder")
	tm.Type("sunset")
	tm.WaitFor("40×20 png")
	tm.SnapshotPNG("picker")
	tm.Press("enter")
	tm.WaitFor("![sunset](../pics/sunset.png)")
	waitForPicture(t, tm, rigColor(red), rigColor(red), 40*5)
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool {
		return strings.HasPrefix(readFile(t, filepath.Join(dir, "notes/Day.md")), "Today:\n![sunset](../pics/sunset.png)\na\n")
	})
	harness.Quit(t, tm)
}

func TestInsertImageFromOutsideTheVaultCopiesItIntoAssets(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"notes/Day.md": "\n"}, nil)
	outside := t.TempDir()
	first, second := filepath.Join(outside, "a", "my photo.png"), filepath.Join(outside, "b", "my photo.png")
	writeBytes(t, first, flag(20, 10))
	writeBytes(t, second, flag(22, 10))
	tm := open(t, dir, "notes/Day.md", harness.Launch{})
	links := []string{"![my photo](assets/my%20photo.png)", "![my photo](assets/my%20photo-1.png)", "![my photo](assets/my%20photo.png)"}
	for i, from := range []string{first, second, first} {
		if i > 0 {
			tm.Press("enter")
		}
		runCommand(tm, "Insert Image from File")
		tm.WaitFor("Search pictures in this folder")
		tm.Type("outside")
		tm.WaitFor("Image from Outside This Folder")
		tm.Press("enter")
		tm.WaitFor("Path to a png, jpeg or gif")
		tm.Type(from)
		tm.Press("enter")
		tm.WaitFor(fmt.Sprintf("%d selected", len("my photo")))
		tm.Press("end")
		tm.WaitFor(fmt.Sprintf("Ln %d, Col %d", i+1, len(links[i])+1))
	}
	tm.WaitFor("![my photo](assets/my%20photo-1.png)")
	for name, want := range map[string]string{"my photo.png": first, "my photo-1.png": second} {
		got, err := os.ReadFile(filepath.Join(dir, "notes", "assets", name))
		if err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(want); !bytes.Equal(got, data) {
			t.Fatalf("assets/%s is not a copy of %s", name, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "notes", "assets", "my photo-2.png")); err == nil {
		t.Fatal("the same picture was copied twice")
	}
	tm.Press("ctrl+s")
	tm.WaitForFunc("saved", func(*rig.Screen) bool {
		return readFile(t, filepath.Join(dir, "notes/Day.md")) == strings.Join(links, "\n")+"\n"
	})
	harness.Quit(t, tm)
}

func TestPastingAPathToAPictureInsertsAnImageLink(t *testing.T) {
	t.Parallel()
	dir := vault(t, map[string]string{"Day.md": "\n"}, map[string][]byte{"in/vault.png": flag(16, 8)})
	outside := t.TempDir()
	dropped := filepath.Join(outside, "drop.png")
	writeBytes(t, dropped, flag(16, 8))
	harness.WriteFile(t, filepath.Join(outside, "notes.txt"), "text")
	tm := open(t, dir, "Day.md", harness.Launch{})
	tm.Paste("'" + dropped + "'")
	tm.WaitFor("![drop](assets/drop.png)")
	tm.Press("enter")
	tm.Paste(filepath.Join(dir, "in", "vault.png"))
	tm.WaitFor("![vault](in/vault.png)")
	tm.Press("enter")
	tm.Paste(filepath.Join(outside, "notes.txt"))
	tm.WaitFor(filepath.Join(outside, "notes.txt"))
	if _, err := os.Stat(filepath.Join(dir, "assets", "drop.png")); err != nil {
		t.Fatalf("the dropped picture was not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets", "vault.png")); err == nil {
		t.Fatal("a picture already in the vault was copied")
	}
	harness.Quit(t, tm)
}
