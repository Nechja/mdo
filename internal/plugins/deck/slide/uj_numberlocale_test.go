package slide

import (
	"strings"
	"testing"

	"mdoffice/internal/core/locale"
)

func TestUJDeckReadsNumbersTheWayTheSheetDoes(t *testing.T) {
	commas := "# Preise\n\n| Ware | Preis |\n|---|---|\n| Tee | 1,5 |\n| Kuchen | 2,25 |\n| Summe | =SUM(B2:B3) |"
	periods := "# Prices\n\n| Item | Price |\n|---|---|\n| Tea | 1.5 |\n| Cake | 2.25 |\n| Total | =SUM(B2:B3) |"
	shown := func(src, env string) string {
		d := ParseExpanded(strings.Split(src, "\n"), locale.Parse(env), nil)
		o := testOptions(80, 20)
		o.Meta = d.Meta
		return Render(d.Slides[0], o).Text(0)
	}
	for _, env := range []string{"de_DE.UTF-8", "es_ES", "nl_NL"} {
		if out := shown(commas, env); !strings.Contains(out, "3,75") {
			t.Errorf("%s: decimal commas from the environment not read:\n%s", env, out)
		}
		if out := shown(periods, env); !strings.Contains(out, "3.75") {
			t.Errorf("%s: a deck written with periods was read as commas:\n%s", env, out)
		}
	}
}
