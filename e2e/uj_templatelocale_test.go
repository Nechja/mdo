package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/datefmt"
)

func TestUJTemplateFolderOfFilledInNotesIsOfferedAndPromptsUseTheFieldName(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"a.md":                    "alpha\n",
		"Modèles/Lettre.md":       "# {{titre}}\n\nÀ {{destinataire}}, le {{date:D MMMM YYYY}}\n\n{{cursor}}\n",
		"Modèles/Compte rendu.md": "# {{titre}}\n\n{{date:dddd}}\n",
		"Essais/Le temps.md":      "Le temps passe.\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 140, rows: 40, config: autosaveOff, env: []string{"LC_ALL=fr_FR.UTF-8"}})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("Use Modèles/ as templates?")
	tm.Press("alt+shift+a")
	tm.WaitFor("Modèles/Lettre.md")
	tm.Type("Lettre")
	tm.Press("enter")
	s := tm.WaitFor("New from Template · Lettre")
	if s.Contains(" for the new ") || !s.Contains("Titre") {
		t.Fatalf("field prompt wraps the field in an English sentence:\n%s", s.Text())
	}
	tm.Type("Invitation")
	tm.Press("enter")
	tm.WaitFor("Destinataire")
	tm.Type("Odile")
	tm.Press("enter")
	want := "À Odile, le " + datefmt.FormatIn(time.Now(), "D MMMM YYYY", "fr")
	tm.WaitFor(want)
	if data, err := os.ReadFile(filepath.Join(dir, ".mdo")); err != nil || !strings.Contains(string(data), "Modèles") {
		t.Fatalf(".mdo does not keep the templates folder: %q %v", data, err)
	}
	quit(t, tm)
}

func TestUJTemplateDateFollowsTheDailyNotesFormat(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"a.md":                "alpha\n",
		"templates/Visita.md": "# {{title}}\n\nFecha: {{date}}\n",
		".mdo":                "[daily]\nformat = \"DD.MM.YYYY\"\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 140, rows: 40, config: autosaveOff, env: []string{"LC_ALL=es_ES.UTF-8"}})
	tm.WaitFor("alpha")
	qa2RunCommand(tm, "New from Template…")
	tm.WaitFor("templates/Visita.md")
	tm.Press("enter")
	tm.WaitFor("New from Template · Visita")
	tm.Type("Cliente")
	tm.Press("enter")
	tm.WaitFor("Fecha: " + time.Now().Format("02.01.2006"))
	quit(t, tm)
}
