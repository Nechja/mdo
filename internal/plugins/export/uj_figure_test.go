package export

import (
	"strings"
	"testing"
)

func TestUJLabelledFiguresAreNumberedInTheDocumentLanguage(t *testing.T) {
	lines := []string{
		"Wie [@fig:boden] und [@fig:karte-2] zeigen.", "",
		"![Bodenprofil im Juni](img/boden.png){#fig:boden}", "",
		"Text.", "",
		"![Karte der Proben](karte.png){#fig:karte-2}", "",
		"![Ohne Label](frei.png)", "",
		"Unbekannt: [@fig:fehlt].",
	}
	for lang, word := range map[string]string{"de": "Abbildung", "en": "Figure", "es-MX": "Figura", "fr": "Figure", "ja": "Figure"} {
		page := RenderFragment(Parse(lines, Options{Language: lang}))
		for _, want := range []string{
			`<figure class="numbered" id="fig-boden">`, `<figcaption><span class="figure-number">` + word + ` 1</span>: Bodenprofil im Juni</figcaption>`,
			`id="fig-karte-2"`, word + ` 2</span>: Karte der Proben`,
			`<a href="#fig-boden">` + word + ` 1</a>`, `<a href="#fig-karte-2">` + word + ` 2</a>`, "[@fig:fehlt]",
		} {
			if !strings.Contains(page, want) {
				t.Errorf("%s: missing %q in\n%s", lang, want, page)
			}
		}
		if strings.Count(page, "<figure") != 2 || strings.Contains(page, "{#fig:") {
			t.Errorf("%s: only labelled pictures become figures:\n%s", lang, page)
		}
		text := RenderText(Parse(lines, Options{Language: lang}), 80)
		if !strings.Contains(text, word+" 1: Bodenprofil im Juni") || !strings.Contains(text, word+" 1 und "+word+" 2") || strings.Contains(text, "{#fig") {
			t.Errorf("%s: plain text export:\n%s", lang, text)
		}
	}
}

func TestUJFigureNumbersFollowFrontMatterLanguage(t *testing.T) {
	page := RenderFragment(Parse([]string{"---", "lang: de", "---", "![A](a.png){#fig:a}", "", "Siehe [@fig:a]."}, Options{Language: "en"}))
	if !strings.Contains(page, "Abbildung 1") || strings.Contains(page, "Figure 1") {
		t.Fatalf("the note's lang: line should name the figure:\n%s", page)
	}
}
