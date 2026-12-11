package refnote

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const minEntries = 3

var titles = []string{
	"references", "reference list", "bibliography", "works cited", "sources", "literature", "further reading",
	"literatur", "literaturverzeichnis", "quellen", "quellenverzeichnis", "literatur und quellen",
	"bibliographie", "references bibliographiques", "ouvrages cites",
	"bibliografia", "referencias", "referencias bibliograficas", "fuentes", "obras citadas",
	"riferimenti", "riferimenti bibliografici", "literatuur", "literatuurlijst", "referenties", "bronnen",
}

var (
	item       = regexp.MustCompile(`^ {0,3}(?:[-*+]|\d{1,9}[.)]|\[\d{1,4}\])\s+(.*\S)`)
	yearInside = regexp.MustCompile(`(?:\(|,\s|\.\s)(?:1[5-9]\d\d|20\d\d)[a-z]?(?:\)|[.,;:]|$)`)
	authorLead = regexp.MustCompile(`^\*{0,2}[\p{Lu}][\p{L}'’\-]+(?:\s[\p{Lu}][\p{L}'’\-]+)*,\s|^\*{0,2}[\p{Lu}][\p{L}'’\-]+\s(?:et al\.|and|und|y|et|&)\s`)
)

var folds = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n", "ß", "ss", "_", " ", "-", " ",
)

func fold(s string) string {
	return strings.Join(strings.Fields(folds.Replace(strings.ToLower(s))), " ")
}

func IsTitle(text string) bool {
	text = strings.TrimFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == '#' || r == ':' })
	return slices.Contains(titles, fold(text))
}

func IsNoteName(file string) bool {
	name := path.Base(filepath.ToSlash(file))
	return IsTitle(strings.TrimSuffix(name, path.Ext(name)))
}

func Item(line string) (string, bool) {
	m := item.FindStringSubmatch(line)
	if m == nil {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

func LooksLikeEntry(text string) bool {
	return yearInside.MatchString(text) && authorLead.MatchString(text)
}

func LooksLikeList(items []string) bool {
	if len(items) < minEntries {
		return false
	}
	n := 0
	for _, it := range items {
		if LooksLikeEntry(it) {
			n++
		}
	}
	return n*3 >= len(items)*2
}

func IsNote(file string, lines []string) bool {
	if IsNoteName(file) {
		return true
	}
	var items []string
	fenced, headed := false, false
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if strings.HasPrefix(t, "#") && !headed {
			if IsTitle(t) {
				return true
			}
			headed = true
		}
		if it, ok := Item(line); ok {
			items = append(items, it)
		}
	}
	return LooksLikeList(items) && len(items)*2 >= len(nonBlank(lines))
}

func nonBlank(lines []string) []string {
	var out []string
	for _, l := range lines {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") && t != "---" {
			out = append(out, l)
		}
	}
	return out
}

var names = map[string]string{
	"en": "References", "de": "Literatur", "fr": "Bibliographie", "es": "Bibliografía", "it": "Bibliografia", "pt": "Referências", "nl": "Literatuur",
}

var starters = map[string]string{
	"en": "Author, A. (2024). *Title of the work*. Publisher.",
	"de": "Autor, A. (2024). *Titel des Werks*. Verlag.",
	"fr": "Auteur, A. (2024). *Titre de l'ouvrage*. Éditeur.",
	"es": "Autor, A. (2024). *Título de la obra*. Editorial.",
	"it": "Autore, A. (2024). *Titolo dell'opera*. Editore.",
	"pt": "Autor, A. (2024). *Título da obra*. Editora.",
	"nl": "Auteur, A. (2024). *Titel van het werk*. Uitgever.",
}

func Starter(base string) (name, text string) {
	title, ok := names[base]
	if !ok {
		base, title = "en", names["en"]
	}
	return title, "# " + title + "\n\n- " + starters[base] + "\n"
}
