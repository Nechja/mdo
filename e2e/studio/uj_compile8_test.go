package studio

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func ujCompileDialog(tm *rig.Term, folder string) *rig.Screen {
	runFromPalette(tm, "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("ctrl+a", "backspace")
	tm.Type(folder)
	tm.Press("enter")
	return tm.WaitFor("Enter choose format")
}

func ujWaitOrder(t *testing.T, tm *rig.Term, rows ...string) *rig.Screen {
	t.Helper()
	return tm.WaitForFunc(strings.Join(rows, " then "), func(s *rig.Screen) bool {
		last := -1
		for _, name := range rows {
			y := -1
			for i, line := range strings.Split(s.Text(), "\n") {
				if strings.Contains(line, name) {
					y = i
					break
				}
			}
			if y <= last {
				return false
			}
			last = y
		}
		return true
	})
}

func ujRowsInOrder(t *testing.T, s *rig.Screen, rows ...string) {
	t.Helper()
	last := -1
	for _, name := range rows {
		_, y := find(t, s, name)
		if y <= last {
			t.Fatalf("%q is out of order:\n%s", name, s.Text())
		}
		last = y
	}
}

func TestUJCompileOrdersTicksAndTitlesAThesis(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		".mdo":                           "[daily]\nfolder = \"Arbeit/Tagebuch\"\n",
		"Arbeit/01 Einleitung.md":        "---\nlang: de\n---\n# Einleitung\n\nEinleitungstext[^1].\n\n[^1]: Erste Anmerkung.\n",
		"Arbeit/02 Methode.md":           "# Methode\n\nMethodentext.\n",
		"Arbeit/03 Messwerte.md":         "# Messwerte\n\n| Probe | pH |\n|---|---|\n| A | 6,5 |\n",
		"Arbeit/04 Gedanken.md":          "---\nstatus: Entwurf\n---\n# Gedanken\n\nUnfertig.\n",
		"Arbeit/Literaturverzeichnis.md": "# Literaturverzeichnis\n\n- Müller, H. (2019). Böden im Wandel.\n",
		"Arbeit/Tagebuch/2026-01-05.md":  "# 5. Januar\n\nHeute gemessen.\n",
		"Arbeit/Anhang/A Fragebogen.md":  "# Fragebogen\n\nFragen.\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40}, "Arbeit/01 Einleitung.md")
	s := ujCompileDialog(tm, "Arbeit")
	ujRowsInOrder(t, s, "] 01 Einleitung", "] 02 Methode", "] 03 Messwerte", "] 04 Gedanken", "] Anhang/", "] Tagebuch/", "] Literaturverzeichnis")
	for _, want := range []string{"[ ] 03 Messwerte", "[ ] 04 Gedanken", "[ ] 2026-01-05", "] Literaturverzeichnis", "] A Fragebogen"} {
		if !s.Contains(want) {
			t.Errorf("missing %q:\n%s", want, s.Text())
		}
	}
	for _, ticked := range []string{"[ ] Literaturverzeichnis", "[ ] A Fragebogen", "[ ] 01 Einleitung"} {
		if s.Contains(ticked) {
			t.Errorf("%q should be ticked:\n%s", ticked, s.Text())
		}
	}
	for _, hint := range []string{"table", "draft", "daily note", "references"} {
		if !s.Contains(hint) {
			t.Errorf("no %q hint:\n%s", hint, s.Text())
		}
	}

	tm.Press("alt+down")
	ujWaitOrder(t, tm, "] 02 Methode", "] 01 Einleitung")
	tm.Type("t")
	tm.WaitFor("Title page: no title found")
	tm.Type("s")
	tm.WaitFor("Title for the title page")
	tm.Type("Böden im Wandel")
	tm.Press("enter")
	tm.WaitGone("no title found")
	tm.Type("n")
	tm.WaitFor("Notes: per chapter")
	tm.Press("enter")
	tm.WaitFor("HTML, print-friendly light")
	tm.Press("1")
	tm.WaitFor("Exported ")

	page := exportRead(t, tm, "exports/Arbeit.html")
	exportExpect(t, page, `<p class="cover-title">Böden im Wandel</p>`, "Methodentext.", "Einleitungstext", "Erste Anmerkung.", "Müller, H. (2019)", "Fragen.")
	if strings.Index(page, "Methodentext.") > strings.Index(page, "Einleitungstext") {
		t.Error("the moved chapter is not first")
	}
	if strings.Index(page, "Müller, H. (2019)") < strings.Index(page, "Fragen.") {
		t.Error("the references note is not last")
	}
	if note := strings.Index(page, "Erste Anmerkung."); note < 0 || note > strings.Index(page, "Fragen.") {
		t.Error("the chapter's note is not at the end of its chapter")
	}
	for _, gone := range []string{"| Probe", "Unfertig.", "Heute gemessen."} {
		if strings.Contains(page, gone) {
			t.Errorf("a note left out by default was compiled: %q", gone)
		}
	}
	if mdo := harness.ReadFile(t, filepath.Join(dir, ".mdo")); !strings.Contains(mdo, `title = "Böden im Wandel"`) || !strings.Contains(mdo, `folder = "Arbeit/Tagebuch"`) {
		t.Errorf("the title is not kept in the folder settings:\n%s", mdo)
	}

	s = ujCompileDialog(tm, "Arbeit")
	ujRowsInOrder(t, s, "] 02 Methode", "] 01 Einleitung", "] Literaturverzeichnis")
	if s.Contains("no title found") {
		t.Errorf("the title was forgotten:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("in this order")
}

func TestUJCompileReorderStaysAmongSiblings(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"book/a.md":      "# A\n",
		"book/b.md":      "# B\n",
		"book/part/c.md": "# C\n",
		"book/part/d.md": "# D\n",
		"book/z/e.md":    "# E\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40}, "book/a.md")
	s := ujCompileDialog(tm, "book")
	ujRowsInOrder(t, s, "] a", "] b", "part/", "] c", "] d", "z/", "] e")
	tm.Press("down", "down", "alt+down")
	ujWaitOrder(t, tm, "] a", "] b", "z/", "] e", "part/", "] c", "] d")
	tm.Press("alt+up", "alt+up", "alt+up", "alt+up")
	ujWaitOrder(t, tm, "part/", "] c", "] d", "] a", "] b", "z/", "] e")
	tm.Press("down", "alt+up")
	tm.Press("down", "alt+up")
	ujWaitOrder(t, tm, "part/", "] d", "] c", "] a")
	tm.Press("esc")
	tm.WaitGone("in this order")
}

func TestUJCompiledPDFHasPageNumbers(t *testing.T) {
	if exportChrome() == "" {
		t.Skip("no Chrome or Chromium on PATH")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("no pdftotext on PATH")
	}
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Seiten.md": "# Eins\n\nErste Seite.\n\n\\newpage\n\n# Zwei\n\nZweite Seite.\n\n\\newpage\n\n# Drei\n\nDritte Seite.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Seiten.md")
	runFromPalette(tm, "Export as PDF…")
	tm.WaitFor("← → paper")
	tm.Press("enter")
	tm.WaitFor("Exported ", 90*time.Second)
	pdf := filepath.Join(dir, "exports", "Seiten.pdf")
	if _, err := os.Stat(pdf); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", "-layout", pdf, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1", "2", "3"} {
		if !regexp.MustCompile(`(?m)^\s*` + n + `\s*$`).Match(out) {
			t.Errorf("page %s is not numbered:\n%s", n, out)
		}
	}
}
