package slide

import (
	"strings"
	"testing"
)

func TestUJSpeakerNotesLeadInSeveralLanguages(t *testing.T) {
	for _, lead := range []string{"Notes:", "Notizen:", "Notas:", "Notities:", "Appunti:", "notes:", "Note:", "Notiz:", "Nota:"} {
		d := Parse(strings.Split("# Title\n\n---\n\n## Plan\n\nShown.\n\n"+lead+"\nRemember the drought.\n", "\n"))
		s := d.Slides[1]
		if !strings.Contains(s.Notes, "Remember the drought.") {
			t.Errorf("%q: notes are %q", lead, s.Notes)
		}
	}
	d := Parse(strings.Split("# Title\n\n---\n\n## Plan\n\nShown.\n\n<!-- Notizen: kurz halten -->\n", "\n"))
	if d.Slides[1].Notes != "kurz halten" {
		t.Errorf("a German notes comment gave %q", d.Slides[1].Notes)
	}
}

func TestUJProseThatMentionsANoteStaysOnTheSlide(t *testing.T) {
	for _, line := range []string{"Note: bring water.", "Nota: el mercado abre a las 7.", "Notizbuch: rot", "Notes are kept here."} {
		d := Parse(strings.Split("# Title\n\n---\n\n## Plan\n\n"+line+"\n", "\n"))
		if d.Slides[1].Notes != "" {
			t.Errorf("%q became speaker notes", line)
		}
	}
}

func TestUJSpokenLinesInSeveralLanguages(t *testing.T) {
	for line, want := range map[string]string{
		"Say: pause here": "pause here", "Sagen: kurz warten": "kurz warten", "Dire : attendre": "", "Dire: attendre": "attendre",
		"Decir: respirar": "respirar", "Notiz: Folie 3 zeigen": "Folie 3 zeigen", "Notes: slow down": "slow down", "Saying: no": "", "Say:": "",
	} {
		got, ok := SpokenLine(line)
		if got != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", line, got, ok, want)
		}
	}
}
