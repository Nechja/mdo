package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	mdo "mdoffice/cmd/mdo/launch"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func runToExit(t *testing.T, l launch, wantText string, wantCode int) *rig.Term {
	t.Helper()
	tm := start(t, l)
	tm.WaitFor(wantText)
	if code := tm.WaitExit(); code != wantCode {
		t.Fatalf("exit code %d, want %d", code, wantCode)
	}
	if tm.Screen().AltScreen {
		t.Fatalf("a print-and-exit flag entered the alternate screen")
	}
	return tm
}

func TestCLIVersion(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--version", "-v"} {
		tm := runToExit(t, launch{args: []string{flag}}, "mdo "+mdo.Version, 0)
		if out := strings.TrimSpace(tm.Output()); out != "mdo "+mdo.Version {
			t.Fatalf("%s printed %q", flag, out)
		}
	}
}

func TestCLIHelp(t *testing.T) {
	t.Parallel()
	tm := runToExit(t, launch{args: []string{"--help"}}, "Usage:", 0)
	for _, want := range []string{"mdo [options] [path…] [+LINE[:COL]]", "--theme NAME", "--config-dir DIR", "--list-themes", "--version"} {
		if !strings.Contains(tm.Output(), want) {
			t.Fatalf("help lacks %q:\n%s", want, tm.Output())
		}
	}
}

func TestCLIListThemes(t *testing.T) {
	t.Parallel()
	tm := runToExit(t, launch{args: []string{"--list-themes"}}, "paper", 0)
	ids := map[string]bool{}
	for _, line := range strings.Split(tm.Output(), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && (fields[1] == "dark" || fields[1] == "light") {
			ids[fields[0]] = true
		}
	}
	if len(ids) < 29 || !ids["rainbow-dark"] || !ids["rainbow-light"] {
		t.Fatalf("want at least 29 themes including rainbow-dark, got %d:\n%s", len(ids), tm.Output())
	}
	for _, registered := range theme.NewRegistry().List() {
		if !ids[registered.ID] {
			t.Fatalf("--list-themes omits %s", registered.ID)
		}
	}
}

func TestCLIPrintAndExitFlagsWriteNothing(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"--version", "--help", "--list-themes"} {
		tm := start(t, launch{args: []string{flag}, motion: true, empty: true})
		if code := tm.WaitExit(); code != 0 {
			t.Fatalf("%s: exit code %d", flag, code)
		}
		if entries, _ := os.ReadDir(tm.ConfigDir()); len(entries) != 0 {
			t.Fatalf("%s wrote into the config dir: %v", flag, entries)
		}
		if entries, _ := os.ReadDir(tm.Dir()); len(entries) != 0 {
			t.Fatalf("%s wrote into the working directory: %v", flag, entries)
		}
	}
}

func TestCLIThemeFlagStartsWithThatTheme(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--theme", "trans-light", "Roadmap.md"}, {"Roadmap.md", "--theme=Trans-Light"}} {
		tm := start(t, launch{args: args})
		tm.WaitFor("# Roadmap")
		rowContains(tm, statusRow(tm), "Trans Light")
		_, editorBg := themeColor("trans-light", theme.EditorBG)
		_, defaultBg := themeColor("rainbow-dark", theme.EditorBG)
		if editorBg == defaultBg {
			t.Fatalf("the two themes share an editor background; pick another theme for this test")
		}
		tm.ExpectCellBg(90, 20, editorBg)
		heading, _ := themeColor("trans-light", theme.MDHeading1)
		s := tm.Screen()
		hx, hy, _ := s.Find("# Roadmap")
		tm.ExpectCellFg(hx+2, hy, heading)
		quit(t, tm)
		config := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))
		if strings.Contains(config, "trans-light") {
			t.Fatalf("--theme must not be persisted as the configured theme:\n%s", config)
		}
	}
}

