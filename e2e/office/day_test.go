package office_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func palette(tm *rig.Term, query, row string) {
	tm.Press("ctrl+k")
	tm.WaitFor("Type a command")
	tm.Type(query)
	tm.WaitFor(row)
	tm.Press("enter")
	tm.WaitGone("Type a command")
}

func cell(tm *rig.Term, ref string, values ...string) {
	tm.Press("ctrl+g")
	tm.Type(ref)
	tm.Press("enter")
	tm.WaitFor("Cell " + strings.ToUpper(ref))
	for i, v := range values {
		if i > 0 {
			tm.Press("tab")
		}
		tm.Type(v)
	}
	tm.Press("enter")
}

func TestADayAtTheOfficeByKeyboard(t *testing.T) {
	t.Parallel()
	tm := start(t, office{files: map[string]string{"Roadmap.md": roadmap}})
	s := tm.WaitFor("New Picture…")
	for _, app := range []string{"Write", "Mathlines", "Deck", "Pixels"} {
		if !s.Contains(app) {
			t.Fatalf("the welcome tab must list %s:\n%s", app, s.Text())
		}
	}

	tm.Press("ctrl+n")
	tm.WaitFor("Untitled-1")
	tm.Type("# Plan")
	tm.Press("enter", "enter")
	tm.Type("We shipp the office, see [[road")
	tm.WaitFor("▪ Roadmap")
	tm.Press("enter")
	tm.WaitFor("see [[Roadmap]]")
	tm.Press("end", "enter", "enter")

	palette(tm, "insert sheet", "Mathlines: Insert Sheet…")
	tm.WaitFor("Size (columns x rows)")
	tm.Press("ctrl+a")
	tm.Type("3x3")
	tm.Press("enter")
	tm.WaitFor("4 rows × 3 columns")
	cell(tm, "a1", "Item", "Cost", "Count")
	cell(tm, "a2", "Desk", "120", "2")
	cell(tm, "a3", "Lamp", "30", "4")
	cell(tm, "b4", "=SUM(B2:B3)")
	tm.WaitFor("150")
	tm.Press("ctrl+e")
	tm.WaitFor("=SUM(B2:B3) → 150")

	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("Plan.md")
	tm.Press("enter")
	tm.WaitFor("Saved Plan.md")
	tm.WaitFor("▪ Plan.md")

	tm.Press("alt+p")
	tm.WaitFor("Not in the dictionary › ship")
	tm.Press("f")
	tm.WaitFor("We ship the office")
	tm.WaitFor("Spelling: OK")
	tm.Press("esc")
	tm.Press("alt+p")
	tm.WaitGone("Problems")

	tm.Press("ctrl+r")
	tm.WaitFor("Replace   All")
	tm.Type("office")
	tm.WaitFor("1 of 1")
	tm.Press("tab")
	tm.Type("suite")
	tm.Press("alt+a")
	tm.WaitFor("We ship the suite")
	tm.Press("esc")
	tm.WaitGone("Replace   All")

	tm.Press("ctrl+end")
	tm.Press("enter")
	tm.Press("alt+shift+n")
	tm.WaitFor("Slide 2/2")
	tm.Type("Costs")
	tm.Press("enter", "enter")
	tm.Type("- Desks and lamps")
	tm.Press("f5")
	tm.WaitFor("1 / 2")
	tm.Press("right")
	s = tm.WaitFor("2 / 2")
	if !s.Contains("Desks and lamps") {
		t.Fatalf("the second slide shows its bullet:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("- Desks and lamps")

	tm.Press("ctrl+end", "enter", "enter")
	palette(tm, "insert drawing", "Insert Drawing…")
	tm.WaitFor("Canvas size in pixels")
	tm.Press("ctrl+a")
	tm.Type("8")
	tm.Press("enter")
	tm.WaitFor("Palette for the 8×8 drawing")
	tm.Press("enter")
	tm.WaitFor("8×8 px")
	tm.Press("space", "right", "space")
	tm.WaitFor("X 1, Y 0")
	tm.Press("ctrl+e")
	tm.WaitFor("Alt+U to paint")
	tm.ExpectNoText("rr......")
	tm.Press("down", "alt+}")
	tm.WaitFor("rr......")
	tm.Press("alt+{")
	tm.WaitGone("rr......")

	tm.Press("f9")
	tm.WaitFor("◐ Rainbow Light")
	tm.Press("f9")
	tm.WaitFor("◐ Rainbow Dark")
	tm.Press("shift+f9")
	tm.WaitFor("Preferences")
	tm.Press("esc")

	tm.Press("ctrl+s")
	tm.WaitFor("Saved Plan.md")
	palette(tm, "export as plain", "File: Export as Plain Text…")
	tm.WaitFor("Save to")
	tm.Press("enter")
	tm.WaitFor("Exported to")

	tm.Press("alt+n")
	tm.WaitFor("Jump to a note by name or alias")
	tm.Type("road")
	tm.Press("enter")
	tm.WaitFor("# Roadmap")
	tm.WaitFor("1 backlink")
	tm.Press("alt+,")
	tm.WaitFor("# Plan")
	harness.Quit(t, tm)

	plan := harness.ReadFile(t, filepath.Join(tm.Dir(), "Plan.md"))
	for _, want := range []string{
		"# Plan\n\nWe ship the suite, see [[Roadmap]]\n",
		"| Item | Cost        | Count |",
		"| Lamp | 30          | 4     |",
		"=SUM(B2:B3)",
		"\n---\n\n## Costs\n\n- Desks and lamps\n",
		"```pixels\nsize: 8x8\n",
		"\nrr......\n",
	} {
		if !strings.Contains(plan, want) {
			t.Fatalf("Plan.md lacks %q:\n%s", want, plan)
		}
	}
	if text := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "Plan.txt")); !strings.Contains(text, "We ship the suite") || !strings.Contains(text, "Desks and lamps") {
		t.Fatalf("the plain text export lost the prose:\n%s", text)
	}
}

