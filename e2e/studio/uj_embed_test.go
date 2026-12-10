package studio

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJEmbeddedSectionHeadingsSitUnderTheEmbedPoint(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Thesis.md":   "# Thesis\n\n## Results\n\n![[Assays#Plate run]]\n\n## Discussion\n\n![[Glossary]]\n",
		"Assays.md":   "# Assays\n\n## Setup\n\nSetup text.\n\n## Plate run\n\nPlate text.\n\n### Wells\n\nWell text.\n\n## Later\n\nLater text.\n",
		"Glossary.md": "# Glossary\n\nTerms here.\n\n```sh\n# a shell comment\n```\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Thesis.md")
	runFromPalette(tm, "Export as HTML")
	exportDone(tm, "exports/Thesis.html")
	page := exportRead(t, tm, "exports/Thesis.html")
	exportExpect(t, page, "Plate text.", "Well text.", "Terms here.", "# a shell comment")
	for _, heading := range []string{"<h3 id=\"plate-run\">Plate run</h3>", "<h4 id=\"wells\">Wells</h4>", "<h3 id=\"glossary\">Glossary</h3>"} {
		if !strings.Contains(page, heading) {
			t.Errorf("missing %s", heading)
		}
	}
	for _, absent := range []string{"Setup text.", "Later text."} {
		if strings.Contains(page, absent) {
			t.Errorf("the section embed pulled in %q", absent)
		}
	}
}
