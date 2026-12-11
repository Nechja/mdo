package export

import (
	"strings"
	"testing"

	"mdoffice/internal/core/locale"
)

func TestUJExportReadsNumbersTheWayTheSheetDoes(t *testing.T) {
	commas := "# Preise\n\n| Ware | Preis |\n|---|---|\n| Tee | 1,5 |\n| Kuchen | 2,25 |\n| Summe | =SUM(B2:B3) |\n"
	periods := "# Prices\n\n| Item | Price |\n|---|---|\n| Tea | 1.5 |\n| Cake | 2.25 |\n| Total | =SUM(B2:B3) |\n"
	parseIn := func(src, env string) string {
		doc := Parse(strings.Split(src, "\n"), Options{Name: "Note", Numbers: locale.Parse(env)})
		return RenderText(doc, 72)
	}
	for _, env := range []string{"de_DE.UTF-8", "fr_FR.UTF-8", "pt_BR"} {
		if out := parseIn(commas, env); !strings.Contains(out, "3,75") {
			t.Errorf("%s: decimal commas from the environment not read:\n%s", env, out)
		}
		if out := parseIn(periods, env); !strings.Contains(out, "3.75") {
			t.Errorf("%s: a table written with periods was read as commas:\n%s", env, out)
		}
	}
	if out := parseIn(periods, "en_US.UTF-8"); !strings.Contains(out, "3.75") {
		t.Errorf("en_US: %s", out)
	}
}
