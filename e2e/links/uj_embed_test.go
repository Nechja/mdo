package links_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func embedFromPalette(t *testing.T, tm *rig.Term, note, section string) {
	t.Helper()
	tm.Press("ctrl+k")
	tm.WaitFor("Command Palette")
	tm.Type("embed")
	tm.WaitFor("Insert: Embed…")
	tm.Press("enter")
	tm.WaitFor("Pick a note to embed")
	tm.Type(note)
	tm.Press("enter")
	tm.WaitFor("The whole note or one section")
	tm.Type(section)
	tm.Press("enter")
}

func TestUJEmbedCommandInsertsAWholeNoteOrASection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Report.md"), "# Report\n\n## Part\n\nIntro line.\n")
	harness.WriteFile(t, filepath.Join(dir, "lab", "Plate Readings.md"), "# Plate Readings\n\n## Assays\n\nAssay text.\n\n## Notes\n\nLater.\n")
	harness.WriteFile(t, filepath.Join(dir, "Glossary.md"), "# Glossary\n\nTerms.\n")
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Cols: 110, Rows: 34}, "Report.md", "Intro line.")
	tm.Press("ctrl+end")
	tm.Press("up")
	tm.Press("end")
	embedFromPalette(t, tm, "plate", "assays")
	tm.WaitFor("![[Plate Readings#Assays]]")
	tm.Press("enter")
	tm.Press("enter")
	embedFromPalette(t, tm, "glossary", "whole")
	tm.WaitFor("![[Glossary]]")
	tm.Press("ctrl+s")
	want := "Intro line.\n![[Plate Readings#Assays]]\n\n![[Glossary]]"
	deadline := time.Now().Add(10 * time.Second)
	for {
		data, _ := os.ReadFile(filepath.Join(dir, "Report.md"))
		if strings.Contains(string(data), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Report.md is %q, want it to contain %q", data, want)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
