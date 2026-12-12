package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func selectDensityFromMenu(t testing.TB, tm *rig.Term, label string) {
	t.Helper()
	harness.ClickMenu(t, tm, "Preferences")
	harness.ClickMenuItem(t, tm, "Density")
	harness.ClickMenuItem(t, tm, label)
	menuClosed(tm)
}

func TestUIDensitySwitchesLiveFromMenuAndChangesSpacing(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
	home := t.TempDir()
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md"}, cols: 120, rows: 36})
	s := tm.WaitFor("bravo")

	// Default is Cozy: menuTitleGap=1 -> " File   Edit " (3 spaces between titles), 1-row tab bar.
	if !strings.Contains(s.Line(0), " File   Edit ") {
		t.Fatalf("Cozy default menu bar should have 1-cell gap between titles: %q", s.Line(0))
	}
	cozyStride := tabX(t, tm, "b.md") - tabX(t, tm, "a.md")
	cozyTextX, _, _ := s.Find("bravo")
	_, cozyFilesY, _ := s.Find("Files")

	// Switch to Bigus Monitor via View > Appearance > Density.
	selectDensityFromMenu(t, tm, "Bigus Monitor")
	s = tm.WaitForFunc("Bigus Monitor menu bar gap", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(0), " File    Edit ")
	})
	chromeWaitConfig(t, tm, `density = "bigus-monitor"`)
	bigusStride := tabX(t, tm, "b.md") - tabX(t, tm, "a.md")
	bigusTextX, _, _ := s.Find("bravo")
	_, bigusFilesY, _ := s.Find("Files")
	if bigusFilesY != cozyFilesY {
		t.Fatalf("Bigus Monitor should keep a 1-row tab bar (Files moved from row %d to %d):\n%s", cozyFilesY, bigusFilesY, s.Text())
	}
	if !strings.Contains(s.Line(tabRow), "▎") {
		t.Fatalf("Bigus Monitor active tab should draw a left accent bar:\nrow %d: %q", tabRow, s.Line(tabRow))
	}
	if bigusStride <= cozyStride {
		t.Fatalf("Bigus Monitor tab stride (%d) should exceed Cozy (%d):\n%s", bigusStride, cozyStride, s.Line(tabRow))
	}
	if bigusTextX <= cozyTextX {
		t.Fatalf("Bigus Monitor gutter margin (text at x=%d) should exceed Cozy (x=%d)", bigusTextX, cozyTextX)
	}

	// Verify Bigus Monitor dropdown has top blank padding row and 3-cell horizontal padding.
	harness.ClickMenu(t, tm, "File")
	s = tm.WaitFor("Open File…")
	box := menuBoxes(s)[0]
	if menuTopPad(s, box) != 1 {
		t.Fatalf("Bigus Monitor dropdown should have 1-row top padding:\n%s", s.Text())
	}
	tm.Press("esc")
	menuClosed(tm)

	// Switch to Compact via View > Appearance > Density.
	selectDensityFromMenu(t, tm, "Compact")
	s = tm.WaitForFunc("Compact menu bar gap", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(0), " File  Edit ")
	})
	chromeWaitConfig(t, tm, `density = "compact"`)
	compactStride := tabX(t, tm, "b.md") - tabX(t, tm, "a.md")
	compactTextX, _, _ := s.Find("bravo")
	if compactStride >= cozyStride {
		t.Fatalf("Compact tab stride (%d) should be tighter than Cozy (%d):\n%s", compactStride, cozyStride, s.Line(tabRow))
	}
	if compactTextX >= cozyTextX {
		t.Fatalf("Compact gutter margin (text at x=%d) should be tighter than Cozy (x=%d)", compactTextX, cozyTextX)
	}

	// Verify Compact dropdown has no top blank padding row.
	harness.ClickMenu(t, tm, "File")
	s = tm.WaitFor("Open File…")
	box = menuBoxes(s)[0]
	if menuTopPad(s, box) != 0 {
		t.Fatalf("Compact dropdown should have 0-row top padding:\n%s", s.Text())
	}
	tm.Press("esc")
	menuClosed(tm)

	// Switch to So Smol via View > Appearance > Density.
	selectDensityFromMenu(t, tm, "So Smol")
	chromeWaitConfig(t, tm, `density = "so-smol"`)
	tm.WaitForFunc("So Smol tighter tab stride", func(s *rig.Screen) bool {
		ax, _, okA := s.Find("a.md")
		bx, _, okB := s.Find("b.md")
		return okA && okB && (bx-ax) < compactStride
	})
	quit(t, tm)

	// Persistence across restart: So Smol stays active on relaunch.
	again := start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md"}, cols: 120, rows: 36})
	s = again.WaitFor("bravo")
	if !strings.Contains(s.Line(0), " File  Edit ") {
		t.Fatalf("So Smol density did not persist across restart: %q", s.Line(0))
	}
	if stride := tabX(t, again, "b.md") - tabX(t, again, "a.md"); stride >= compactStride {
		t.Fatalf("So Smol tab stride (%d) did not persist across restart (compact was %d)", stride, compactStride)
	}
	quit(t, again)
}

func TestUIDensityCommandPaletteAndNarrowTerminalSafety(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "note.md"), "# Density\n\nBody text.\n")
	tm := start(t, launch{dir: dir, args: []string{"note.md"}, cols: 100, rows: 30})
	tm.WaitFor("Body text.")

	// Switch via Command Palette "UI Density…".
	harness.RunPalette(tm, "UI Density", "View: UI Density…")
	tm.WaitFor("Bigus Monitor")
	tm.Type("bigus")
	tm.Press("enter")
	tm.WaitForFunc("Bigus Monitor applied via palette", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(0), " File    Edit ")
	})

	// Resize to a very narrow/short terminal and open menus across densities without crashing.
	tm.Resize(40, 12)
	tm.WaitFor("Body text.")
	tm.Press("alt+f")
	tm.WaitFor("Open File…")
	tm.Press("esc")
	menuClosed(tm)

	// Switch to So Smol on narrow terminal via palette.
	harness.RunPalette(tm, "UI Density", "View: UI Density…")
	tm.WaitFor("So Smol")
	tm.Type("smol")
	tm.Press("enter")
	tm.WaitForFunc("So Smol applied on narrow terminal", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(0), " File  Edit ")
	})
	tm.Press("alt+f")
	tm.WaitFor("Open File…")
	tm.Press("esc")
	quit(t, tm)
}
