package images

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

var qc6ImgSrc = regexp.MustCompile(`<img src="([^"]+)"`)

func TestQC6ExportedPicturesThatWriteFindsInTheVaultRootAreNotBroken(t *testing.T) {
	note := "# Note\n\n![near](../pics/flag.png)\n\n![root](pics/flag.png)\n\n![rooted](/pics/flag.png)\n"
	dir := vault(t, map[string]string{"talks/note.md": note}, map[string][]byte{"pics/flag.png": flag(16, 8)})
	tm := open(t, dir, "talks/note.md", harness.Launch{})
	waitForPicture(t, tm, rigColor(red), rigColor(red), 3*16*2)
	runCommand(tm, "Export as HTML")
	tm.WaitFor("Save to")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	out := readFile(t, filepath.Join(dir, "exports", "talks", "note.html"))
	sources := qc6ImgSrc.FindAllStringSubmatch(out, -1)
	if len(sources) != 3 {
		t.Fatalf("want 3 pictures in the export, got %d", len(sources))
	}
	for _, m := range sources {
		file, err := url.PathUnescape(m[1])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "exports", "talks", filepath.FromSlash(file))); err != nil {
			t.Errorf("the exported picture %q does not lead to the file Write shows", m[1])
		}
	}
	harness.Quit(t, tm)
}

func TestQC6AWikiPictureEmbedExportsAsThePictureWriteShows(t *testing.T) {
	note := "# Note\n\n![[flag.png]]\n\n![[flag.png|the flag]]\n"
	dir := vault(t, map[string]string{"talks/note.md": note}, map[string][]byte{"assets/flag.png": flag(16, 8)})
	tm := open(t, dir, "talks/note.md", harness.Launch{})
	waitForPicture(t, tm, rigColor(red), rigColor(red), 2*16*2)
	runCommand(tm, "Export as HTML")
	tm.WaitFor("Save to")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	out := readFile(t, filepath.Join(dir, "exports", "talks", "note.html"))
	sources := qc6ImgSrc.FindAllStringSubmatch(out, -1)
	if len(sources) != 2 {
		t.Fatalf("want both wiki embeds exported as pictures, got %d:\n%s", len(sources), out[strings.Index(out, "<main>"):])
	}
	for _, m := range sources {
		file, err := url.PathUnescape(m[1])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, "exports", "talks", filepath.FromSlash(file))); err != nil {
			t.Errorf("the exported picture %q does not lead to the file Write shows", m[1])
		}
	}
	if !strings.Contains(out, `alt="the flag"`) {
		t.Errorf("the alias is not the alt text")
	}
	harness.Quit(t, tm)
}
