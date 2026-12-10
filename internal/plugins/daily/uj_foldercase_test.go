package daily

import "testing"

func TestUJDailyFolderTakesTheSpellingOnDisk(t *testing.T) {
	tree := map[string][]string{
		"":         {"Journal", "Essais", "Archiv"},
		"Archiv":   {"Tagebuch"},
		"Journal":  {},
		"twin":     {},
		"Notas":    {"diario", "Diario"},
		"Essais":   {},
		"Archiv/x": {},
	}
	list := func(dir string) []string { return tree[dir] }
	for folder, want := range map[string]string{
		"journal":         "Journal",
		"JOURNAL":         "Journal",
		"archiv/TAGEBUCH": "Archiv/Tagebuch",
		"Notas/diario":    "Notas/diario",
		"carnet":          "carnet",
		"":                "",
	} {
		if got := caseOnDisk(folder, list); got != want {
			t.Errorf("%q: got %q want %q", folder, got, want)
		}
	}
	tree[""] = append(tree[""], "Notas")
	if got := caseOnDisk("notas/DIARIO", list); got != "notas/DIARIO" {
		t.Errorf("two folders differing only in case are both kept as typed: %q", got)
	}
	if got := caseOnDisk("Notas/Diario", list); got != "Notas/Diario" {
		t.Errorf("the exact spelling wins over its twin: %q", got)
	}
}