func TestCLIUnknownThemeExitsTwo(t *testing.T) {
	t.Parallel()
	tm := runToExit(t, launch{args: []string{"--theme", "no-such-theme"}}, "unknown theme", 2)
	if !strings.Contains(tm.Output(), `"no-such-theme"`) || !strings.Contains(tm.Output(), "--list-themes") {
		t.Fatalf("unhelpful message: %q", tm.Output())
	}
}

func TestCLIUnknownFlagExitsTwo(t *testing.T) {
	t.Parallel()
	tm := runToExit(t, launch{args: []string{"--frobnicate"}}, "unknown option --frobnicate", 2)
	if !strings.Contains(tm.Output(), "Usage:") {
		t.Fatalf("usage is not shown after a bad flag: %q", tm.Output())
	}
	runToExit(t, launch{args: []string{"--theme"}}, "--theme needs a value", 2)
	runToExit(t, launch{args: []string{"+x", "README.md"}}, "+x is not +LINE or +LINE:COL", 2)
}

func TestCLIFolderArgumentBecomesTheVault(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"projects/"}})
	tm.WaitFor("Start")
	expectTabs(tm, "Welcome")
	expectTree(tm, " ▪ Budget.md", " ▪ Slides.md")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("road")
	tm.WaitFor("No matching files")
	tm.Press("esc")
	quit(t, tm)
}

func TestCLIFolderAndFileArguments(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{".", "projects/Slides.md:3:3"}})
	tm.WaitFor("A first slide")
	expectTabs(tm, "Slides.md")
	rowContains(tm, statusRow(tm), "projects/Slides.md")
	rowContains(tm, statusRow(tm), "Ln 3, Col 3")
	treeRowOf(t, tm, "README.md")
	quit(t, tm)
}

func TestCLIOpensAtLineAndColumn(t *testing.T) {
	t.Parallel()
	cases := []struct {
		args   []string
		status string
		column int
	}{
		{[]string{"README.md:12:4"}, "Ln 12, Col 4", 4},
		{[]string{"+12:4", "README.md"}, "Ln 12, Col 4", 4},
		{[]string{"+12", "README.md"}, "Ln 12, Col 1", 1},
		{[]string{"README.md", "+12:4"}, "Ln 12, Col 4", 4},
		{[]string{"README.md:12"}, "Ln 12, Col 1", 1},
	}
	for _, c := range cases {
		tm := start(t, launch{args: c.args})
		tm.WaitFor("Markdown Office sample vault")
		s := rowContains(tm, statusRow(tm), c.status)
		x, y, found := s.Find("and one with an alias")
		if !found {
			t.Fatalf("%v: line 12 is not on screen:\n%s", c.args, s.Text())
		}
		tm.ExpectCursorAt(x+c.column-1, y)
		quit(t, tm)
	}
}

func TestCLIPositionBeyondTheFileIsClamped(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md:999:999"}})
	tm.WaitFor("# Roadmap")
	rowContains(tm, statusRow(tm), "Ln 11, Col 1")
	quit(t, tm)
}

func TestCLIPositionPutsFarLineOnScreen(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"+300:7", "Long.md"}})
	s := tm.WaitFor("Line 268: the quick")
	rowContains(tm, statusRow(tm), "Ln 300, Col 7")
	x, y, _ := s.Find("Line 268: the quick")
	tm.ExpectCursorAt(x+6, y)
	quit(t, tm)
}

func TestCLIConfigDirFlag(t *testing.T) {
	t.Parallel()
	custom := filepath.Join(t.TempDir(), "custom-config")
	tm := start(t, launch{args: []string{"--config-dir", custom, "Roadmap.md"}})
	tm.WaitFor("# Roadmap")
	tm.ExpectText("README.md")
	untouched := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))
	tm.Press("ctrl+\\")
	tm.WaitGone("README.md")
	quit(t, tm)
	if config := readFile(t, filepath.Join(custom, "config.toml")); !strings.Contains(config, "visible = false") {
		t.Fatalf("settings were not written to --config-dir:\n%s", config)
	}
	if _, err := os.Stat(filepath.Join(custom, "session.toml")); err != nil {
		t.Fatalf("session was not written to --config-dir: %v", err)
	}
	expectFile(t, filepath.Join(tm.ConfigDir(), "config.toml"), untouched)
	entries, _ := os.ReadDir(tm.ConfigDir())
	if len(entries) != 1 {
		t.Fatalf("the default config dir was written to despite --config-dir: %v", entries)
	}

	tm = start(t, launch{args: []string{"--config-dir=" + custom, "Roadmap.md"}})
	tm.WaitFor("# Roadmap")
	tm.ExpectNoText("README.md")
	quit(t, tm)
}

