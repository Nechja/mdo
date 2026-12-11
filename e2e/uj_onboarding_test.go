package e2e

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BurntSushi/toml"

	"mdoffice/e2e/rig"
)

const guideTitle = "Welcome to MDO"

func guideSteps() []string {
	return []string{"Notes folder", "Light or Dark", "Theme group", "Theme", "Language", "Version history", "Extra copy", "Daily notes", "Writing help (AI)"}
}

func freshHome(t *testing.T) string {
	t.Helper()
	return filepath.ToSlash(t.TempDir())
}

func startFresh(t *testing.T, home, dir string, more ...func(*launch)) *rig.Term {
	t.Helper()
	l := launch{home: home, dir: dir, noConfig: true}
	for _, change := range more {
		change(&l)
	}
	return start(t, l)
}

func tomlFile(t *testing.T, path string) map[string]any {
	t.Helper()
	out := map[string]any{}
	if _, err := toml.DecodeFile(path, &out); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return out
}

func tableOf(tree map[string]any, key string) map[string]any {
	table, _ := tree[key].(map[string]any)
	return table
}

func configOf(t *testing.T, home string) map[string]any {
	return tomlFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))
}

func sessionOf(t *testing.T, home string) map[string]any {
	return tomlFile(t, filepath.Join(home, ".config", "mdo", "session.toml"))
}

func vaultRootOf(t *testing.T, home string) string {
	root, _ := tableOf(configOf(t, home), "vault")["root"].(string)
	return root
}

func setupGuideState(t *testing.T, home string) string {
	state, _ := sessionOf(t, home)["setup_guide"].(string)
	return state
}

func lastOpenedFolder(t *testing.T, home string) string {
	recent, _ := sessionOf(t, home)["recent_vaults"].([]any)
	if len(recent) == 0 {
		return ""
	}
	first, _ := recent[0].(string)
	return first
}

func folderTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[rel] = info.Mode().String() + " " + itoa(int(info.Size())) + " " + info.ModTime().UTC().Format(time.RFC3339Nano)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameTree(t *testing.T, what string, before, after map[string]string) {
	t.Helper()
	for name, was := range before {
		if now, ok := after[name]; !ok || now != was {
			t.Errorf("%s: %s changed: %q -> %q", what, name, was, now)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%s: %s was written", what, name)
		}
	}
}

func guideShown(tm *rig.Term) *rig.Screen {
	tm.WaitFor(guideTitle)
	return tm.WaitFor("Finish")
}

func acceptEveryStep(tm *rig.Term) {
	for range guideSteps() {
		tm.Press("enter")
	}
	tm.Press("enter")
	tm.WaitGone(guideTitle)
}

func expectNoGuide(t *testing.T, tm *rig.Term) {
	t.Helper()
	tm.WaitFor("Opened ")
	tm.WaitStable(300 * time.Millisecond)
	tm.ExpectNoText(guideTitle)
	tm.ExpectNoText("Setup Guide")
}

func TestUJOnboardingEnterThroughDefaultsCreatesTheNotesFolderAndRemembersIt(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	tm := startFresh(t, home, home)
	scr := guideShown(tm)
	for _, step := range guideSteps() {
		if !strings.Contains(scr.Text(), step) {
			t.Fatalf("step %q is missing:\n%s", step, scr.Text())
		}
	}
	tm.ExpectText("~/Notes (new folder)")
	notes := filepath.Join(home, "Notes")
	expectNoFile(t, notes)
	acceptEveryStep(tm)
	tm.WaitFor("Start")
	tm.ExpectText("Your notes folder is ~/Notes")
	if info, err := os.Stat(notes); err != nil || !info.IsDir() {
		t.Fatalf("~/Notes was not created: %v", err)
	}
	if entries, _ := os.ReadDir(notes); len(entries) != 0 {
		t.Fatalf("files were written into the new notes folder: %v", entries)
	}
	quit(t, tm)
	if root := vaultRootOf(t, home); root != notes {
		t.Fatalf("vault.root = %q, want %q", root, notes)
	}
	if state := setupGuideState(t, home); state != "done" {
		t.Fatalf("setup_guide = %q, want done", state)
	}
	config := configOf(t, home)
	if theme := config["theme"]; theme != "gothic-girlz-dark" {
		t.Fatalf("Enter through the defaults changed the theme to %v", theme)
	}
	if spell := tableOf(config, "spell")["language"]; spell != "auto" {
		t.Fatalf("Enter through the defaults changed the language to %v", spell)
	}
	if history := tableOf(config, "history")["enabled"]; history != true {
		t.Fatalf("Enter through the defaults turned version history off: %v", history)
	}

	tm = startFresh(t, home, home)
	tm.WaitFor("Opened ~/Notes")
	expectNoGuide(t, tm)
	quit(t, tm)
	if opened := lastOpenedFolder(t, home); opened != notes {
		t.Fatalf("starting from home opened %q, want %q", opened, notes)
	}
}