func click(t testing.TB, tm *rig.Term, text string) {
	t.Helper()
	x, y := find(t, tm.WaitFor(text), text)
	tm.Click(x+1, y)
}

func TestADayAtTheOfficeWithOnlyTheMouse(t *testing.T) {
	t.Parallel()
	tm := start(t, office{})
	tm.WaitFor("New Presentation")
	click(t, tm, "▪ Budget.md")
	tm.WaitFor("# Budget")

	x, y := find(t, tm.Screen(), "| Jan")
	tm.Click(x+3, y)
	tm.WaitFor("Ln 7, Col")
	click(t, tm, " View ")
	click(t, tm, "Open Sheet")
	s := tm.WaitFor("Cell A2")
	x, y = find(t, s, "1350")
	tm.Click(x+1, y)
	tm.WaitFor("Cell B3")
	click(t, tm, "¶ Write")
	tm.WaitFor("| Month | Income |")

	x, y = find(t, tm.Screen(), "[[Roadmap]]")
	tm.RightClick(x+4, y)
	click(t, tm, "Follow Link")
	tm.WaitFor("# Roadmap")
	tm.WaitFor("▪ Roadmap.md ×")
	click(t, tm, "≡ Outline")
	tm.WaitFor("Filter headings")
	click(t, tm, "  Later")
	tm.WaitFor("Ln 5, Col 1")
	click(t, tm, "▤ Files")

	click(t, tm, "▪ Talk.md")
	tm.WaitFor("Slide 1/2")
	click(t, tm, " Tools ")
	click(t, tm, "Deck  ")
	click(t, tm, "Present from First Slide")
	tm.WaitFor("1 / 2")
	tm.Click(60, 10)
	tm.WaitFor("2 / 2")
	tm.Click(60, 10)
	tm.WaitFor("End of the deck")
	tm.Click(60, 10)
	tm.WaitFor("Slide 2/2")

	s = tm.WaitStable(250 * time.Millisecond)
	_, rows := s.Size()
	x, _ = find(t, s, "◐ Rainbow Dark")
	tm.Click(x+3, rows-1)
	tm.WaitFor("Pick a theme")
	x, y = find(t, tm.Screen(), "trans-dark")
	tm.Wheel(x, y, 3)
	tm.Wheel(x, y, -3)
	tm.Click(x, y)
	tm.WaitFor("◐ Trans Dark")
	tm.DoubleClick(x, y)
	tm.WaitGone("Pick a theme")
	tm.WaitFor("◐ Trans Dark")

	click(t, tm, " Insert ")
	click(t, tm, "Insert Horizontal Rule")
	tm.WaitFor("▪ Talk.md ●")
	click(t, tm, " File ")
	click(t, tm, "Save    ")
	tm.WaitFor("Saved Talk.md")
	x, y = find(t, tm.Screen(), "▪ Roadmap.md ×")
	tm.Click(x+len([]rune("▪ Roadmap.md ×"))-1, y)
	tm.WaitGone("▪ Roadmap.md ×")
	click(t, tm, " File ")
	click(t, tm, "Quit  ")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("quitting from the menu exits cleanly, got %d", code)
	}
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Talk.md")); got == talk || !strings.Contains(got, "# Numbers") {
		t.Fatalf("the rule inserted by menu was not saved:\n%s", got)
	}
}

