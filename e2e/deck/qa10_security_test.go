package deck

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA10HTMLExportEmbedsOnlyPicturesInsideTheVault(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	secret := "-----BEGIN OPENSSH PRIVATE KEY----- not really"
	harness.WriteFile(t, filepath.Join(outside, "id_ed25519"), secret)
	harness.WriteFile(t, filepath.Join(outside, "away.png"), qa9Picture(t))
	source := "## Pictures\n\n![key](logo.png)\n\n![ok](ok.png)\n\n![up](../" + filepath.Base(outside) + "/away.png)\n\n![abs](" + filepath.Join(outside, "away.png") + ")\n"
	tm := start(t, launch{files: map[string]string{"deck.md": source, "ok.png": qa9Picture(t)}, open: "deck.md"})
	if err := os.Symlink(filepath.Join(outside, "id_ed25519"), filepath.Join(tm.Dir(), "logo.png")); err != nil {
		t.Fatal(err)
	}
	tm.WaitFor("## Pictures")
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("2 pictures left")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "deck.html"))
	encodedSecret := base64.StdEncoding.EncodeToString([]byte(secret))
	encodedPicture := base64.StdEncoding.EncodeToString([]byte(qa9Picture(t)))
	if strings.Contains(out, encodedSecret[:24]) || strings.Contains(out, "OPENSSH") {
		t.Fatal("the export carries the file a symlink pointed at outside the vault")
	}
	if strings.Count(out, encodedPicture) != 1 {
		t.Fatalf("the picture inside the vault should be embedded once and the outside copies left out, found %d", strings.Count(out, encodedPicture))
	}
	if strings.Count(out, "data:image/svg+xml;base64,") < 3 {
		t.Fatal("pictures left out should show the placeholder")
	}
	quit(t, tm)
}

func TestQA10ExportRefusesALinkedTargetAndAsksBeforeReplacingAForeignFile(t *testing.T) {
	t.Parallel()
	outside := t.TempDir()
	harness.WriteFile(t, filepath.Join(outside, "bashrc"), "export PATH=keep-me\n")
	tm := start(t, launch{files: map[string]string{"talk.md": "## Hello\n", "notes.md": "## Notes\n", "exports/notes.html": "<p>my own page</p>\n"}, open: "talk.md"})
	if err := os.Symlink(filepath.Join(outside, "bashrc"), filepath.Join(tm.Dir(), "exports", "talk.html")); err != nil {
		t.Fatal(err)
	}
	tm.WaitFor("## Hello")
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("Not exporting to exports/talk.html")
	if got := harness.ReadFile(t, filepath.Join(outside, "bashrc")); got != "export PATH=keep-me\n" {
		t.Fatalf("the export wrote through the link: %q", got)
	}
	quit(t, tm)

	tm = start(t, launch{files: map[string]string{"notes.md": "## Notes\n", "exports/notes.html": "<p>my own page</p>\n"}, open: "notes.md"})
	tm.WaitFor("## Notes")
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("already exists and was not exported")
	tm.Press("esc")
	tm.WaitGone("already exists")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "notes.html")); got != "<p>my own page</p>\n" {
		t.Fatalf("cancelling replaced the file: %q", got)
	}
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("already exists and was not exported")
	tm.Press("enter")
	tm.WaitGone("already exists")
	tm.WaitFor("Export cancelled")
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "notes.html")); got != "<p>my own page</p>\n" {
		t.Fatalf("Enter on Replace File? replaced the file: %q", got)
	}
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("already exists and was not exported")
	tm.ClickText("Replace  ")
	tm.WaitFor("Exported notes.html")
	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("Exported notes.html")
	quit(t, tm)
}