func TestCLIConfigDirFromEnvironment(t *testing.T) {
	t.Parallel()
	custom := filepath.Join(t.TempDir(), "env-config")
	writeFile(t, filepath.Join(custom, "config.toml"), "theme = \"paper\"\n[ui]\nreduced_motion = true\n")
	tm := start(t, launch{args: []string{"Roadmap.md"}, env: []string{"MDO_CONFIG_DIR=" + custom}})
	tm.WaitFor("# Roadmap")
	rowContains(tm, statusRow(tm), "Paper")
	_, paper := themeColor("paper", theme.EditorBG)
	tm.ExpectCellBg(90, 20, paper)
	quit(t, tm)
	if _, err := os.Stat(filepath.Join(custom, "session.toml")); err != nil {
		t.Fatalf("session was not written to MDO_CONFIG_DIR: %v", err)
	}
}

func TestCLIMissingFileArgumentOpensEmptyBufferForThatPath(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"ghost.md"}})
	expectTabs(tm, "ghost.md")
	rowContains(tm, statusRow(tm), "Ln 1, Col 1")
	target := filepath.Join(tm.Dir(), "ghost.md")
	expectNoFile(t, target)
	tm.Type("boo")
	rowContains(tm, tabRow, "ghost.md "+dirtyGlyph)
	tm.Press("ctrl+s")
	tm.ExpectText("Saved ghost.md")
	expectFile(t, target, "boo\n")
	treeRowOf(t, tm, "ghost.md")
	quit(t, tm)
}

func TestCLIFirstRunWritesDocumentedDefaultConfig(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{motion: true})
	tm.WaitFor("Welcome to MDO")
	tm.Press("esc")
	tm.WaitGone("Welcome to MDO")
	tm.WaitFor("Start")
	config := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))
	for _, want := range []string{`theme = "gothic-girlz-dark"`, "[ui]", "icons", "[editor]", "[sidebar]", "[autosave]", "nerd", "unicode", "ascii"} {
		if !strings.Contains(config, want) {
			t.Fatalf("default config lacks %q:\n%s", want, config)
		}
	}
	tm.ExpectNoText("config.toml")
	quit(t, tm)
	expectFile(t, filepath.Join(tm.ConfigDir(), "config.toml"), config)
	tm = start(t, launch{motion: true, home: tm.Home(), dir: tm.Dir()})
	tm.WaitFor("Start")
	rowContains(tm, statusRow(tm), "Gothic gIrLz Dark")
	quit(t, tm)
}

func TestCLIDoubleDashTreatsTheRestAsPaths(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"-dash.md": "dashing\n"})
	tm := start(t, launch{dir: dir, args: []string{"--", "-dash.md"}})
	tm.WaitFor("dashing")
	expectTabs(tm, "-dash.md")
	quit(t, tm)
}

func TestCLIVaultArgumentThatIsNotAFolderFails(t *testing.T) {
	t.Parallel()
	tm := runToExit(t, launch{args: []string{"no/such/folder/file.md"}}, "is not a folder", 1)
	expectNoFile(t, filepath.Join(tm.Dir(), "no"))
}

func TestCLIFileInSubfolderKeepsTheStartingFolder(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"projects/Budget.md"}})
	tm.WaitFor("# Budget")
	tm.WaitFor("▸ journal")
	rowContains(tm, statusRow(tm), "projects/Budget.md")
	quit(t, tm)
}
