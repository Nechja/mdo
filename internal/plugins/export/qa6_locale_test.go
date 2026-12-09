package export

import (
	"testing"

	"mdoffice/internal/core/theme"
)

func TestQA6ASheetInADecimalCommaDocumentExportsDecimalCommaResults(t *testing.T) {
	table := "| Item | Price |\n|---|---|\n| Tea | 1,5 |\n| Cake | 2,25 |\n| Total | =SUM(B2:B3) |\n| Half | =B4/2 |\n"
	look := Look{Theme: theme.NewRegistry().GetOrDefault("rainbow-light")}
	for name, front := range map[string]string{"locale": "number_locale: de", "separator": `decimal: ","`} {
		doc := parse("---\ntitle: Prices\n" + front + "\n---\n# Prices\n\n" + table)
		page, text := RenderHTML(doc, look), RenderText(doc, 72)
		for _, out := range []string{page, text} {
			expectContains(t, out, "3,75", "1,88")
			expectAbsent(t, out, "3.75", "1.88")
		}
		if t.Failed() {
			t.Fatalf("%s: a decimal-comma document exported point decimals", name)
		}
	}
	doc := parse("# Prices\n\n| Item | Price |\n|---|---|\n| Tea | 1.5 |\n| Cake | 2.25 |\n| Total | =SUM(B2:B3) |\n")
	expectContains(t, RenderFragment(doc), "3.75")
	nested := parse("---\nnumber_locale: de\n---\n> | A | B |\n> |---|---|\n> | 1,5 | =A2*2 |\n")
	expectContains(t, RenderFragment(nested), "3")
	expectAbsent(t, RenderText(nested, 72), "#VALUE", "#ERR")
}
