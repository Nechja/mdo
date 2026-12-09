package studio

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJExportsFolderComesFromThisFolder(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote, ".mdo": "[notes]\nexports_folder = \"Handouts\"\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "Handouts/Note.html")
	if got := exportRead(t, tm, filepath.Join("Handouts", "Note.html")); got == "" {
		t.Fatal("nothing was written to the folder's exports folder")
	}
}

func TestUJExportsFolderOutsideThisFolderIsIgnored(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote, ".mdo": "[notes]\nexports_folder = \"../elsewhere\"\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Note.html")
}
