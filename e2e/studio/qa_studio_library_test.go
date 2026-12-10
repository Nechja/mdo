package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const qaStudioKidTheme = "id = \"kid\"\nname = \"Kid\"\nbase = \"ember\"\n"

func qaStudioGone(path string) bool {
	_, err := os.Stat(path)
	return os.IsNotExist(err)
}

func qaStudioWaitGone(tm *rig.Term, path string) {
	tm.WaitForFunc(filepath.Base(path)+" to be removed", func(*rig.Screen) bool { return qaStudioGone(path) })
}

func TestQAStudioRenameMovesFileDependantsAndSetting(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{"ember.toml": emberTheme, "kid.toml": qaStudioKidTheme})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home, Config: "theme = \"ember\"\n" + reducedMotion})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.WaitFor("Preview: Ember")

	tm.Press("r")
	tm.WaitFor("Its file ember.toml is renamed too.")
	tm.Press("ctrl+a")
	tm.Type("Rainbow Dark")
	tm.Press("enter")
	tm.WaitFor("A theme with the id rainbow-dark already exists")
	tm.Press("ctrl+a")
	tm.Type("?!")
	tm.Press("enter")
	tm.WaitFor("Use at least one letter or digit")
	tm.Press("ctrl+a")
	tm.Type("Kid")
	tm.Press("enter")
	tm.WaitFor("A theme with the id kid already exists")
	tm.Press("ctrl+a")
	tm.Type("EMBER!")
	tm.Press("enter")
	tm.WaitFor("Preview: EMBER!")
	waitFile(tm, themeFile(tm, "ember"), `name = "EMBER!"`)

	tm.Press("r")
	tm.WaitFor("Its file ember.toml is renamed too.")
	tm.Press("ctrl+a")
	tm.Type("Glow Up")
	tm.Press("enter")
	tm.WaitFor("Preview: Glow Up")
	tm.WaitFor("Renamed to Glow Up (glow-up.toml)")
	waitFile(tm, themeFile(tm, "glow-up"), `name = "Glow Up"`)
	qaStudioWaitGone(tm, themeFile(tm, "ember"))
	waitFile(tm, themeFile(tm, "kid"), `base = "glow-up"`)
	waitConfig(tm, `theme = "glow-up"`)
	waitLeft(tm, "✓ Glow Up")
	if file := harness.ReadFile(t, themeFile(tm, "glow-up")); !strings.Contains(file, `id = "glow-up"`) || !strings.Contains(file, `"#ff5500"`) {
		t.Fatalf("the renamed file lost content:\n%s", file)
	}
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	harness.Quit(t, tm)

	again := start(t, harness.Launch{Args: []string{"README.md"}, Home: home, Cols: wideEnoughForThemeName})
	again.WaitFor(headingText)
	again.WaitFor("Glow Up")
	again.ExpectNoText("Theme problems")
	openStudio(again)
	again.WaitFor("Preview: Glow Up")
	again.Press("end")
	again.WaitFor("Preview: Kid")
	again.Press("esc")
	again.WaitGone("Preview: ")
	harness.Quit(t, again.With(t))
}

func TestQAStudioF9OffersToCreateTheMissingCounterpart(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{
		"solo.toml": "id = \"solo\"\nname = \"Solo\"\nbase = \"midnight\"\nstripes = [\"#33cc99\", \"#ffffff\"]\n\n[roles.\"md.h1\"]\nfg = \"#ff0000\"\nitalic = true\n",
	})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home, Cols: wideEnoughForThemeName, Config: "theme = \"solo\"\n" + reducedMotion})
	tm.WaitFor(headingText)
	tm.Press("f9")
	tm.WaitFor("Solo has no light counterpart.")
	tm.WaitFor("Create Solo Light from the same stripes?")
	tm.Press("esc")
	tm.WaitGone("Solo has no light counterpart.")
	if !qaStudioGone(themeFile(tm, "solo-light")) {
		t.Fatal("cancelling still created the counterpart")
	}

	tm.Press("f9")
	tm.WaitFor("Create Light Counterpart")
	tm.Press("enter")
	tm.WaitFor("Created the theme Solo Light")
	waitConfig(tm, `theme = "solo-light"`)
	file := harness.ReadFile(t, themeFile(tm, "solo-light"))
	for _, want := range []string{`name = "Solo Light"`, `base = "midnight"`, "dark = false", `stripes = ["#33cc99", "#ffffff"]`, "italic = true"} {
		if !strings.Contains(file, want) {
			t.Fatalf("the counterpart lacks %s:\n%s", want, file)
		}
	}
	if strings.Contains(file, "#ff0000") || qa2RoleColour.FindStringSubmatch(file) == nil {
		t.Fatalf("a dark-theme colour override must be carried to the light counterpart re-fitted, not verbatim or dropped:\n%s", file)
	}
	light := resolveTheme(t, theme.Definition{ID: "solo-light", Base: "midnight", Dark: boolPtr(false), Stripes: []string{"#33cc99", "#ffffff"}})
	cols, _ := tm.Screen().Size()
	tm.ExpectCellBg(cols-1, 0, rigColor(light.Style(theme.StatusBar).BG))

	tm.Press("f9")
	tm.WaitFor("for this session only")
	tm.Press("alt+shift+a")
	waitConfig(tm, `theme = "solo"`)
	tm.Press("f9")
	tm.WaitFor("for this session only")
	tm.Press("alt+shift+a")
	waitConfig(tm, `theme = "solo-light"`)
	tm.ExpectNoText("has no dark counterpart")
	harness.Quit(t, tm)
}