func TestADayAtTheOfficeInASmallTerminal(t *testing.T) {
	t.Parallel()
	for _, icons := range []string{"unicode", "ascii"} {
		t.Run(icons, func(t *testing.T) {
			t.Parallel()
			tm := start(t, office{cols: 60, rows: 16, env: []string{"MDO_ICONS=" + icons}})
			s := tm.WaitFor("Pixels")
			for _, app := range []string{"Write", "Mathlines", "Deck", "Pixels"} {
				if !s.Contains(app) {
					t.Fatalf("the welcome tab must list %s at 60x16:\n%s", app, s.Text())
				}
			}
			tm.Press("ctrl+p")
			tm.WaitFor("Quick Open")
			tm.Type("budg")
			tm.WaitFor("Budget.md")
			tm.Press("enter")
			tm.WaitFor("# Budget")
			tm.WaitFor("Ln 1, Col 1")

			goToLine(tm, "7")
			tm.Press("alt+a")
			tm.WaitFor("A2")
			s = tm.WaitFor("1350")
			if !s.Contains("Income") || !s.Contains("960") {
				t.Fatalf("the sheet must stay readable at 60x16:\n%s", s.Text())
			}
			tm.Press("ctrl+e")
			tm.WaitFor("| Month")

			tm.Press("alt+b")
			tm.WaitFor("LINKED MENTIONS")
			tm.Press("esc")
			tm.WaitGone("LINKED MENTIONS")

			tm.Press("ctrl+f")
			tm.Type("jan")
			tm.WaitFor("1 of 1")
			tm.Press("esc")
			tm.WaitGone("1 of 1")

			tm.Press("alt+p")
			tm.WaitFor("Not in the dictionary")
			tm.Press("f")
			tm.WaitFor("No problems in this document")
			tm.Press("esc")
			tm.Press("alt+p")
			tm.WaitGone("Problems")

			tm.Press("ctrl+k")
			tm.WaitFor("Type a command")
			tm.Type("new slide")
			tm.WaitFor("Deck: New Slide")
			tm.Press("esc")
			tm.WaitGone("Type a command")

			tm.Press("shift+f9")
			tm.WaitFor("Preferences")
			tm.Press("esc")
			tm.WaitGone("Preferences")

			tm.Press("f5")
			tm.WaitFor("1 / 1")
			tm.Press("esc")
			tm.WaitFor("# Budget")

			tm.Press("f10")
			tm.WaitFor("New File")
			for range 9 {
				tm.Press("right")
			}
			tm.Press("esc")
			tm.Press("esc")

			tm.Press("ctrl+s")
			tm.WaitFor("Saved Budget.md")
			s = tm.Screen()
			if icons == "ascii" {
				for y := 0; y < 16; y++ {
					for _, r := range s.Line(y) {
						if r > 127 {
							t.Fatalf("the ascii icon set must keep the screen ASCII, found %q:\n%s", r, s.Text())
						}
					}
				}
			}
			harness.Quit(t, tm)
			if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Budget.md")); !strings.Contains(got, "Notes about the plan") {
				t.Fatalf("the spelling fix was not saved:\n%s", got)
			}
		})
	}
}