func TestUJOnboardingEscSkipsAndKeepsTheDefaults(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	tm := startFresh(t, home, home)
	guideShown(tm)
	tm.Press("down", "right")
	tm.WaitFor("◂ Light ▸")
	rowContains(tm, statusRow(tm), "Gothic gIrLz Light")
	tm.Press("esc")
	tm.WaitGone(guideTitle)
	tm.WaitFor("Setup skipped")
	rowContains(tm, statusRow(tm), "Gothic gIrLz Dark")
	quit(t, tm)
	expectNoFile(t, filepath.Join(home, "Notes"))
	if root := vaultRootOf(t, home); root != "" {
		t.Fatalf("skipping set vault.root = %q", root)
	}
	if theme := configOf(t, home)["theme"]; theme != "gothic-girlz-dark" {
		t.Fatalf("skipping kept the previewed theme %v", theme)
	}
	if state := setupGuideState(t, home); state != "skipped" {
		t.Fatalf("setup_guide = %q, want skipped", state)
	}
	tm = startFresh(t, home, home)
	expectNoGuide(t, tm)
	quit(t, tm)
}

func TestUJOnboardingChangeThemePreviewsAndSaves(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	tm := startFresh(t, home, home)
	guideShown(tm)
	tm.Press("down", "right")
	tm.WaitFor("◂ Light ▸")
	tm.WaitFor("◂ Gothic gIrLz Light ▸")
	rowContains(tm, statusRow(tm), "Gothic gIrLz Light")
	tm.Press("down", "right")
	tm.WaitFor("◂ Pride (13) ▸")
	tm.WaitFor("◂ Rainbow Light ▸")
	rowContains(tm, statusRow(tm), "Rainbow Light")
	tm.Press("end", "enter")
	tm.WaitGone(guideTitle)
	rowContains(tm, statusRow(tm), "Rainbow Light")
	quit(t, tm)
	if theme := configOf(t, home)["theme"]; theme != "rainbow-light" {
		t.Fatalf("theme = %v, want rainbow-light", theme)
	}
	if root := vaultRootOf(t, home); root != filepath.Join(home, "Notes") {
		t.Fatalf("vault.root = %q", root)
	}
}

func TestUJOnboardingChooseAnotherFolderWithCompletion(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	papers := filepath.Join(home, "Documents", "Papers")
	if err := os.MkdirAll(papers, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(papers, "draft.md"), "# Draft\n")
	before := folderTree(t, papers)
	tm := startFresh(t, home, home)
	guideShown(tm)
	tm.Press("left")
	tm.WaitFor("Another folder…")
	tm.Press("enter")
	tm.WaitFor("Where Your Notes Live")
	tm.Type("~/Docu")
	tm.Press("tab")
	tm.WaitFor("~/Documents/")
	tm.Type("Pa")
	tm.Press("tab")
	tm.WaitFor("~/Documents/Papers/")
	tm.Press("enter")
	tm.WaitGone("Where Your Notes Live")
	tm.WaitFor("~/Documents/Papers")
	tm.Press("end", "enter")
	tm.WaitGone(guideTitle)
	quit(t, tm)
	if root := vaultRootOf(t, home); root != papers {
		t.Fatalf("vault.root = %q, want %q", root, papers)
	}
	expectNoFile(t, filepath.Join(home, "Notes"))
	sameTree(t, "the chosen notes folder", before, folderTree(t, papers))

	tm = startFresh(t, home, home)
	tm.WaitFor("draft.md")
	expectNoGuide(t, tm)
	quit(t, tm)
	if opened := lastOpenedFolder(t, home); opened != papers {
		t.Fatalf("starting from home opened %q, want %q", opened, papers)
	}
}

