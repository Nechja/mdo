package deck

import (
	"image/color"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func qc6VaultPictureDeck() map[string]string {
	red := solidPNG(color.NRGBA{200, 10, 10, 255})
	return map[string]string{
		"talks/deck.md": "# Pics\n\n![root](pics/root.png)\n\n---\n\n![abs](/pics/root.png)\n",
		"pics/root.png": red,
	}
}

func TestQC6VaultRootPicturesShowWhilePresentingAsTheyDoInWrite(t *testing.T) {
	tm := start(t, launch{files: qc6VaultPictureDeck(), open: "talks/deck.md"})
	tm.WaitFor("# Pics")
	tm.Press("f5")
	tm.WaitFor("1 / 2")
	if s := tm.WaitStable(500 * time.Millisecond); s.Contains("not found") {
		t.Fatalf("a vault-relative picture that Write shows is not found on the slide:\n%s", s.Dump())
	}
	tm.Press("right")
	tm.WaitFor("2 / 2")
	if s := tm.WaitStable(500 * time.Millisecond); s.Contains("not found") {
		t.Fatalf("a vault-rooted picture that Write shows is not found on the slide:\n%s", s.Dump())
	}
}

func TestQC6VaultRootPicturesAreEmbeddedInTheDeckExport(t *testing.T) {
	tm := start(t, launch{files: qc6VaultPictureDeck(), open: "talks/deck.md"})
	tm.WaitFor("# Pics")
	runPalette(tm, "export to html", "Deck: Export to HTML")
	tm.WaitFor("Exported 2 slides")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "talks", "deck.html"))
	if n := strings.Count(out, `<img src="data:image/png;base64,`); n != 2 {
		t.Fatalf("embedded %d of the 2 vault pictures", n)
	}
}
