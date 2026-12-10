package proofing

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/rig"
)

func quickOpen(tm *rig.Term, name string) {
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type(name)
	tm.Press("enter")
	tm.WaitGone("Quick Open")
}

func TestUJSpellFrenchLocaleWithoutADictionarySaysSoAndLeavesTheNoteAlone(t *testing.T) {
	t.Parallel()
	empty := t.TempDir()
	note := "# Carnet\n\nLa maison était silencieuse quand Hélène rentra.\n"
	tm := session{files: map[string]string{"C.md": note}, open: "C.md", env: []string{"LC_ALL=fr_FR.UTF-8", "MDO_HUNSPELL_DIRS=" + empty}}.start(t)
	tm.WaitFor("# Carnet")
	waitStatus(tm, "Spelling: no French dictionary")
	waitPlain(tm, "maison était")
	waitPlain(tm, "silencieuse quand")
	palette(tm, "Spelling Language")
	tm.WaitFor("Automatic · French (no dictionary, spelling off)")
	tm.Press("esc")
	palette(tm, "Check Spelling")
	tm.WaitFor("No French dictionary on this computer")
}

func TestUJSpellUsesASystemHunspellDictionaryForTheLocale(t *testing.T) {
	t.Parallel()
	dicts := t.TempDir()
	aff := []byte("SET ISO8859-1\nSFX E Y 1\nSFX E 0 er .\nSFX N Y 1\nSFX N 0 n e\n")
	dic := []byte("6\nHaus/E\nH\xe4user\nstehen\nsteht\ndie\ndas\n")
	for name, data := range map[string][]byte{"de_AT.aff": aff, "de_AT.dic": dic} {
		if err := os.WriteFile(filepath.Join(dicts, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	note := "# Notiz\n\nDie Häuser stehen. Das Hauss steht.\n"
	tm := session{files: map[string]string{"N.md": note}, open: "N.md", env: []string{"LC_ALL=de_DE.UTF-8", "MDO_HUNSPELL_DIRS=" + dicts}}.start(t)
	tm.WaitFor("# Notiz")
	waitSquiggle(tm, "Hauss steht", 5, darkTheme)
	waitPlain(tm, "Häuser stehen")
	waitStatus(tm, "de_DE")
	palette(tm, "Spelling Language")
	tm.WaitFor("Automatic · German (system dictionary)")
}

func TestUJSpellCanBeTurnedOffForOneNoteAndForTheFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files := map[string]string{
		"Aus.md":    "---\ntitle: Aus\nspellcheck: false\n---\nA mispeled word here.\n",
		"Otro.md":   "---\nlang: es\n---\nEl perro duerme en la casa.\n",
		"Zweite.md": "# Other\n\nAnother wrongg word.\n",
	}
	tm := session{files: files, open: "Aus.md", dir: dir}.start(t)
	tm.WaitFor("A mispeled word")
	waitStatus(tm, "Spelling: off for this note")
	waitPlain(tm, "mispeled word")
	palette(tm, "Check Spelling in This Note")
	waitSquiggle(tm, "mispeled word", 8, darkTheme)
	tm.WaitGone("spellcheck: false")

	quickOpen(tm, "Otro.md")
	tm.WaitFor("El perro duerme")
	waitStatus(tm, "Spelling: off for Spanish")
	waitPlain(tm, "perro duerme")

	palette(tm, "Check Spelling in This Folder")
	waitFile(t, tm, filepath.Join(dir, ".mdo"), `check = "off"`)
	quickOpen(tm, "Zweite.md")
	tm.WaitFor("Another wrongg")
	waitStatus(tm, "Spelling: off in this folder")
	waitPlain(tm, "wrongg word")
	palette(tm, "Check Spelling in This Folder")
	waitFile(t, tm, filepath.Join(dir, ".mdo"), `check = "on"`)
	waitSquiggle(tm, "wrongg word", 6, darkTheme)
}
