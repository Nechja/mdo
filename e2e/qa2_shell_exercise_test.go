package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func qa2Storm(tm *rig.Term) {
	for i := 0; i < 20; i++ {
		tm.Resize(40+(i*37)%90, 10+(i*11)%28)
	}
	tm.Resize(100, 30)
}

func TestQA2RapidResizesKeepEveryOverlayUsable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		open  func(tm *rig.Term)
		shown string
		close string
	}{
		{"menu", func(tm *rig.Term) { tm.Press("alt+f") }, "Save As", "esc"},
		{"palette", func(tm *rig.Term) { tm.Press("f1") }, palettePrompt, "esc"},
		{"picker", func(tm *rig.Term) { qa2RunCommand(tm, "Color Theme…") }, "Pick a theme", "esc"},
		{"prompt", func(tm *rig.Term) { tm.Press("ctrl+g") }, "Go to Line", "esc"},
		{"dialog", func(tm *rig.Term) { qa2RunCommand(tm, "About MDO") }, "Write, Mathlines, Deck", "esc"},
		{"find", func(tm *rig.Term) { tm.Press("ctrl+f"); tm.Type("fox") }, " of 400", "esc"},
		{"drawer", func(tm *rig.Term) { tm.Resize(60, 16); tm.Press("ctrl+e") }, "▤ Files", "esc"},
		{"context", func(tm *rig.Term) { tm.RightClick(60, 10) }, "Paste", "esc"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{args: []string{"Long.md"}, cols: 100, rows: 30, config: autosaveOff})
			tm.WaitFor("# Long file")
			c.open(tm)
			tm.WaitFor(c.shown)
			qa2Storm(tm)
			tm.WaitForFunc("the app to redraw at 100x30 with the overlay", func(s *rig.Screen) bool {
				return s.Contains(c.shown) && strings.Contains(s.Line(0), "Help") && (strings.HasPrefix(s.Line(29), " Long.md") || c.name == "menu") && strings.Contains(s.Line(29), "Ln ")
			})
			tm.Press(c.close)
			if c.name != "drawer" {
				tm.WaitGone(c.shown)
			}
			tm.ExpectText("the quick brown fox")
			tm.Type("x")
			rowContains(tm, tabRow, "Long.md "+dirtyGlyph)
			quit2(t, tm, dontSave)
		})
	}
}

func TestQA2AboutShowsTheVersionAndClosesEveryWay(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	for _, close := range []func(){
		func() { tm.Press("esc") },
		func() { tm.Press("enter") },
		func() { tm.ClickText("OK") },
	} {
		qa2RunCommand(tm, "About MDO")
		s := tm.WaitFor("Write, Mathlines, Deck and Pixels")
		if !s.Contains("mdo ") {
			t.Fatalf("the About dialog does not show the version:\n%s", s.Text())
		}
		tm.SnapshotPNG("about")
		close()
		tm.WaitGone("Write, Mathlines, Deck and Pixels")
	}
	quit(t, tm)
}

func TestQA2ToastsStackNewestAtTheBottomAndAClickDismissesOne(t *testing.T) {
	t.Parallel()
	tm := startPlugin(t, launch{args: []string{"README.md"}})
	tm.WaitFor("sample vault")
	pluginRun(tm, "testplugin.toasts")
	s := tm.WaitFor("Error toast")
	if s.Contains("Info toast") || s.Contains("Success toast") {
		t.Fatalf("at most two toasts show at once:\n%s", s.Text())
	}
	last := -1
	for _, text := range []string{"Warning toast", "Error toast"} {
		_, y, ok := s.Find(text)
		if !ok || y <= last {
			t.Fatalf("toasts stack oldest at the top, newest at the bottom: %q at row %d after %d\n%s", text, y, last, s.Text())
		}
		last = y
	}
	tm.ClickText("Error toast")
	tm.WaitGone("Error toast")
	if s = tm.Screen(); !s.Contains("Warning toast") {
		t.Fatalf("a click dismisses only the toast it lands on:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.ExpectText("Warning toast")
	quit(t, tm)
}

func TestQA2DumbTerminalStartsWithoutColourAndQuits(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, env: []string{"TERM=dumb", "COLORTERM="}})
	s := tm.WaitFor("# Long file")
	cols, rows := s.Size()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if c := s.Cell(x, y); !c.Fg.Default || !c.Bg.Default {
				t.Fatalf("TERM=dumb drew colour at %d,%d: fg %v bg %v\n%s", x, y, c.Fg, c.Bg, s.Text())
			}
		}
	}
	tm.Press("ctrl+f")
	tm.Type("fox")
	tm.WaitFor(" of 400")
	tm.WaitForFunc("the active match to be reversed and the others underlined", func(s *rig.Screen) bool {
		reversed, underlined := 0, 0
		_, rows := s.Size()
		for y := 0; y < rows; y++ {
			x := strings.Index(s.Line(y), "fox jumps")
			if x < 0 {
				continue
			}
			x = len([]rune(s.Line(y)[:x]))
			c := s.Cell(x, y)
			if c.Reverse {
				reversed++
			}
			if c.Underline != rig.UnderlineNone {
				underlined++
			}
		}
		return reversed == 1 && underlined > 1
	})
	tm.Press("esc")
	quit(t, tm)
}
