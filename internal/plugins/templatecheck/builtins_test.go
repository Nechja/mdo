package templatecheck

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/mermaid"
	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/sheet"
	corespell "mdoffice/internal/core/spell"
	"mdoffice/internal/core/templates"
	"mdoffice/internal/plugins/deck/slide"
	"mdoffice/internal/plugins/spell"
)

const galleryNameWidth = 24

func filled(t *testing.T, tp templates.Template) []string {
	t.Helper()
	fields := notetmpl.Fields(tp.Body)
	for _, field := range fields {
		if field != "title" {
			t.Errorf("%s asks for %q; built-ins only ask for a title", tp.ID, field)
		}
	}
	text, _ := notetmpl.Fill(tp.Body, notetmpl.Values{Title: "Summer Plans", Now: time.Date(2026, 7, 14, 9, 30, 0, 0, time.UTC)})
	if strings.Contains(text, "{{") || strings.Contains(text, "}}") {
		t.Errorf("%s leaves a placeholder after filling:\n%s", tp.ID, text)
	}
	return strings.Split(text, "\n")
}

func TestEveryBuiltinTemplateIsWellFormed(t *testing.T) {
	all := templates.Builtins()
	if len(all) == 0 {
		t.Fatal("no built-in templates")
	}
	seen := map[string]bool{}
	kinds := map[templates.Kind]int{}
	for _, tp := range all {
		kinds[tp.Kind]++
		if !tp.Kind.Known() {
			t.Errorf("%s has an unknown kind %q", tp.ID, tp.Kind)
		}
		if tp.Name == "" || tp.Description == "" {
			t.Errorf("%s needs a name and a description", tp.ID)
		}
		if n := utf8.RuneCountInString(tp.Name); n > galleryNameWidth {
			t.Errorf("%s: the name %q is %d wide and does not fit the gallery at 80 columns", tp.ID, tp.Name, n)
		}
		if key := strings.ToLower(tp.Name); seen[key] {
			t.Errorf("two built-ins are called %q", tp.Name)
		} else {
			seen[key] = true
		}
		if strings.Contains(tp.Body, "\ntemplate:") || strings.HasPrefix(tp.Body, "template:") {
			t.Errorf("%s keeps its template block after parsing", tp.ID)
		}
		if !strings.HasSuffix(tp.Body, "\n") || strings.HasSuffix(tp.Body, "\n\n") {
			t.Errorf("%s should end with exactly one newline", tp.ID)
		}
		if again := templates.Parse(tp.Name, tp.Source); again.Body != tp.Body || again.Kind != tp.Kind {
			t.Errorf("%s does not parse the same way twice", tp.ID)
		}
	}
	for _, kind := range templates.Kinds() {
		if kinds[kind] == 0 {
			t.Errorf("no built-in %s template", kind)
		}
	}
}

func TestEveryBuiltinSheetEvaluatesWithoutErrors(t *testing.T) {
	for _, tp := range templates.Builtins() {
		lines := filled(t, tp)
		book := sheet.ParseDocument(lines)
		if tp.Kind == templates.Sheet && book.Tables() == 0 {
			t.Errorf("%s is a sheet template without a table", tp.ID)
		}
		for table := range book.Tables() {
			s := book.Sheet(table)
			for row := range s.Rows() {
				for col := range s.Columns() {
					ref := sheet.Ref{Col: col, Row: row}
					if v := s.Value(ref); v.Kind == sheet.KindError {
						t.Errorf("%s table %d cell %s is an error: %s", tp.ID, table+1, ref, sheet.FormatValue(v, 0))
					}
				}
			}
		}
	}
}

func TestEveryBuiltinDeckParses(t *testing.T) {
	for _, tp := range templates.Builtins() {
		lines := filled(t, tp)
		meta, spans := slide.Outline(lines, locale.Locale{})
		if tp.Kind != templates.Deck && !meta.Deck {
			continue
		}
		if !meta.Deck {
			t.Errorf("%s is a deck template without deck: front matter", tp.ID)
		}
		if d := slide.Parse(lines); len(d.Slides) < 2 {
			t.Errorf("%s has %d slides", tp.ID, len(d.Slides))
		}
		fenced := false
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			if len(spans) > 0 && i < spans[0].First {
				if _, _, problem := slide.MetaProblem(line); problem != "" {
					t.Errorf("%s front matter line %d %q: %s", tp.ID, i+1, line, problem)
				}
				continue
			}
			if problem := slide.DirectiveProblem(line); problem != "" {
				t.Errorf("%s line %d %q: %s", tp.ID, i+1, line, problem)
			}
		}
	}
}

func TestEveryBuiltinDiagramParses(t *testing.T) {
	for _, tp := range templates.Builtins() {
		lines := filled(t, tp)
		blocks := diagram.FindBlocks(lines)
		if tp.Kind == templates.Diagram && len(blocks) == 0 {
			t.Errorf("%s is a diagram template without a mermaid block", tp.ID)
		}
		for _, b := range blocks {
			d := mermaid.Parse(lines[b.Start+1 : b.End])
			if d.Kind == graph.Unknown || len(d.Problems) > 0 {
				t.Errorf("%s: the diagram at line %d does not parse: %+v", tp.ID, b.Start+1, d.Problems)
			}
		}
	}
}

func TestEveryBuiltinPassesTheEnglishSpellcheck(t *testing.T) {
	for _, lang := range []corespell.Language{corespell.EnUS, corespell.EnGB} {
		checker, err := corespell.New(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, tp := range templates.Builtins() {
			lines := filled(t, tp)
			for i, issues := range spell.Flagged(checker, lines) {
				for _, m := range issues {
					t.Errorf("%s line %d: %s flags %q in %q", tp.ID, i+1, lang, m.Word, lines[i])
				}
			}
			for _, words := range [][]string{strings.Fields(tp.Name), strings.Fields(tp.Description)} {
				for _, issues := range spell.Flagged(checker, []string{strings.Join(words, " ")}) {
					for _, m := range issues {
						t.Errorf("%s: %s flags %q in the gallery entry", tp.ID, lang, m.Word)
					}
				}
			}
		}
	}
}