func TestUJOnboardingWaitsOutCodeProjectsAndShowsInTheNextNotesFolder(t *testing.T) {
	t.Parallel()
	projects := map[string]map[string]string{
		"manifest": {"go.mod": "module example.com/tool\n", "main.go": "package main\n", "README.md": "# Tool\n"},
		"scripts":  {"fetch.py": "print(1)\n", "parse.py": "print(2)\n", "plot.py": "print(3)\n", "notes.md": "# Notes\n"},
	}
	for name, files := range projects {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home := freshHome(t)
			code := filepath.Join(home, "src", name)
			for file, content := range files {
				writeFile(t, filepath.Join(code, file), content)
			}
			before := folderTree(t, code)
			tm := startFresh(t, home, code)
			expectNoGuide(t, tm)
			quit(t, tm)
			sameTree(t, "the code project", before, folderTree(t, code))
			if state := setupGuideState(t, home); state != "pending" {
				t.Fatalf("setup_guide = %q after a code project launch, want pending", state)
			}

			notes := sampleVault(t)
			tm = startFresh(t, home, notes)
			guideShown(tm)
			tm.ExpectText("(this folder)")
			tm.Press("esc")
			tm.WaitGone(guideTitle)
			quit(t, tm)
			if state := setupGuideState(t, home); state != "skipped" {
				t.Fatalf("setup_guide = %q, want skipped", state)
			}
		})
	}
}

func TestUJOnboardingSecondLaunchDoesNotShowIt(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	notes := sampleVault(t)
	tm := startFresh(t, home, notes)
	guideShown(tm)
	acceptEveryStep(tm)
	quit(t, tm)
	config := readFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))
	tm = startFresh(t, home, notes)
	expectNoGuide(t, tm)
	quit(t, tm)
	if again := readFile(t, filepath.Join(home, ".config", "mdo", "config.toml")); again != config {
		t.Fatalf("the second launch rewrote the settings:\n%s\n---\n%s", config, again)
	}
}

func TestUJOnboardingInANotesFolderWritesNothingIntoIt(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	notes := vaultWith(t, map[string]string{"journal/2026-11-28.md": "# one\n", "journal/2026-11-29.md": "# two\n", "journal/2026-11-30.md": "# three\n"})
	before := folderTree(t, notes)
	tm := startFresh(t, home, notes)
	guideShown(tm)
	tm.ExpectText("(this folder)")
	tm.ExpectText("Use them: journal/ (YYYY-MM-DD)")
	acceptEveryStep(tm)
	tm.WaitFor("Start")
	quit(t, tm)
	sameTree(t, "the notes folder", before, folderTree(t, notes))
	expectNoFile(t, filepath.Join(notes, ".mdo"))
	expectNoFile(t, filepath.Join(home, "Notes"))
	if root := vaultRootOf(t, home); root != filepath.ToSlash(notes) {
		t.Fatalf("vault.root = %q, want %q", root, notes)
	}
	daily := tableOf(tableOf(configOf(t, home), "plugins"), "daily")
	if daily["folder"] != "journal" || daily["format"] != "YYYY-MM-DD" {
		t.Fatalf("daily notes were not kept as found: %v", daily)
	}
}

