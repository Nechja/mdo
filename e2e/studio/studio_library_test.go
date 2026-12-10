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

func userThemeHome(t testing.TB, files map[string]string) string {
	t.Helper()
	home := t.TempDir()
	for name, content := range files {
		harness.WriteFile(t, filepath.Join(home, ".config", "mdo", "themes", name), content)
	}
	return home
}

func clipboardHas(s *rig.Screen, want string) bool {
	return len(s.Clipboard) > 0 && strings.Contains(s.Clipboard[len(s.Clipboard)-1].Text, want)
}

const emberTheme = "id = \"ember\"\nname = \"Ember\"\nbase = \"midnight\"\nstripes = [\"#ff5500\", \"#ffaa00\"]\n"

func TestStudioBuiltinsAreReadOnly(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: userThemeHome(t, map[string]string{"ember.toml": emberTheme})})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.WaitFor("D duplicate to edit")
	for _, label := range []string{"E edit", "Rename", "Delete"} {
		if leftPane(tm.Screen()).Contains(label) {
			t.Fatalf("a built-in theme offers %s", label)
		}
	}
	tm.Press("e", "r", "delete")
	tm.Press("down")
	tm.WaitFor("Preview: Progress Pride Dark")
	tm.ExpectNoText("Rename Rainbow Dark")
	tm.ExpectNoText("Delete Theme")
	tm.ExpectNoText("Stripes")

	tm.Press("end")
	tm.WaitFor("Preview: Ember")
	tm.WaitFor("E edit")
	for _, label := range []string{"Rename", "Delete"} {
		waitLeft(tm, label)
	}
	tm.Press("e")
	waitStripes(tm, "#FF5500", "#FFAA00")
	tm.Press("esc")
	tm.WaitFor("R rename")
	clickLast(t, tm, " Edit ")
	waitStripes(tm, "#FF5500", "#FFAA00")
	tm.Press("esc", "esc")
	harness.Quit(t, tm)
}

func TestStudioDuplicateRenameAndExport(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("down", "down")
	tm.WaitFor("Preview: Trans Dark")

	tm.Press("x")
	tm.WaitFor("Export: Trans Dark")
	tm.WaitFor(`id = "trans-dark-copy"`)
	tm.ExpectText(`base = "trans-dark"`)
	tm.SnapshotPNG("export")
	tm.Press("c")
	tm.WaitFor("Copied to the clipboard")
	tm.WaitForFunc("the TOML on the clipboard", func(s *rig.Screen) bool {
		return clipboardHas(s, `id = "trans-dark-copy"`) && clipboardHas(s, `stripes = ["#5bcefa"`)
	})
	tm.Press("esc")
	tm.WaitGone("Export: Trans Dark")
	clickLeft(t, tm, "Export")
	tm.WaitFor("Export: Trans Dark")
	clickLast(t, tm, " Copy ")
	tm.WaitFor("Copied to the clipboard")
	clickLast(t, tm, " Close ")
	tm.WaitGone("Export: Trans Dark")

	tm.Press("d")
	tm.WaitFor("Name the copy.")
	tm.Press("ctrl+a")
	tm.Type("Rainbow Dark")
	tm.Press("enter")
	tm.WaitFor("already exists")
	tm.Press("esc")
	tm.WaitGone("Name the copy.")
	clickLeft(t, tm, "Duplicate")
	tm.WaitFor("Name the copy.")
	tm.Press("enter")
	tm.WaitFor("Preview: Trans Dark Copy")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved the theme Trans Dark Copy")
	file := harness.ReadFile(t, themeFile(tm, "trans-dark-copy"))
	if !strings.Contains(file, `base = "trans-dark"`) || !strings.Contains(file, `name = "Trans Dark Copy"`) {
		t.Fatalf("unexpected duplicate:\n%s", file)
	}
	tm.Press("esc")
	tm.WaitFor("R rename")

	tm.Press("r")
	tm.WaitFor("Its file trans-dark-copy.toml is renamed too.")
	tm.Press("esc")
	tm.WaitGone("is renamed too.")
	clickLeft(t, tm, "Rename")
	tm.WaitFor("Its file trans-dark-copy.toml is renamed too.")
	tm.Press("ctrl+a")
	tm.Type("Sky")
	tm.Press("enter")
	tm.WaitFor("Preview: Sky")
	waitFile(tm, themeFile(tm, "sky"), `name = "Sky"`)

	tm.Press("x")
	tm.WaitFor("Export: Sky")
	tm.ExpectText("Stored at")
	tm.Press("enter")
	tm.WaitFor("Copied to the clipboard")
	tm.WaitForFunc("the renamed TOML on the clipboard", func(s *rig.Screen) bool { return clipboardHas(s, `name = "Sky"`) })
	tm.Press("right", "enter")
	tm.WaitGone("Export: Sky")
	tm.Press("esc")
	harness.Quit(t, tm)
}

