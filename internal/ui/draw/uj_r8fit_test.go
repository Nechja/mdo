package draw

import "testing"

func TestR8FitTruncatePathKeepsTheFileName(t *testing.T) {
	cases := []struct {
		path  string
		width int
		want  string
	}{
		{"packages/web-app/src/components/Button.tsx", 30, "packages/web-app/s…/Button.tsx"},
		{"Kapitel/Einleitung/Grundlagen der Thermodynamik.md", 40, "Kapitel…/Grundlagen der Thermodynamik.md"},
		{"recetas/pan dulce.md", 40, "recetas/pan dulce.md"},
		{"a/very-long-file-name-that-cannot-fit.md", 12, "very-long-f…"},
		{"no folder at all but long.md", 10, "no folder…"},
	}
	for _, c := range cases {
		got := TruncatePath(c.path, c.width, "…")
		if TextWidth(got) > c.width {
			t.Errorf("%q at %d is %d wide: %q", c.path, c.width, TextWidth(got), got)
		}
		if got != c.want {
			t.Errorf("%q at %d: got %q want %q", c.path, c.width, got, c.want)
		}
	}
}

func TestR8FitTruncateNameKeepsTheEndAndExtension(t *testing.T) {
	cases := []struct {
		name  string
		width int
		want  string
	}{
		{"2026-12-09-meeting-with-the-flour-supplier.md", 20, "2026-12-09-…plier.md"},
		{"Literaturverzeichnis.md", 30, "Literaturverzeichnis.md"},
		{"CONTRIBUTING-GUIDELINES-FOR-NEW-PEOPLE", 16, "CONTRIBUTI…EOPLE"},
		{"índice de recetas navideñas.md", 18, "índice de …eñas.md"},
	}
	for _, c := range cases {
		got := TruncateName(c.name, c.width, "…")
		if TextWidth(got) > c.width {
			t.Errorf("%q at %d is %d wide: %q", c.name, c.width, TextWidth(got), got)
		}
		if got != c.want {
			t.Errorf("%q at %d: got %q want %q", c.name, c.width, got, c.want)
		}
	}
}