func TestQAStudioTwinButtonCreatesACounterpartInTheLibrary(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.WaitFor("Preview: Rainbow Dark")
	if leftPane(tm.Screen()).Contains("twin") {
		t.Fatal("a theme that already has a counterpart offers to create one")
	}
	tm.Press("end", "up", "up", "up", "up")
	tm.WaitFor("Preview: Midnight")
	clickLeft(t, tm, "Light twin")
	tm.WaitFor("Create Midnight Light from the same stripes?")
	tm.Press("enter")
	tm.WaitFor("Preview: Midnight Light")
	waitFile(tm, themeFile(tm, "midnight-light"), `base = "midnight"`)
	tm.WaitForFunc("no twin offered for a paired theme", func(s *rig.Screen) bool { return !leftPane(s).Contains("twin") })
	if cfg := configFile(t, tm); strings.Contains(cfg, "midnight-light") {
		t.Fatalf("creating a twin in the library applied it:\n%s", cfg)
	}
	tm.Press("enter")
	waitConfig(tm, `theme = "midnight-light"`)
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	tm.Press("f9")
	tm.WaitFor("for this session only")
	tm.Press("alt+shift+a")
	waitConfig(tm, `theme = "midnight"`)
	harness.Quit(t, tm)
}

func TestQAStudioImportListsEveryProblem(t *testing.T) {
	t.Parallel()
	vault := vaultWith(t, map[string]string{
		"roles.toml": "id = \"rolesy\"\nbase = \"midnight\"\n[roles.\"md.h7\"]\nfg = \"#ff0000\"\n[roles.\"nonsense\"]\nfg = \"#ff0000\"\n[roles.\"md.h1\"]\nfg = \"red\"\n",
	})
	tm := start(t, harness.Launch{Dir: vault, Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("i")
	tm.WaitFor("Path of a theme .toml file")
	tm.Type("roles.toml")
	tm.Press("enter")
	tm.WaitFor("Cannot Import rolesy")
	for _, want := range []string{"The file has 3 problems; nothing was imported.", `invalid color "red"`, `unknown role "md.h7" (did you mean "md.h1"?)`, `unknown role "nonsense"`} {
		tm.ExpectText(want)
	}
	tm.Press("esc")
	tm.WaitGone("Cannot Import rolesy")
	if !qaStudioGone(themeFile(tm, "rolesy")) {
		t.Fatal("a rejected import left rolesy.toml behind")
	}
	tm.ExpectText("Preview: Rainbow Dark")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	harness.Quit(t, tm)
}

func TestQAStudioExportedTomlRoundTripsByteForByte(t *testing.T) {
	t.Parallel()
	original := "id = \"ember\"\nname = \"Ember\"\nbase = \"midnight\"\ndark = true\nstripes = [\"#ff5500\", \"#ffaa00\"]\ntint = \"#221100\"\n\n[roles]\n  [roles.\"md.h1\"]\n    fg = \"#ffcc00\"\n    underline = \"double\"\n    bold = false\n"
	vault := vaultWith(t, nil)
	tm := start(t, harness.Launch{Dir: vault, Args: []string{"README.md"}, Home: userThemeHome(t, map[string]string{"ember.toml": original})})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("end")
	tm.WaitFor("Preview: Ember")
	tm.Press("x")
	tm.WaitFor("Export: Ember")
	tm.Press("c")
	tm.WaitFor("Copied to the clipboard")
	copied := tm.WaitForFunc("the copy", func(s *rig.Screen) bool { return len(s.Clipboard) >= 1 })
	first := copied.Clipboard[len(copied.Clipboard)-1].Text
	if first != original {
		t.Fatalf("the export differs from the stored file:\n%q\nwant\n%q", first, original)
	}
	tm.Press("esc")
	tm.WaitGone("Export: Ember")

	harness.WriteFile(t, filepath.Join(vault, "copy.toml"), first)
	tm.Press("i")
	tm.WaitFor("Path of a theme .toml file")
	tm.Type("copy.toml")
	tm.Press("enter")
	tm.WaitFor("Replace Theme")
	tm.Press("left", "enter")
	tm.WaitFor("Imported the theme Ember")
	if file := harness.ReadFile(t, themeFile(tm, "ember")); file != original {
		t.Fatalf("the import rewrote the file:\n%q", file)
	}
	tm.Press("x")
	tm.WaitFor("Export: Ember")
	tm.Press("c")
	tm.WaitForFunc("a second copy", func(s *rig.Screen) bool { return len(s.Clipboard) >= 2 })
	if second := tm.Screen().Clipboard[len(tm.Screen().Clipboard)-1].Text; second != original {
		t.Fatalf("the second export drifted:\n%q", second)
	}
	tm.Press("esc")
	tm.WaitGone("Export: Ember")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	harness.Quit(t, tm)
}
