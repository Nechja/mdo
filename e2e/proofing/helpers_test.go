package proofing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	binary     = "./cmd/mdo"
	darkTheme  = "trans-dark"
	lightTheme = "rainbow-light"
	settle     = 400 * time.Millisecond
)

func themed(id string) *theme.Theme { return theme.NewRegistry().GetOrDefault(id) }

func rgb(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

type session struct {
	files    map[string]string
	open     string
	config   string
	theme    string
	env      []string
	cols     int
	rows     int
	keyboard rig.Keyboard
	home     string
	dir      string
}

func (s session) start(t testing.TB) *rig.Term {
	t.Helper()
	dir := s.dir
	if dir == "" {
		dir = t.TempDir()
	}
	for name, content := range s.files {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	id := s.theme
	if id == "" {
		id = darkTheme
	}
	var args []string
	if s.open != "" {
		args = []string{s.open}
	}
	return harness.Start(t, harness.Launch{
		Cmd: binary, Dir: dir, Home: s.home, Args: args, Env: append([]string{"LC_ALL=en_US.UTF-8", "LANG=en_US.UTF-8"}, s.env...), Cols: s.cols, Rows: s.rows, Keyboard: s.keyboard,
		Config: "theme = \"" + id + "\"\n[ui]\n" + s.config,
	})
}

func find(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func marked(s *rig.Screen, anchor string, width int, style rig.UnderlineStyle, colour rig.Color) bool {
	x, y, ok := s.Find(anchor)
	if !ok {
		return false
	}
	shown := 0
	for i := 0; i < width; i++ {
		c := s.Cell(x+i, y)
		switch {
		case c.Underline == style && c.UnderlineColor == colour:
			shown++
		case style == rig.UnderlineDotted && c.Underline == rig.UnderlineCurly:
		default:
			return false
		}
	}
	return shown > 0 && s.Cell(x+width, y).Underline != style
}

func plain(s *rig.Screen, anchor string) bool {
	x, y, ok := s.Find(anchor)
	if !ok {
		return false
	}
	for i := range []rune(anchor) {
		if c := s.Cell(x+i, y); c.Underline == rig.UnderlineCurly || c.Underline == rig.UnderlineDotted {
			return false
		}
	}
	return true
}

func spellingColour(id string) rig.Color {
	return rgb(themed(id).Style(theme.DiagSpelling).UnderlineColor)
}

func grammarColour(id string) rig.Color {
	return rgb(themed(id).Style(theme.DiagGrammar).UnderlineColor)
}

func waitSquiggle(tm *rig.Term, anchor string, width int, themeID string) *rig.Screen {
	colour := spellingColour(themeID)
	return tm.WaitForFunc("curly spelling underline at "+anchor, func(s *rig.Screen) bool {
		return marked(s, anchor, width, rig.UnderlineCurly, colour)
	})
}

func waitGrammar(tm *rig.Term, anchor string, width int, themeID string) *rig.Screen {
	colour := grammarColour(themeID)
	return tm.WaitForFunc("dotted grammar underline at "+anchor, func(s *rig.Screen) bool {
		return marked(s, anchor, width, rig.UnderlineDotted, colour)
	})
}

func waitPlain(tm *rig.Term, anchor string) *rig.Screen {
	return tm.WaitForFunc("no squiggle under "+anchor, func(s *rig.Screen) bool { return plain(s, anchor) })
}

func statusLine(s *rig.Screen) string {
	_, rows := s.Size()
	return s.Line(rows - 1)
}

func waitStatus(tm *rig.Term, text string) *rig.Screen {
	return tm.WaitForFunc("status bar shows "+text, func(s *rig.Screen) bool {
		return strings.Contains(statusLine(s), text)
	})
}

func palette(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

func menu(t testing.TB, tm *rig.Term, title, item string) {
	t.Helper()
	bar := tm.Screen().Line(0)
	at := strings.Index(bar, " "+title+" ")
	if at < 0 {
		t.Fatalf("menu %q is not in the menu bar %q", title, bar)
	}
	tm.Click(len([]rune(bar[:at]))+2, 0)
	tm.WaitFor(item)
	tm.ClickText(item)
}

func waitFile(t testing.TB, tm *rig.Term, path, want string) {
	t.Helper()
	tm.WaitForFunc("file "+filepath.Base(path)+" to contain "+want, func(*rig.Screen) bool {
		data, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(data), want)
	})
}

func configFile(tm *rig.Term) string { return filepath.Join(tm.ConfigDir(), "config.toml") }

func save(t testing.TB, tm *rig.Term, name, want string) {
	t.Helper()
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(tm.Dir(), name), want)
}

func firstMenuRow(t testing.TB, s *rig.Screen, textX, row int) int {
	t.Helper()
	for y := row; y >= 0; y-- {
		if s.Cell(textX-2, y).Content == "╭" {
			return y + 1
		}
	}
	t.Fatalf("no menu box above row %d:\n%s", row, s.Text())
	return 0
}

func textAt(s *rig.Screen, x, y, width int) string {
	var b strings.Builder
	for i := 0; i < width; i++ {
		b.WriteString(s.Cell(x+i, y).Content)
	}
	return b.String()
}

func assertASCII(t testing.TB, s *rig.Screen, dialogTitle string) {
	t.Helper()
	_, top := find(t, s, dialogTitle)
	lines := s.Lines()
	for y := top + 1; y < len(lines) && !strings.Contains(lines[y], "╰"); y++ {
		for _, r := range strings.Trim(lines[y], " │") {
			if r > 0x7f && !strings.ContainsRune("·“”…│─▐", r) {
				t.Fatalf("non-ASCII glyph %q on row %d with ascii icons:\n%s", r, y, s.Text())
			}
		}
	}
}

func undotted(s *rig.Screen, anchor string) bool {
	x, y, ok := s.Find(anchor)
	if !ok {
		return false
	}
	for i := range []rune(anchor) {
		if s.Cell(x+i, y).Underline == rig.UnderlineDotted {
			return false
		}
	}
	return true
}

func waitUndotted(tm *rig.Term, anchor string) *rig.Screen {
	return tm.WaitForFunc("no grammar underline under "+anchor, func(s *rig.Screen) bool { return undotted(s, anchor) })
}

func waitChecking(tm *rig.Term) *rig.Screen { return waitStatus(tm, "Checking grammar · ") }
