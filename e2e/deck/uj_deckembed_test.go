package deck

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJEmbedsShowWhenPresentingAndInTheSlidesExport(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"talks/roadmap.md":   "---\ndeck: true\n---\n# Roadmap\n\n---\n\n## Where we stand\n\n![[status#Numbers]]\n\n---\n\n## Risks\n\n![[notes/risiken]]\n",
		"status.md":          "# Status\n\nIntro that stays out.\n\n## Numbers\n\nRevenue grew nine percent.\n\n## Later\n\nNot embedded.\n",
		"notes/risiken.md":   "---\ntags: x\n---\n# Risiken\n\nLieferkette bleibt knapp.\n\n---\n\nZweiter Teil.\n\n![chart](chart.png)\n",
		"notes/chart.png":    "",
		"talks/elsewhere.md": "x\n",
	}
	tm := start(t, launch{cols: 120, rows: 36, files: files, open: "talks/roadmap.md"})
	tm.WaitFor("# Roadmap")
	tm.WaitFor("Slide 1/3")
	tm.Press("f5")
	tm.WaitFor("1 / 3")
	tm.Press("right")
	s := tm.WaitFor("Revenue grew nine percent.")
	if s.Contains("Intro that stays out") || s.Contains("Not embedded") {
		t.Fatalf("the embed brought in more than its section:\n%s", s.Text())
	}
	tm.Press("right")
	s = tm.WaitFor("Lieferkette bleibt knapp.")
	if !s.Contains("3 / 3") || !s.Contains("Zweiter Teil.") {
		t.Fatalf("a rule inside the embedded note split the slide:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("# Roadmap")

	runPalette(tm, "slides as html", "Deck: Export Slides as HTML")
	tm.WaitFor("Exported roadmap.html")
	out := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "talks", "roadmap.html"))
	for _, want := range []string{"Revenue grew nine percent.", "Lieferkette bleibt knapp.", "Zweiter Teil."} {
		if !strings.Contains(out, want) {
			t.Errorf("the slides export lacks %q", want)
		}
	}
	for _, gone := range []string{"![[", "Not embedded", "tags: x"} {
		if strings.Contains(out, gone) {
			t.Errorf("the slides export contains %q", gone)
		}
	}
	if n := strings.Count(out, `id="slide-`); n != 3 {
		t.Errorf("the export has %d slides, want 3", n)
	}
	quit(t, tm)
}
