package daily_test

import (
	"path/filepath"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/internal/core/datefmt"
)

func TestUJInsertDateFollowsTheFolderDateFormat(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ env, lang, format string }{
		{"de_DE.UTF-8", "de", "D. MMMM YYYY"},
		{"es_MX.UTF-8", "es", "D MMM YYYY"},
		{"en_GB.UTF-8", "en", "DD.MM.YYYY"},
	} {
		dir := t.TempDir()
		harness.WriteFile(t, filepath.Join(dir, ".mdo"), "[daily]\nfolder = \"Notizen\"\nformat = \""+tc.format+"\"\n")
		harness.WriteFile(t, filepath.Join(dir, "Kapitel.md"), "# Kapitel\n\nStand: \n")
		tm := start(t, harness.Launch{Dir: dir, Args: []string{"Kapitel.md"}, Cols: 120, Env: []string{"LC_ALL=" + tc.env}})
		tm.WaitFor("# Kapitel")
		tm.Press("ctrl+end")
		tm.Type("Stand ")
		tm.Press("alt+d")
		tm.WaitFor("Stand " + datefmt.FormatIn(time.Now(), tc.format, tc.lang))
		harness.Quit(t, tm)
	}
}
