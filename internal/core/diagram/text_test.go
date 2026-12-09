package diagram

import (
	"strings"
	"testing"

	"github.com/clipperhouse/displaywidth"
)

func columnOf(line, glyph string) int {
	x := 0
	g := displaywidth.StringGraphemes(line)
	for g.Next() {
		if g.Value() == glyph {
			return x
		}
		x += g.Width()
	}
	return -1
}

func TestInvisibleCharactersInLabelsKeepBoxesSquare(t *testing.T) {
	for name, label := range map[string]string{
		"soft hyphen":     "Soft\u00adhyphen",
		"zero width":      "Zero\u200bwidth",
		"lone joiner":     "Lone\u200djoiner",
		"control":         "Bell\u0007ring",
		"byte order mark": "\ufeffMarked",
	} {
		lines := Text([]string{"flowchart LR", "    a[" + label + "] --> b[Next]"}, false)
		top := columnOf(lines[0], "┐")
		if top < 0 {
			t.Fatalf("%s: no box corner in\n%s", name, strings.Join(lines, "\n"))
		}
		var row string
		for _, line := range lines {
			if strings.Contains(line, "│") && strings.ContainsAny(line, "SZLBM") {
				row = line
			}
		}
		if right := columnOf(strings.Replace(row, "│", " ", 1), "│"); right != top {
			t.Fatalf("%s: the right border is at column %d, the corner at %d:\n%s", name, right, top, strings.Join(lines, "\n"))
		}
		for _, r := range strings.Join(lines, "") {
			if r == '\u00ad' || r == '\u200b' || r == '\u200d' || r == '\ufeff' || r == '\u0007' {
				t.Fatalf("%s: %U reached the grid", name, r)
			}
		}
	}
}

func TestInvisibleCharactersInSequenceLabelsKeepLifelinesStraight(t *testing.T) {
	lines := Text([]string{"sequenceDiagram", "    participant A as Soft\u00adhyphen", "    participant B", "    A->>B: zero\u200bwidth\u00adtext", "    B-->>A: back"}, false)
	want := -1
	for _, line := range lines {
		if strings.Contains(line, "┐") && want < 0 {
			want = columnOf(line, "┐")
		}
		if strings.Contains(line, "\u00ad") || strings.Contains(line, "\u200b") {
			t.Fatalf("an invisible character reached the grid:\n%s", strings.Join(lines, "\n"))
		}
	}
	for _, line := range lines {
		if strings.Contains(line, "Softhyphen") {
			if got := columnOf(strings.Replace(line, "│", " ", 1), "│"); got != want {
				t.Fatalf("the participant box border is at %d, its corner at %d:\n%s", got, want, strings.Join(lines, "\n"))
			}
		}
	}
}