func TestStudioImportsThemes(t *testing.T) {
	t.Parallel()
	vault := vaultWith(t, map[string]string{
		"README.md":    "# Imports\n",
		"good.toml":    "id = \"harbor\"\nname = \"Harbor\"\nbase = \"paper\"\nstripes = [\"#0055aa\", \"#ffffff\"]\n",
		"second.toml":  "id = \"harbor\"\nname = \"Harbor Two\"\nbase = \"midnight\"\nstripes = [\"#00aa55\"]\n",
		"broken.toml":  "id = \"oops\nname = ",
		"builtin.toml": "id = \"paper\"\nname = \"Mine\"\n",
		"badbase.toml": "id = \"lost\"\nname = \"Lost\"\nbase = \"no-such-theme\"\n",
	})
	tm := start(t, harness.Launch{Dir: vault, Args: []string{"README.md"}})
	tm.WaitFor("Imports")
	openStudio(tm)

	tm.Press("i")
	tm.WaitFor("Path of a theme .toml file")
	tm.Press("enter")
	tm.WaitFor("Enter the path of a .toml file")
	tm.Type("missing.toml")
	tm.Press("enter")
	tm.WaitFor("Import: ")
	tm.SnapshotPNG("import-error")

	for file, message := range map[string]string{
		"broken.toml":  "is not valid TOML",
		"builtin.toml": "paper is a built-in theme",
		"badbase.toml": "Import: ",
	} {
		tm.Press("i")
		tm.WaitFor("Path of a theme .toml file")
		tm.Type(file)
		tm.Press("enter")
		tm.WaitGone("Path of a theme .toml file")
		tm.WaitFor(message)
	}
	for _, id := range []string{"oops", "paper", "lost"} {
		if _, err := os.Stat(themeFile(tm, id)); !os.IsNotExist(err) {
			t.Fatalf("a rejected import left %s.toml behind: %v", id, err)
		}
	}
	tm.ExpectNoText("Lost")

	clickLeft(t, tm, "Import")
	tm.WaitFor("Path of a theme .toml file")
	tm.Type(filepath.Join(vault, "good.toml"))
	tm.Press("enter")
	tm.WaitFor("Imported the theme Harbor")
	tm.WaitFor("Preview: Harbor")
	harbor := resolveTheme(t, theme.Definition{ID: "harbor", Base: "paper", Stripes: []string{"#0055aa", "#ffffff"}})
	tm.ExpectStyleAt("Heading 1", fgIs(harbor.Style(theme.MDHeading1).FG))
	if file := harness.ReadFile(t, themeFile(tm, "harbor")); !strings.Contains(file, `name = "Harbor"`) {
		t.Fatalf("unexpected imported file:\n%s", file)
	}
	tm.Press("enter")
	tm.WaitFor("✓ Harbor")

	tm.Press("i")
	tm.WaitFor("Path of a theme .toml file")
	tm.Type("second.toml")
	tm.Press("enter")
	tm.WaitFor("A theme with the id harbor already exists")
	tm.Press("esc")
	tm.WaitGone("already exists")
	if file := harness.ReadFile(t, themeFile(tm, "harbor")); !strings.Contains(file, `name = "Harbor"`) {
		t.Fatalf("a cancelled replace changed the file:\n%s", file)
	}
	tm.Press("i")
	tm.WaitFor("Path of a theme .toml file")
	tm.Type("second.toml")
	tm.Press("enter")
	tm.WaitFor("A theme with the id harbor already exists")
	tm.Press("left", "enter")
	tm.WaitFor("Imported the theme Harbor Two")
	tm.Press("esc")
	tm.WaitGone("Preview: ")
	second := resolveTheme(t, theme.Definition{ID: "harbor", Base: "midnight", Stripes: []string{"#00aa55"}})
	tm.ExpectStyleAt("Imports", fgIs(second.Style(theme.MDHeading1).FG))
	cols, _ := tm.Screen().Size()
	tm.ExpectCellBg(cols-1, 0, rigColor(second.Style(theme.StatusBar).BG))
	harness.Quit(t, tm)
}

func TestStudioBrokenThemeFileIsReportedOnce(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{
		"ember.toml":   emberTheme,
		"wrecked.toml": "id = \"wrecked\nstripes = [",
		"orphan.toml":  "id = \"orphan\"\nbase = \"nowhere\"\n",
	})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home})
	tm.WaitFor(headingText)
	tm.WaitFor("wrecked.toml")
	tm.SnapshotPNG("startup-warning")
	if n := len(tm.Screen().FindAll("wrecked.toml")); n != 1 {
		t.Fatalf("wrecked.toml is reported %d times", n)
	}
	openStudio(tm)
	tm.Press("end")
	tm.WaitFor("Preview: Ember")
	tm.ExpectNoText("wrecked")
	tm.ExpectNoText("crashed")
	tm.Press("esc")
	harness.Quit(t, tm)
}

func TestStudioDeleteIsBlockedWhileOthersDependOnIt(t *testing.T) {
	t.Parallel()
	home := userThemeHome(t, map[string]string{
		"ember.toml": emberTheme,
		"spark.toml": "id = \"spark\"\nname = \"Spark\"\nbase = \"ember\"\n",
	})
	tm := start(t, harness.Launch{Args: []string{"README.md"}, Home: home})
	tm.WaitFor(headingText)
	openStudio(tm)
	tm.Press("end", "up")
	tm.WaitFor("Preview: Ember")
	tm.Press("delete")
	tm.WaitFor("It is the base of Spark")
	tm.ExpectNoText("Delete Theme")
	tm.Press("enter")
	tm.WaitGone("It is the base of Spark")
	tm.Press("down")
	tm.WaitFor("Preview: Spark")
	clickLeft(t, tm, "Delete")
	tm.WaitFor("Delete Theme")
	tm.ClickText("Cancel")
	tm.WaitGone("Delete Theme")
	clickLeft(t, tm, "Delete")
	tm.WaitFor("Delete Theme")
	tm.Press("left", "enter")
	tm.WaitFor("Deleted the theme Spark")
	tm.WaitFor("Preview: Ember")
	if _, err := os.Stat(themeFile(tm, "spark")); !os.IsNotExist(err) {
		t.Fatalf("spark.toml still exists: %v", err)
	}
	tm.Press("delete")
	tm.WaitFor("Delete Theme")
	tm.Press("left", "enter")
	tm.WaitFor("Deleted the theme Ember")
	tm.WaitFor("None yet")
	tm.Press("esc")
	harness.Quit(t, tm)
}
