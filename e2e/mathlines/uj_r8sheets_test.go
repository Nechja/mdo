package mathlines_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func localeEnv(lang string) []string { return []string{"LC_ALL=" + lang, "LANG=" + lang} }

const messungen = `# Messungen

| Probe | Masse | Anteil |
|-------|------:|-------:|
| A     | 22,8  | 1.234,5 |
| B     | 17,25 | 0,5    |
| Summe | =SUM(B2:B3) | =B2/2 |
`

func TestUJAGermanTableAddsUpDecimalCommasAndShowsThemTheGermanWay(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120, env: localeEnv("de_DE.UTF-8")}, "Messungen.md", messungen, "5")
	jump(tm, "B4")
	tm.WaitFor("40,05")
	jump(tm, "C4")
	tm.WaitFor("11,4")
	tm.ExpectNoText("not a number")
	tm.Press("ctrl+s")
	tm.WaitGone("Messungen.md ●")
	if got := fileOf(t, tm, "Messungen.md"); got != messungen {
		t.Fatalf("reading decimal commas never rewrites the table:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJAFrenchReaderSeesGroupsWithSpaces(t *testing.T) {
	t.Parallel()
	doc := "# Budget\n\n| Poste | Montant |\n|-------|--------:|\n| Loyer | 1 234,50 |\n| Café  | 12,5 |\n| Total | =SUM(B2:B3) |\n"
	tm := start(t, setup{files: map[string]string{"Budget.md": doc}, args: []string{"Budget.md"}, cols: 120, env: localeEnv("fr_FR.UTF-8")})
	tm.WaitFor("→ 1\u202f247,00")
	harness.Quit(t, tm)
}

func TestUJAnEnglishReaderIsToldWhichCellHoldsACommaNumberAsText(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 140, env: localeEnv("en_GB.UTF-8")}, "Messungen.md", messungen, "5")
	jump(tm, "C4")
	tm.WaitFor("B2 holds the text '22,8', not a number · write 22.8 for a number")
	harness.Quit(t, tm)
}

func TestUJAMexicanTableKeepsPeriodDecimals(t *testing.T) {
	t.Parallel()
	doc := "# Pan\n\n| Producto | Precio |\n|----------|-------:|\n| Concha   | 12.50 |\n| Bolillo  | 3.5 |\n| Total    | =SUM(B2:B3) |\n"
	tm := start(t, setup{files: map[string]string{"Pan.md": doc}, args: []string{"Pan.md"}, cols: 120, env: localeEnv("es_MX.UTF-8")})
	tm.WaitFor("→ 16.00")
	harness.Quit(t, tm)
}

const panaderia = `# Ventas

| Producto | Precio |
|----------|-------:|
| Concha   | $450.00 |
| Pastel   | $1,250.00 |
| Bolillo  |  |
`

func TestUJANumberTypedIntoAPesoColumnLooksLikeItsNeighbours(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120, env: localeEnv("es_MX.UTF-8")}, "Ventas.md", panaderia, "5")
	jump(tm, "B4")
	tm.Type("1,200.50")
	tm.Press("enter")
	got := save(t, tm, "Ventas.md")
	if !strings.Contains(got, "$1,200.50") || !strings.Contains(got, "$450.00") || !strings.Contains(got, "$1,250.00") {
		t.Fatalf("the typed price takes the column's peso format and nothing else changes:\n%s", got)
	}
	harness.Quit(t, tm)
}

const receta = `# Pan dulce

| Ingrediente | Cantidad |
|-------------|---------:|
| Harina      | 1 kg     |
| Azúcar      | 250 g    |
| Huevos      | 3        |
| Nota        | al gusto |
`

