package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestQCChromeSeparatesMenuBarTabsAndKeepsTheMarkOnTheRight(t *testing.T) {
	for _, th := range []string{"rainbow-dark", "rainbow-light"} {
		t.Run(th, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir+"/a.md", "alpha\n")
			writeFile(t, dir+"/b.md", "bravo\n")
			tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, config: "theme = \"" + th + "\"\n[ui]\n", cols: 120, rows: 30})
			tm.WaitFor("bravo")
			s := tm.Screen()
			bar := s.Line(0)
			if !strings.HasPrefix(bar, " File ") || !strings.HasSuffix(strings.TrimRight(bar, " "), "▌ MDO") || strings.Contains(bar, "Markdown Office") {
				t.Fatalf("menus start at the left and the MDO mark ends the bar: %q", bar)
			}
			if x := findOnRow(t, s, 0, "MDO"); x != 120-4 {
				t.Fatalf("the mark keeps one cell of padding on the right, MDO is at column %d", x)
			}
			a, b := tabX(t, tm, "a.md"), tabX(t, tm, "b.md")
			menuBg, stripBg := s.Cell(0, 0).Bg, s.Cell(119, tabRow).Bg
			inactiveBg, activeBg := s.Cell(a, tabRow).Bg, s.Cell(b, tabRow).Bg
			if menuBg == stripBg {
				t.Fatalf("the menu bar and the tab bar share a background %v", menuBg)
			}
			if inactiveBg == activeBg || inactiveBg == stripBg {
				t.Fatalf("tabs need their own backgrounds: strip %v inactive %v active %v", stripBg, inactiveBg, activeBg)
			}
			gap := closeX(t, tm, "a.md") + 2
			if s.Cell(gap, tabRow).Bg != stripBg || s.Cell(gap+1, tabRow).Bg != activeBg || s.Cell(gap+1, tabRow).Content != "▎" {
				t.Fatalf("a strip-coloured cell and active accent bar separate the tabs at column %d:\n%s", gap, s.Line(tabRow))
			}
			if !s.Cell(b, tabRow).Bold || s.Cell(a, tabRow).Bold {
				t.Fatalf("only the active tab is bold")
			}
			if s.Cell(b, tabRow).Underline != rig.UnderlineNone || s.Cell(a, tabRow).Underline != rig.UnderlineNone {
				t.Fatalf("tabs do not underline their filenames")
			}
			tm.Type("!")
			waitTabGlyph(tm, "b.md", dirtyGlyph)
			tm.SnapshotPNG(th)
			tm.ClickText("MDO")
			tm.WaitFor("Color Theme…")
			tm.Resize(50, 16)
			narrow := tm.WaitForFunc("the menu bar overflows", func(s *rig.Screen) bool { return strings.Contains(s.Line(0), "…") })
			if strings.Contains(narrow.Line(0), "▌") || strings.Contains(narrow.Line(0), "MDO") {
				t.Fatalf("the mark goes before any menu does: %q", narrow.Line(0))
			}
			tm.Close()
		})
	}
}
