package e2e

import (
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func qa2Contrast(fg, bg rig.Color) float64 {
	return theme.Contrast(theme.RGB(fg.R, fg.G, fg.B), theme.RGB(bg.R, bg.G, bg.B))
}

func TestQA2SixteenColourBodyTextIsNeutralAndLegible(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"rainbow-dark", "trans-light", "high-contrast"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{args: []string{"Long.md"}, config: "theme = \"" + id + "\"\n[ui]\n", env: []string{"COLORTERM=", "TERM=xterm"}})
			s := tm.WaitFor("Line 1: the quick")
			if want := builtinThemeName(id); !s.Contains(want) {
				t.Fatalf("the status bar does not show %q:\n%s", want, s.Text())
			}
			tm.SnapshotPNG("sixteen-" + id)
			checks := map[string]rig.Pos{}
			for _, text := range []string{"Line 1: the quick", "Edit", "Ln 1, Col 1"} {
				x, y, ok := s.Find(text)
				if !ok {
					t.Fatalf("%q is not on screen:\n%s", text, s.Text())
				}
				checks[text] = rig.Pos{X: x, Y: y}
			}
			for text, p := range checks {
				c := s.Cell(p.X, p.Y)
				fg, bg := c.Fg, c.Bg
				if c.Reverse {
					fg, bg = bg, fg
				}
				if ratio := qa2Contrast(fg, bg); ratio < 4.5 {
					t.Errorf("%q is drawn %s on %s in 16 colours, contrast %.2f, want at least 4.5", text, fg, bg, ratio)
				}
				if text == "Line 1: the quick" && int(fg.B) > int(fg.R)+40 {
					t.Errorf("body text turned blue in 16 colours: %s", fg)
				}
			}
		})
	}
}

func TestQA2NoColorFindMarksEveryMatchAndReversesTheActiveOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, dir+"/h.md", "# Heading one\n\n## Heading two\n\nplain Heading here\n")
	tm := start(t, launch{dir: dir, args: []string{"h.md"}, env: []string{"NO_COLOR=1"}})
	tm.WaitFor("# Heading one")
	tm.Press("ctrl+f")
	tm.Type("Heading")
	s := tm.WaitForFunc("every match of the full query", func(s *rig.Screen) bool {
		return s.Contains("1 of 3") && qa2Underlined(s, "plain Heading", len("plain "), len("Heading"))
	})
	_, barRow, _ := s.Find("1 of 3")
	var editor []rig.Pos
	for _, p := range s.FindAll("Heading ") {
		if p.Y > 1 && p.Y != barRow {
			editor = append(editor, p)
		}
	}
	if len(editor) != 3 {
		t.Fatalf("want 3 matches in the editor, found %v:\n%s", editor, s.Text())
	}
	active := s.Cell(editor[0].X, editor[0].Y)
	if !active.Reverse || !active.Bold {
		t.Errorf("the active match inside the bold heading is %s, want bold and reversed", active)
	}
	for _, p := range editor[1:] {
		for i := range len("Heading") {
			if c := s.Cell(p.X+i, p.Y); !c.Underlined() || c.Reverse {
				t.Errorf("match cell %d,%d is %s, want underlined and not reversed", p.X+i, p.Y, c)
			}
		}
		if c := s.Cell(p.X+len("Heading")+1, p.Y); c.Underlined() || c.Reverse {
			t.Errorf("text after the match at %d,%d is %s, want plain", p.X+len("Heading")+1, p.Y, c)
		}
	}
	tm.Press("enter")
	s = tm.WaitFor("2 of 3")
	if c := s.Cell(editor[1].X, editor[1].Y); !c.Reverse {
		t.Errorf("after Enter the second match is %s, want reversed", c)
	}
	if c := s.Cell(editor[0].X, editor[0].Y); c.Reverse || !c.Underlined() {
		t.Errorf("after Enter the first match is %s, want underlined only", c)
	}
}

func TestQA2NoColorDisabledMenuItemsAreFaint(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, env: []string{"NO_COLOR=1"}})
	tm.WaitFor("# Long file")
	tm.Press("f10", "down", "right")
	s := tm.WaitFor("Redo")
	rx, ry, _ := s.Find("Redo")
	px, py, _ := s.Find("Paste")
	if redo, paste := s.Cell(rx, ry), s.Cell(px, py); !redo.Faint || paste.Faint {
		t.Fatalf("disabled Redo is %s and enabled Paste is %s, want only Redo faint", redo, paste)
	}
}

func TestQA2FocusedDockTitleIsMarkedWithoutColour(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, env: []string{"NO_COLOR=1"}})
	tm.WaitFor("# Long file")
	tm.Press("alt+p")
	s := tm.WaitFor("Problems")
	x, y, _ := s.Find("Problems")
	if c := s.Cell(x, y); !c.Underlined() {
		t.Fatalf("the focused Problems title is %s, want underlined", c)
	}
	tm.Press("esc")
	tm.WaitForFunc("the Problems title to lose its focus mark", func(s *rig.Screen) bool {
		return s.Contains("Problems") && !s.Cell(x, y).Underlined()
	})
}

func qa2Underlined(s *rig.Screen, text string, from, n int) bool {
	x, y, ok := s.Find(text)
	if !ok {
		return false
	}
	for i := from; i < from+n; i++ {
		if !s.Cell(x+i, y).Underlined() {
			return false
		}
	}
	return true
}

func builtinThemeName(id string) string {
	for _, th := range theme.Builtins() {
		if th.ID == id {
			return th.Name
		}
	}
	return id
}
