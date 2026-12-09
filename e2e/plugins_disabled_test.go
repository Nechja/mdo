package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

var optionalPlugins = []struct {
	id      string
	command string
}{
	{"wordcount", "Document Statistics"},
	{"find", "Find Next"},
	{"mdedit", "Toggle Task Checkbox"},
	{"outline", "Go to Heading"},
	{"links", "Show Local Graph"},
	{"spell", "Manage Dictionary"},
	{"grammar", "Check Grammar on Save"},
	{"mathlines", "New Spreadsheet"},
	{"deck", "Present from First Slide"},
	{"pixels", "Insert Drawing"},
	{"themestudio", "Random Pride Theme"},
	{"settingsui", "Preferences"},
	{"export", "Export as Plain Text"},
}

const menuCorner = "╭"

func disabledConfig(ids ...string) string {
	var b strings.Builder
	for _, id := range ids {
		b.WriteString("\n[plugins." + id + "]\nenabled = false\n")
	}
	return b.String()
}

func menuTitles(s *rig.Screen) []string {
	var titles []string
	for _, field := range strings.Fields(s.Line(0)) {
		if field != "MDO" && strings.Trim(field, "▌") != "" {
			titles = append(titles, field)
		}
	}
	return titles
}

func paletteQuery(tm *rig.Term, query string) *rig.Screen {
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type(query)
	return tm.WaitForFunc("the palette to filter by "+query, func(s *rig.Screen) bool {
		x, y, typed := s.Find(query)
		return typed && strings.Contains(s.Line(y-1), "Command Palette") && x > 0
	})
}

func expectHealthyWithout(t *testing.T, disabled []string, absent []string, present []string) {
	t.Helper()
	tm := start(t, launch{args: []string{"README.md"}, config: disabledConfig(disabled...)})
	s := tm.WaitFor("# Markdown Office sample vault")
	tm.WaitFor("Ln 1, Col 1")
	for _, bad := range []string{"crashed", "Unknown command", "panic", "Could not", "failed"} {
		if s.Contains(bad) {
			t.Fatalf("startup shows %q:\n%s", bad, s.Text())
		}
	}

	tm.ClickText("Roadmap.md")
	tm.WaitFor("Roadmap.md ×")
	path := filepath.Join(tm.Dir(), "Roadmap.md")
	original := readFile(t, path)
	tm.Press("ctrl+end")
	tm.Type("Zebra (crossing) - [x] *done*")
	tm.WaitFor("Zebra (crossing) - [x] *done*")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Roadmap.md")
	if got, want := readFile(t, path), original+"Zebra (crossing) - [x] *done*\n"; got != want {
		t.Fatalf("saved bytes:\n%q\nwant\n%q", got, want)
	}

	for _, title := range menuTitles(tm.Screen()) {
		x := strings.Index(tm.Screen().Line(0), " "+title+" ")
		if x < 0 {
			t.Fatalf("menu %q is not in the menu bar %q", title, tm.Screen().Line(0))
		}
		tm.Click(len([]rune(tm.Screen().Line(0)[:x]))+2, 0)
		tm.WaitFor(menuCorner)
		tm.Press("esc")
		tm.WaitGone(menuCorner)
	}

	x, y, _ := tm.Screen().Find("Zebra")
	tm.RightClick(x+1, y)
	tm.WaitFor(menuCorner)
	tm.Press("esc")
	tm.WaitGone(menuCorner)

	for _, title := range present {
		if s := paletteQuery(tm, title); s.Contains("No matching commands") {
			t.Fatalf("the palette lost %q:\n%s", title, s.Text())
		}
		tm.Press("esc")
		tm.WaitGone("─ Command Palette ─")
	}
	for _, title := range absent {
		if s := paletteQuery(tm, title); !s.Contains("No matching commands") {
			t.Fatalf("the palette still offers %q of a disabled plugin:\n%s", title, s.Text())
		}
		tm.Press("esc")
		tm.WaitGone("─ Command Palette ─")
	}

	quit(t, tm)
	if log, err := os.ReadFile(filepath.Join(tm.ConfigDir(), "mdo.log")); err == nil && strings.Contains(string(log), "panicked") {
		t.Fatalf("a plugin panicked:\n%s", log)
	}
}

func TestEveryOptionalPluginCanBeDisabled(t *testing.T) {
	t.Parallel()
	var everyID, everyCommand []string
	for _, p := range optionalPlugins {
		everyID = append(everyID, p.id)
		everyCommand = append(everyCommand, p.command)
	}
	for i, p := range optionalPlugins {
		t.Run(p.id, func(t *testing.T) {
			t.Parallel()
			neighbour := optionalPlugins[(i+1)%len(optionalPlugins)].command
			expectHealthyWithout(t, []string{p.id}, []string{p.command}, []string{"Save All", neighbour})
		})
	}
	t.Run("CoreOnly", func(t *testing.T) {
		t.Parallel()
		expectHealthyWithout(t, everyID, everyCommand, []string{"Save All"})
	})
	t.Run("OnlyWordCount", func(t *testing.T) {
		t.Parallel()
		expectHealthyWithout(t, everyID[1:], everyCommand[1:], []string{"Save All", optionalPlugins[0].command})
	})
}
