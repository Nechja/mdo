package code

import (
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	cc "mdoffice/internal/core/code"
)

func TestResultRowsMergeOverlappingContextAndKeepSelection(t *testing.T) {
	var l resultList
	l.reset()
	l.add(groupOf("/p/a.go", []cc.Hit{
		{Line: 3, Text: "three", Before: []string{"two"}, After: []string{"four"}},
		{Line: 4, Text: "four", Before: []string{"three"}, After: []string{"five"}},
	}))
	var got []string
	for _, r := range l.rows {
		got = append(got, map[rowKind]string{rowFile: "F", rowHit: "H", rowContext: "C"}[r.kind]+itoa(r.line))
	}
	if strings.Join(got, " ") != "F0 C2 H3 H4 C5" {
		t.Fatalf("rows = %v", got)
	}
	l.move(1)
	l.move(1)
	if r, _ := l.current(); r.kind != rowHit || r.line != 3 {
		t.Fatalf("down from the file row lands on %v, context rows must be skipped", r)
	}
	l.move(1)
	l.add(groupOf("/p/b.go", []cc.Hit{{Line: 0, Text: "x"}}))
	if r, _ := l.current(); r.line != 4 || r.group != 0 {
		t.Fatalf("streaming a new file moved the selection to %v", r)
	}
	l.toggle(0, true)
	if len(l.rows) != 3 || l.total != 3 {
		t.Fatalf("collapsed rows = %d total = %d", len(l.rows), l.total)
	}
	if i := l.nextHit(l.selected, 1); l.rows[i].group != 1 {
		t.Fatal("next hit skips a collapsed file")
	}
}

func TestExcerptKeepsTheMatchVisibleAndMapsTabs(t *testing.T) {
	line := "\t\tif x := " + strings.Repeat("y", 80) + " needle; z {"
	at := strings.Index(line, "needle")
	text, ranges := excerpt(line, [][2]int{{at, at + 6}}, 40)
	if len(ranges) != 1 || text[ranges[0][0]:ranges[0][1]] != "needle" {
		t.Fatalf("highlight lost: %q %v", text, ranges)
	}
	if !strings.HasPrefix(text, "…") || ranges[0][0] > 40 {
		t.Fatalf("a far match must be windowed into view: %q %v", text, ranges)
	}
	short, r := excerpt("\tfoo", [][2]int{{1, 4}}, 40)
	if short != "    foo" || r[0] != [2]int{4, 7} {
		t.Fatalf("tab expansion: %q %v", short, r)
	}
}

func TestViewModeGlobs(t *testing.T) {
	cases := map[string]bool{
		"vendor/x/y.go":            true,
		"a/node_modules/b/c.js":    true,
		"api/v1/types.pb.go":       true,
		"zz_generated.deepcopy.go": true,
		"web/app.min.js":           true,
		"go.sum":                   true,
		"internal/vendored.go":     false,
		"cmd/main.go":              false,
	}
	for rel, want := range cases {
		if got := matchesGlobs(rel, defaultViewGlobs); got != want {
			t.Errorf("%s: view mode %v, want %v", rel, got, want)
		}
	}
}

func crumbNames(syms []cc.Symbol, at buffer.Pos) string {
	var names []string
	for _, s := range breadcrumbs(syms, at) {
		names = append(names, s.Name)
	}
	return strings.Join(names, " > ")
}

func TestBreadcrumbsNestAndUseContainers(t *testing.T) {
	at := func(l1, l2 int) buffer.Range {
		return buffer.Range{Start: buffer.Pos{Line: l1}, End: buffer.Pos{Line: l2}}
	}
	py := []cc.Symbol{
		{Name: "Animal", Range: at(0, 10)},
		{Name: "speak", Depth: 1, Range: at(4, 6)},
		{Name: "make", Range: at(12, 14)},
	}
	if got := crumbNames(py, buffer.Pos{Line: 5}); got != "Animal > speak" {
		t.Errorf("python crumbs = %q", got)
	}
	goSyms := []cc.Symbol{
		{Name: "Store", Kind: cc.SymbolStruct, Range: at(0, 3)},
		{Name: "items", Kind: cc.SymbolField, Depth: 1, Range: at(1, 1)},
		{Name: "Add", Kind: cc.SymbolMethod, Container: "Store", Range: at(5, 8)},
	}
	if got := crumbNames(goSyms, buffer.Pos{Line: 6}); got != "Store > Add" {
		t.Errorf("go crumbs = %q", got)
	}
	if got := crumbNames(goSyms, buffer.Pos{Line: 1}); got != "Store" {
		t.Errorf("fields are not crumbs: %q", got)
	}
	chain := breadcrumbs(goSyms, buffer.Pos{Line: 6})
	if !inScope(goSyms[2], &chain[0]) || inScope(goSyms[2], &chain[1]) {
		t.Errorf("the receiver crumb scopes its methods and a crumb does not contain itself")
	}
	if !inScope(py[1], &py[0]) || inScope(py[2], &py[0]) {
		t.Errorf("a class crumb scopes exactly the symbols inside it")
	}
}

func TestOnlySourceLanguagesGetCodeFeatures(t *testing.T) {
	for _, lang := range []string{"", "text", "Diff", "diff", "Patch", "Markdown", "Log", "plaintext"} {
		if sourceLanguage(lang) {
			t.Errorf("%q must not get indentation folds or code navigation", lang)
		}
	}
	for _, lang := range []string{"Go", "Python", "JavaScript", "Rust", "C", "YAML"} {
		if !sourceLanguage(lang) {
			t.Errorf("%q is source code", lang)
		}
	}
}

func TestSearchBatchesApplyInOrderEvenWhenTheLastArrivesFirst(t *testing.T) {
	j := &searchJob{}
	g := func(path string) []fileGroup { return []fileGroup{{path: path}} }
	var applied []string
	take := func(bs []searchBatch) {
		for _, b := range bs {
			for _, gr := range b.groups {
				applied = append(applied, gr.path)
			}
		}
	}
	take(j.arrive(searchBatch{n: 2, last: true, groups: g("c")}))
	if j.finished || len(applied) != 0 {
		t.Fatalf("the final batch overtook earlier ones and finished the job: %v", applied)
	}
	take(j.arrive(searchBatch{n: 0, groups: g("a")}))
	if j.finished {
		t.Fatal("finished with batch 1 still missing")
	}
	take(j.arrive(searchBatch{n: 1, groups: g("b")}))
	if !j.finished || strings.Join(applied, "") != "abc" {
		t.Fatalf("applied %v finished=%v, want abc and finished", applied, j.finished)
	}
}

func TestOlderDiagnosticsNeverReplaceNewerOnesForAFile(t *testing.T) {
	o := diagOrder{}
	if !o.fresh("a.go", 2) {
		t.Fatal("the first publish is fresh")
	}
	if o.fresh("a.go", 1) {
		t.Fatal("a publish that was sent earlier but arrived later must be dropped")
	}
	if !o.fresh("b.go", 1) || !o.fresh("a.go", 3) {
		t.Fatal("ordering is per file and newer publishes apply")
	}
}
