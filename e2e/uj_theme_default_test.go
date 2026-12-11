package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestUJNewUsersStartOnGothicGirlz(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	tm := startFresh(t, home, sampleVault(t), func(l *launch) { l.args = []string{"Roadmap.md"} })
	tm.WaitFor("# Roadmap")
	rowContains(tm, statusRow(tm), "◐ Gothic gIrLz Dark")
	_, bg := themeColor("gothic-girlz-dark", theme.EditorBG)
	_, rainbow := themeColor("rainbow-dark", theme.EditorBG)
	if bg == rainbow {
		t.Fatal("the two themes share a background; the check below proves nothing")
	}
	tm.ExpectCellBg(90, 20, bg)
	quit(t, tm)
	if got := configOf(t, home)["theme"]; got != "gothic-girlz-dark" {
		t.Fatalf("a new config saved theme = %v", got)
	}
}

func TestUJExistingConfigsKeepTheirTheme(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, config, status, saved string
	}{
		{"chosen theme", "version = 2\ntheme = \"trans-light\"\n[ui]\nreduced_motion = true\n", "◐ Trans Light", "trans-light"},
		{"old default written out", "version = 2\ntheme = \"rainbow-dark\"\n[ui]\nreduced_motion = true\n", "◐ Rainbow Dark", "rainbow-dark"},
		{"no theme line", "version = 2\n[ui]\nreduced_motion = true\n[editor]\ntab_width = 2\n", "◐ Rainbow Dark", "rainbow-dark"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			home := freshHome(t)
			path := filepath.Join(home, ".config", "mdo", "config.toml")
			writeFile(t, path, c.config)
			tm := start(t, launch{home: home, config: c.config, args: []string{"Roadmap.md"}})
			tm.WaitFor("# Roadmap")
			rowContains(tm, statusRow(tm), c.status)
			_, bg := themeColor(c.saved, theme.EditorBG)
			tm.ExpectCellBg(90, 20, bg)
			tm.Press("f1")
			paletteOpen(tm)
			tm.Type("widen side bar")
			tm.WaitFor("Widen Side Bar")
			tm.Press("enter")
			paletteClosed(tm)
			waitFileContains(t, path, "[sidebar]")
			quit(t, tm)
			text := readFile(t, path)
			if got := configOf(t, home)["theme"]; got != c.saved {
				t.Fatalf("theme = %v, want %s:\n%s", got, c.saved, text)
			}
			if strings.Contains(text, `theme = "gothic-girlz`) {
				t.Fatalf("an existing config was moved to the new default:\n%s", text)
			}
			tm = start(t, launch{home: home, config: c.config})
			tm.WaitFor("Opened ")
			rowContains(tm, statusRow(tm), c.status)
			quit(t, tm)
		})
	}
}