func TestUJARecipeColumnDoublesFromWriteViewKeepingItsUnits(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Pan dulce.md": receta}, args: []string{"Pan dulce.md"}, config: autosaveOff, cols: 120, env: localeEnv("es_MX.UTF-8")})
	tm.WaitFor("# Pan dulce")
	gotoLine(tm, "6")
	tm.Press("end")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("escalar")
	tm.WaitFor("Mathlines: Multiply Column…")
	tm.Press("enter")
	tm.WaitFor("Multiply by")
	tm.Type("2")
	tm.Press("enter")
	tm.WaitFor("Multiplied 3 cells in column B by 2 · 1 cell left alone")
	got := save(t, tm, "Pan dulce.md")
	for _, want := range []string{"2 kg", "500 g", "| 6 ", "al gusto", "| Cantidad |"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after doubling:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

func TestUJAGermanRecipeHalvesASelectionInTheGrid(t *testing.T) {
	t.Parallel()
	doc := "# Kuchen\n\n| Zutat | Menge |\n|-------|------:|\n| Mehl  | 1,5 kg |\n| Milch | 0,75 l |\n| Eier  | 4 |\n"
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 120, env: localeEnv("de_DE.UTF-8")}, "Kuchen.md", doc, "5")
	jump(tm, "B2")
	tm.Press("shift+down")
	tm.WaitFor("Range B2:B3")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("skalieren")
	tm.WaitFor("Mathlines: Multiply Column…")
	tm.Press("enter")
	tm.WaitFor("Multiply by")
	tm.Type("0,5")
	tm.Press("enter")
	tm.WaitFor("Multiplied 2 cells in B2:B3 by 0,5")
	got := save(t, tm, "Kuchen.md")
	for _, want := range []string{"0,75 kg", "0,375 l", "| 4 "} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after halving the selection:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

const roadmap = `# Roadmap 2027

| Initiative      | Priority | Effort (wks) | % done | Q1 2027 | Q2 2027 |
|-----------------|---------:|-------------:|-------:|--------:|--------:|
| Partner portal  |        3 |            8 |    10% |       4 |       4 |
| Saved baskets   |        1 |            5 |    60% |       5 |         |
| Colour themes   |        4 |            3 |     0% |         |       3 |
| Invoice exports |        2 |            6 |    25% |       3 |       3 |
| Capacity        |          |              |        |      12 |      10 |
| Planned         |          |              |        | =SUM(E2:E5) | =SUM(F2:F5) |
`

func TestUJSortingTheRoadmapNamesOnlyTheRowsThatMoved(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 150}, "roadmap.md", roadmap, "5")
	jump(tm, "B2")
	tm.Press("alt+shift+up")
	tm.WaitFor("Sorted rows 2-5 by column B, ascending · rows 6-7 kept in place")
	quitDiscarding(t, tm)
}

func TestUJANewQuarterColumnLinesUpAndJoinsThePlannedRowWithoutAFalseAlarm(t *testing.T) {
	t.Parallel()
	tm := openFileGrid(t, setup{config: autosaveOff, cols: 150}, "roadmap.md", roadmap, "5")
	jump(tm, "F1")
	tm.Press("alt+c")
	tm.WaitFor("Cell G1")
	tm.Type("Q3 2027")
	tm.Press("enter")
	jump(tm, "G2")
	tm.Type("2")
	tm.Press("enter")
	jump(tm, "G6")
	tm.Type("8")
	tm.Press("enter")
	jump(tm, "A2")
	got := save(t, tm, "roadmap.md")
	tm.WaitStable(300 * time.Millisecond)
	tm.ExpectNoText("leave out")
	tm.ExpectNoText("leaves out")
	if !strings.Contains(got, "=SUM(G2:G5)") || !strings.Contains(got, "=SUM(E2:E5)") {
		t.Fatalf("Planned adds up the new quarter and the old totals stay:\n%s", got)
	}
	delimiter := strings.Split(got, "\n")[3]
	if cells := strings.Split(strings.Trim(delimiter, "|"), "|"); len(cells) != 7 || !strings.HasSuffix(strings.TrimSpace(cells[6]), ":") {
		t.Fatalf("Q3 aligns right like Q2: %q", delimiter)
	}
	harness.Quit(t, tm)
}

