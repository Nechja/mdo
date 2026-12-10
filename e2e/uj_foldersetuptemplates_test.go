package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJFolderSetupOffersAnyFolderOfFilledInNotesAsTemplates(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "Notities", "Boodschappen.md"), "# Boodschappen\n\nBrood.\n")
	writeFile(t, filepath.Join(dir, "Sjablonen", "Vergadering.md"), "# {{onderwerp}}\n\nDatum: {{date:D MMMM YYYY}}\n")
	writeFile(t, filepath.Join(dir, "Sjablonen", "Brief.md"), "Beste {{naam}},\n")
	tm := start(t, launch{dir: dir, cols: 140, rows: 44})
	tm.ClickText("Set Up This Folder…")
	tm.WaitFor("Templates in Sjablonen/")
	tm.Press("enter")
	tm.WaitForFunc(".mdo written", func(*rig.Screen) bool {
		return strings.Contains(readFileQuiet(filepath.Join(dir, ".mdo")), `templates_folder = "Sjablonen"`)
	})
	quit(t, tm)
}
