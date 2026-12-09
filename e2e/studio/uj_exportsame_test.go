package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/internal/core/theme"
)

const ujSameDeck = "# One\n\nfirst\n\n---\n\n# Two\n\nsecond\n\n---\n\n# Three\n\nthird\n"

func ujFakeBrowser(t *testing.T) string {
	t.Helper()
	browser := filepath.Join(t.TempDir(), "chrome")
	script := "#!/bin/sh\nout=\nfor a in \"$@\"; do case \"$a\" in --print-to-pdf=*) out=\"${a#--print-to-pdf=}\";; file://*) src=\"${a#file://}\";; esac; done\nprintf '%%PDF-' > \"$out\"\ncat \"$src\" >> \"$out\"\n"
	if err := os.WriteFile(browser, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return browser
}

func TestUJExportWritesStraightToTheExportsFolderWithAShortToast(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Handout.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 100}, "Handout.md")
	runFromPalette(tm, "Export as HTML")
	s := tm.WaitFor("Exported Handout.html")
	tm.WaitFor("Open · Copy Path")
	if s.Contains("Save to") || s.Contains(dir) {
		t.Fatalf("the export asked for a path or the toast shows a long path:\n%s", s.Text())
	}
	waitFile(tm, filepath.Join(dir, "exports", "Handout.html"), "Export Me")
	if got := harness.ReadFile(t, filepath.Join(dir, "Handout.md")); got != exportNote {
		t.Fatalf("the document changed: %q", got)
	}
}

func TestUJSlidesAndDocumentsShareOneChooserAndFolder(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Talk.md": ujSameDeck, "handouts/.keep": ""})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40, Config: "[plugins.export]\nbrowser = \"" + ujFakeBrowser(t) + "\"\n"}, "Talk.md")
	exportOpenChooser(tm)
	s := tm.WaitFor("1  Slides (PDF)")
	for _, want := range []string{"2  Slides (HTML)", "3  HTML, print-friendly light", "7  PDF", "16:9 · Light", "f  Change folder · saving to exports/"} {
		if !s.Contains(want) {
			t.Errorf("the chooser lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Type("slides (h")
	tm.WaitFor("F for full screen")
	tm.Press("esc")
	tm.WaitGone("Find: ")
	tm.Type("f")
	tm.WaitFor("Change Folder")
	tm.Press("ctrl+a", "backspace")
	tm.Type("handouts")
	tm.Press("enter")
	exportDone(tm, "Talk.html")
	waitFile(tm, filepath.Join(dir, "handouts", "Talk.html"), "MDO Deck")

	runFromPalette(tm, "Export as Plain Text")
	waitFile(tm, filepath.Join(dir, "handouts", "Talk.txt"), "first")
	tm.Press("ctrl+end")
	tm.Type("again")
	runFromPalette(tm, "Export as Plain Text")
	waitFile(tm, filepath.Join(dir, "handouts", "Talk.txt"), "again")
	tm.ExpectNoText("Replace File?")
	if !strings.Contains(configFile(t, tm), `folder = "handouts"`) {
		t.Errorf("the folder was not remembered:\n%s", configFile(t, tm))
	}
}

func TestUJSlidesPDFDefaultsToLightAndTheStyleRowSwitches(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Talk.md": ujSameDeck})
	config := exportTheme("trans-dark") + "\n[plugins.export]\nbrowser = \"" + ujFakeBrowser(t) + "\"\n"
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40, Config: config}, "Talk.md")
	runFromPalette(tm, "Export as PDF…")
	tm.WaitFor("Enter export · Space style")
	tm.Press("enter")
	exportDone(tm, "Talk.pdf")
	light := builtinTheme("trans-light").Style(theme.EditorBG).BG.Hex()
	waitFile(tm, filepath.Join(dir, "exports", "Talk.pdf"), light)

	runFromPalette(tm, "Export as PDF…")
	tm.WaitFor("16:9 · Light")
	tm.Press("space")
	tm.WaitFor("16:9 · Deck colours")
	tm.Press("enter")
	dark := builtinTheme("trans-dark").Style(theme.EditorBG).BG.Hex()
	waitFile(tm, filepath.Join(dir, "exports", "Talk.pdf"), dark)
}

func TestUJOpenLastExportFailureSaysSoPlainly(t *testing.T) {
	t.Parallel()
	opener := filepath.Join(t.TempDir(), "opener.sh")
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Env: []string{"MDO_OPENER=" + opener}}, "Note.md")
	runFromPalette(tm, "Export as HTML")
	exportDone(tm, "Note.html")
	runFromPalette(tm, "Open Last Export")
	s := tm.WaitFor("Couldn't open Note.html here")
	tm.WaitFor("Copy Path")
	if s.Contains("exit status") {
		t.Fatalf("the failure shows a raw error:\n%s", s.Text())
	}
	runFromPalette(tm, "Run Last Notification Action")
	tm.ExpectClipboard(filepath.ToSlash(filepath.Join(ujRealDir(t, dir), "exports", "Note.html")))
}

func TestUJPaletteFindsPDFAndTheExportsFolder(t *testing.T) {
	t.Parallel()
	opener := t.TempDir()
	script, log := filepath.Join(opener, "opener.sh"), filepath.Join(opener, "opened.log")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$1\" >> '"+log+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Env: []string{"MDO_OPENER=" + script}, Config: "[plugins.export]\nbrowser = \"" + ujFakeBrowser(t) + "\"\n"}, "Note.md")
	harness.RunPalette(tm, "pdf", "Export as PDF…")
	s := tm.WaitFor("← → paper")
	if !s.Contains("Printed to PDF by Chrome") {
		t.Fatalf("the chooser did not open on PDF:\n%s", s.Text())
	}
	tm.Press("esc")
	harness.RunPalette(tm, "exports folder", "Open Exports Folder")
	tm.WaitFor("Opened exports")
	if got := harness.ReadFile(t, log); got != filepath.Join(ujRealDir(t, dir), "exports")+"\n" {
		t.Fatalf("the opener got %q", got)
	}
	harness.RunPalette(tm, "title page", "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("esc")
	harness.RunPalette(tm, "speaker notes", "Slide Element…")
	tm.WaitFor("Add to slide")
	tm.Type("speaker")
	tm.WaitFor("only you see them while presenting")
}

func TestUJKeyboardPreferencesListEachExportOnce(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Talk.md": ujSameDeck})
	tm := prefsOpen(t, harness.Launch{Dir: dir, Args: []string{"Talk.md"}, Cols: 140, Rows: 50})
	prefsKeyboardPage(t, tm)
	tm.Press("right")
	tm.WaitFor("Enter rebind")
	tm.Type("export")
	tm.WaitFor("Deck: Export Slides as HTML")
	tm.Type(" as")
	s := tm.WaitFor("File: Export as HTML")
	for _, gone := range []string{"Export to HTML", "Export Slides…", "Slides to PDF"} {
		if s.Contains(gone) {
			t.Errorf("Keyboard still lists %q:\n%s", gone, s.Text())
		}
	}
}