func TestUJAnItemAddedAboveCapacityIsTheOnlyRowTheOfferReaches(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"roadmap.md": roadmap}, args: []string{"roadmap.md"}, config: autosaveOff, cols: 150})
	tm.WaitFor("# Roadmap 2027")
	path := filepath.Join(tm.Dir(), "roadmap.md")
	harness.WriteFile(t, path, strings.Replace(roadmap, "| Capacity ", "| Gift cards      |        5 |            2 |     0% |       2 |       1 |\n| Capacity ", 1))
	s := tm.WaitForFunc("the change on disk", func(s *rig.Screen) bool {
		return s.Contains("File changed on disk") || s.Contains("leave out")
	}, 15*time.Second)
	if s.Contains("File changed on disk") {
		tm.ClickText("Reload from disk")
	}
	tm.WaitFor("2 totals leave out row 6")
	tm.ClickText("Extend all")
	got := save(t, tm, "roadmap.md")
	if !strings.Contains(got, "=SUM(E2:E6)") || !strings.Contains(got, "=SUM(F2:F6)") {
		t.Fatalf("Extend all reaches Gift cards and stops before Capacity:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJWriteViewSortsTheTableUnderTheCursorAndSaysWhatMoved(t *testing.T) {
	t.Parallel()
	doc := "# Proben\n\n| Probe | Masse |\n|-------|------:|\n| A | 22,8 |\n| B | 3,5 |\n| C | 100 |\n"
	tm := start(t, setup{files: map[string]string{"Proben.md": doc}, args: []string{"Proben.md"}, config: autosaveOff, cols: 120, env: localeEnv("de_DE.UTF-8")})
	tm.WaitFor("# Proben")
	gotoLine(tm, "5")
	tm.Press("end")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("sort")
	tm.WaitFor("Table: Sort Rows by Column (Ascending)")
	tm.Press("enter")
	tm.WaitFor("Sorted rows 2-3 by column B, ascending")
	got := save(t, tm, "Proben.md")
	if a, b := strings.Index(got, "| B "), strings.Index(got, "| A "); a < 0 || b < 0 || a > b || strings.Index(got, "| C ") < b {
		t.Fatalf("3,5 < 22,8 < 100 under decimal commas:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJTheFixFormulasOfferStaysInTheStatusBarAndStillWorksAfterAnInsert(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Wells.md": wellsOnDisk}, args: []string{"Wells.md"}, config: autosaveOff, cols: 160})
	tm.WaitFor("# Wells")
	path := filepath.Join(tm.Dir(), "Wells.md")
	harness.WriteFile(t, path, strings.Replace(wellsOnDisk, "| A2    | 0.7  |\n", "| A1b   | 0.9  |\n| A2    | 0.7  |\n", 1))
	s := tm.WaitForFunc("the change on disk", func(s *rig.Screen) bool {
		return s.Contains("File changed on disk") || s.Contains("Row 3 was added")
	}, 15*time.Second)
	if s.Contains("File changed on disk") {
		tm.ClickText("Reload from disk")
	}
	tm.WaitFor("2 formulas point at old rows · Fix")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("alt+r")
	tm.WaitFor("Cell A3")
	tm.Type("A0")
	tm.Press("tab")
	tm.Type("0.1")
	tm.Press("enter")
	tm.WaitFor("2 formulas point at old rows · Fix")
	tm.ClickText("formulas point at old rows · Fix")
	tm.WaitFor("Formulas now point at the moved rows")
	tm.WaitGone("old rows · Fix")
	got := save(t, tm, "Wells.md")
	for _, want := range []string{"=AVERAGE(B2:B5)", "=B6+B7", "| A1b   | 0.9  |"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q after fixing past an insert:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}

func TestUJAFormulaRetypedAfterTheOfferIsLeftAsTyped(t *testing.T) {
	t.Parallel()
	tm := start(t, setup{files: map[string]string{"Wells.md": wellsOnDisk}, args: []string{"Wells.md"}, config: autosaveOff, cols: 160})
	tm.WaitFor("# Wells")
	path := filepath.Join(tm.Dir(), "Wells.md")
	harness.WriteFile(t, path, strings.Replace(wellsOnDisk, "| A2    | 0.7  |\n", "| A1b   | 0.9  |\n| A2    | 0.7  |\n", 1))
	s := tm.WaitForFunc("the change on disk", func(s *rig.Screen) bool {
		return s.Contains("File changed on disk") || s.Contains("Row 3 was added")
	}, 15*time.Second)
	if s.Contains("File changed on disk") {
		tm.ClickText("Reload from disk")
	}
	tm.WaitFor("2 formulas point at old rows · Fix")
	gotoLine(tm, "5")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	jump(tm, "B5")
	tm.Type("=MAX(B2:B4)")
	tm.Press("enter")
	tm.WaitFor("1 formula points at old rows · Fix")
	tm.ClickText("formula points at old rows · Fix")
	tm.WaitGone("old rows · Fix")
	got := save(t, tm, "Wells.md")
	for _, want := range []string{"=MAX(B2:B4)", "=B5+B6"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q:\n%s", want, got)
		}
	}
	harness.Quit(t, tm)
}