func TestUJSetupGuideThemeStepsPreviewAndEscRestores(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	config := "theme = \"trans-dark\"\n"
	path := filepath.Join(home, ".config", "mdo", "config.toml")
	writeFile(t, path, config)
	tm := start(t, launch{home: home, config: config})
	tm.WaitFor("Opened ")
	rowContains(tm, statusRow(tm), "◐ Trans Dark")
	_, transBg := themeColor("trans-dark", theme.EditorBG)

	openSetupGuide(tm)
	s := tm.WaitFor("◂ Pride (13) ▸")
	for _, want := range []string{"◂ Dark ▸", "◂ Trans Dark ▸"} {
		if !strings.Contains(s.Text(), want) {
			t.Fatalf("the guide does not start from the current theme (%q):\n%s", want, s.Text())
		}
	}
	tm.Press("down", "right")
	tm.WaitFor("◂ Light ▸")
	tm.WaitFor("◂ Trans Light ▸")
	rowContains(tm, statusRow(tm), "◐ Trans Light")
	tm.Press("down", "right")
	s = tm.WaitFor("◂ Classic (")
	tm.Press("down")
	s = tm.WaitFor("› Theme  ")
	for _, dark := range []string{"Midnight", "High Contrast", "Dark ▸"} {
		if strings.Contains(s.Text(), "◂ "+dark) {
			t.Fatalf("a dark theme is offered after choosing Light:\n%s", s.Text())
		}
	}
	for range 4 {
		tm.Press("right")
		s = tm.WaitStable(100 * time.Millisecond)
		_, y, _ := s.Find("› Theme  ")
		if strings.Contains(s.Line(y), "Midnight") || strings.Contains(s.Line(y), " Dark ▸") {
			t.Fatalf("a dark theme is offered in Light:\n%s", s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("─ Setup Guide ")
	rowContains(tm, statusRow(tm), "◐ Trans Dark")
	_, rows := tm.Screen().Size()
	tm.ExpectCellBg(60, rows/2, transBg)
	quit(t, tm)
	if got := configOf(t, home)["theme"]; got != "trans-dark" {
		t.Fatalf("Esc saved the previewed theme %v", got)
	}
}

func TestUJSetupGuideFinishSavesTheChosenTheme(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	config := "theme = \"trans-dark\"\n"
	writeFile(t, filepath.Join(home, ".config", "mdo", "config.toml"), config)
	tm := start(t, launch{home: home, config: config})
	tm.WaitFor("Opened ")
	openSetupGuide(tm)
	tm.WaitFor("◂ Pride (13) ▸")
	tm.Press("down", "down", "left")
	tm.WaitFor("◂ Core (12) ▸")
	tm.Press("down")
	tm.WaitFor("› Theme  ")
	tm.Press("right")
	s := tm.WaitForFunc("a Core theme other than the first", func(s *rig.Screen) bool {
		_, y, ok := s.Find("› Theme  ")
		return ok && strings.Contains(s.Line(y), "◂ ") && !strings.Contains(s.Line(y), "Cyberpunk")
	})
	_, y, _ := s.Find("› Theme  ")
	line := s.Line(y)
	name := strings.TrimSpace(line[strings.Index(line, "◂ ")+len("◂ ") : strings.Index(line, " ▸")])
	picked := themeNamed(t, name)
	if !picked.Dark || picked.Collection != theme.CollectionCore {
		t.Fatalf("picked %s (%s, dark %v)", picked.ID, picked.Collection, picked.Dark)
	}
	rowContains(tm, statusRow(tm), "◐ "+name)
	tm.Press("end", "enter")
	tm.WaitGone("─ Setup Guide ")
	rowContains(tm, statusRow(tm), "◐ "+name)
	quit(t, tm)
	if got := configOf(t, home)["theme"]; got != picked.ID {
		t.Fatalf("theme = %v, want %s", got, picked.ID)
	}
}

func openSetupGuide(tm *rig.Term) {
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("setup guide")
	tm.WaitFor("Setup Guide…")
	tm.Press("enter")
	tm.WaitFor("─ Setup Guide ")
}

func themeNamed(t *testing.T, name string) *theme.Theme {
	t.Helper()
	for _, th := range theme.NewRegistry().List() {
		if th.Name == name {
			return th
		}
	}
	t.Fatalf("no theme is called %q", name)
	return nil
}

func TestUJAISetupIsInTheToolsMenuAndThePalette(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}})
	tm.WaitFor("Roadmap")
	tm.Press("f10")
	tm.WaitFor("Quit")
	tm.ClickText("Tools")
	s := tm.WaitFor("AI Setup…")
	for _, kept := range []string{"Check Grammar", "Grammar Checking"} {
		if !strings.Contains(s.Text(), kept) {
			t.Fatalf("the Tools menu lost %q:\n%s", kept, s.Text())
		}
	}
	if strings.Count(s.Text(), "AI Setup…") != 1 || strings.Contains(s.Text(), "Set Up AI") {
		t.Fatalf("the Tools menu must have one AI Setup… entry:\n%s", s.Text())
	}
	tm.ClickText("AI Setup…")
	tm.WaitFor("Writing help (AI)")
	tm.WaitFor("Where should writing help run?")
	tm.Press("esc")
	tm.WaitGone("Writing help (AI)")

	for _, typed := range []string{"ollama", "lm studio", "local model", "writing help", "llm"} {
		tm.Press("f1")
		paletteOpen(tm)
		tm.Type(typed)
		tm.WaitFor("AI Setup…")
		tm.Press("esc")
		paletteClosed(tm)
	}
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("ai setup")
	tm.WaitFor("AI Setup…")
	tm.Press("enter")
	tm.WaitFor("Where should writing help run?")
	tm.Press("esc")
	tm.WaitGone("Writing help (AI)")

	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("check grammar")
	tm.WaitFor("Check Grammar")
	tm.Press("enter")
	tm.WaitFor("Where should writing help run?")
	tm.Press("esc")
	tm.WaitGone("Writing help (AI)")
	quit(t, tm)
}