func TestUJOnboardingSetupGuideReopensWithCurrentValues(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	tm := startFresh(t, home, home)
	guideShown(tm)
	tm.Press("down", "right", "down", "down", "down", "down", "right")
	tm.WaitFor("Version history    ◂ Off: no earlier")
	tm.Press("end", "enter")
	tm.WaitGone(guideTitle)
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("getting started")
	tm.WaitFor("Setup Guide…")
	tm.Press("enter")
	tm.WaitFor("─ Setup Guide ")
	tm.ExpectText("~/Notes (your notes folder)")
	tm.ExpectText("Light or Dark      ◂ Light ▸")
	tm.ExpectText("Theme              ◂ Gothic gIrLz Light ▸")
	tm.ExpectText("Version history    ◂ Off: no earlier")
	tm.ExpectNoText("Skip: Use the Defaults")
	config := readFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))
	tm.Press("esc")
	tm.WaitGone("─ Setup Guide ")
	tm.Press("f10")
	tm.WaitFor("Quit")
	tm.ClickText("Help")
	tm.ClickText("Setup Guide…")
	tm.WaitFor("─ Setup Guide ")
	tm.Press("down", "down", "down", "down", "down", "right")
	tm.WaitFor("Version history    ◂ On: keeps earlier")
	tm.ClickText("Finish")
	tm.WaitGone("─ Setup Guide ")
	quit(t, tm)
	after := configOf(t, home)
	if history := tableOf(after, "history")["enabled"]; history != true {
		t.Fatalf("the change made on reopening was not saved: %v", history)
	}
	if after["theme"] != "gothic-girlz-light" || vaultRootOf(t, home) != filepath.Join(home, "Notes") {
		t.Fatalf("reopening changed settings the user did not touch:\nbefore %s\nafter %v", config, after)
	}
	if state := setupGuideState(t, home); state != "done" {
		t.Fatalf("setup_guide = %q", state)
	}
}

func TestUJOnboardingFitsAnEightyByTwentyFourTerminalWithoutColor(t *testing.T) {
	t.Parallel()
	home := freshHome(t)
	dictionaries := t.TempDir()
	tm := startFresh(t, home, home, func(l *launch) {
		l.cols, l.rows = 80, 24
		l.env = []string{"NO_COLOR=1", "LC_ALL=es_ES.UTF-8", "MDO_HUNSPELL_DIRS=" + dictionaries}
	})
	scr := guideShown(tm)
	tm.WaitFor("Español (from your system) · no dictionary")
	scr = tm.Screen()
	cols, rows := scr.Size()
	if cols != 80 || rows != 24 {
		t.Fatalf("screen is %dx%d", cols, rows)
	}
	for _, want := range append(guideSteps(), guideTitle, "Finish", "Skip: Use the Defaults", "› Notes folder") {
		x, y, ok := scr.Find(want)
		if !ok || x+len([]rune(want)) > cols || y >= rows {
			t.Fatalf("%q does not fit on 80x24:\n%s", want, scr.Text())
		}
	}
	if strings.Contains(scr.Text(), "A few quick choices") || strings.Contains(scr.Text(), "Enter keeps it") {
		t.Fatalf("the guide still explains itself above the steps:\n%s", scr.Text())
	}
	_, top, _ := scr.Find(guideTitle)
	if _, first, _ := scr.Find("› Notes folder"); first != top+1 {
		t.Fatalf("the first step is not right under the title (title row %d, step row %d)", top, first)
	}
	for _, want := range []string{"◂ Dark ▸", "◂ Core (12) ▸", "◂ Gothic gIrLz Dark ▸", "Off ·"} {
		if !strings.Contains(scr.Text(), want) {
			t.Fatalf("%q is missing at 80x24 without colour:\n%s", want, scr.Text())
		}
	}
	tm.Press("down", "down", "down", "down")
	tm.WaitFor("› Language")
	tm.WaitFor("no spelling dictionary for Español")
	tm.Press("esc")
	tm.WaitGone(guideTitle)
	quit(t, tm)
}
