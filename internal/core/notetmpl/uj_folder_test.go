package notetmpl

import "testing"

func TestUJAnyTopFolderOfFilledInNotesIsATemplatesCandidate(t *testing.T) {
	notes := map[string]string{
		"Modèles/Lettre.md":        "# {{titre}}\n\nCher {{destinataire}},\n",
		"Modèles/Fiche.md":         "Date : {{date:D MMMM YYYY}}\n",
		"Essais/Le temps.md":       "Le temps passe.\n",
		"Docs/jinja.md":            "Use {{ user.name }} in pages.\n",
		"Docs/more.md":             "Plain.\n",
		"Vorlagen/deep/x.md":       "{{Kunde}}\n",
		"Plantillas.md":            "{{cliente}}\n",
		".obsidian/templates/a.md": "{{title}}\n",
	}
	read := func(rel string) (string, bool) { text, ok := notes[rel]; return text, ok }
	var rels []string
	for rel := range notes {
		rels = append(rels, rel)
	}
	if got, ok := TemplateFolder(rels, "templates", read); !ok || got != "Modèles" {
		t.Fatalf("got %q %v", got, ok)
	}
	delete(notes, "Modèles/Lettre.md")
	delete(notes, "Modèles/Fiche.md")
	rels = rels[:0]
	for rel := range notes {
		rels = append(rels, rel)
	}
	if got, ok := TemplateFolder(rels, "templates", read); ok {
		t.Fatalf("code docs, nested or loose notes taken for templates: %q", got)
	}
	notes["Sjablonen/Week.md"] = "# Week {{date:W}}\n\n{{ doel }}\n"
	notes["Sjablonen/Notitie.md"] = "Gewone notitie.\n"
	notes["templates/empty.md"] = "Nothing here.\n"
	rels = append(rels, "Sjablonen/Week.md", "Sjablonen/Notitie.md", "templates/empty.md")
	if got, _ := TemplateFolder(rels, "templates", read); got != "templates" {
		t.Fatalf("the usual templates/ folder should win: %q", got)
	}
	if got, _ := TemplateFolder(rels[:len(rels)-1], "templates", read); got != "Sjablonen" {
		t.Fatalf("half the notes with fields: %q", got)
	}
}
