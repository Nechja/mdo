package studio

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func ujCompileToHTML(tm *rig.Term, prepare func()) {
	runFromPalette(tm, "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("enter")
	tm.WaitFor("Enter choose format")
	prepare()
	tm.Press("enter")
	tm.WaitFor("HTML, print-friendly light")
	tm.Press("1")
	tm.WaitFor("Save to")
	tm.Press("enter")
	tm.WaitFor("Exported to")
}

func TestUJCompileKeepsFootnotesLinksOrderAndChoices(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"book/01 Intro.md":    "# Intro\n\n## Protocol\n\nIntro claim[^1]. See [[02 Methods#Protocol]], [[02 Methods]] and [[Roadmap]].\n\n[^1]: Intro source.\n",
		"book/02 Methods.md":  "# Methods\n\n## Protocol\n\nMethods claim[^1]. [Back](<01 Intro.md#protocol>).\n\n[^1]: Methods source.\n",
		"book/10 End.md":      "# End\n\nEnd text.\n",
		"book/appendix/A.md":  "# Appendix\n\nAppendix text.\n",
		"book/drafts/Old.md":  "# Old\n\nOld draft text.\n",
		"book/drafts/Also.md": "# Also\n\nAnother draft.\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir, Cols: 120, Rows: 40}, "book/01 Intro.md")
	ujCompileToHTML(tm, func() {
		s := tm.WaitFor("drafts/")
		order := []string{"01 Intro", "02 Methods", "10 End", "appendix/", "] A", "drafts/", "Also", "Old"}
		last := -1
		for _, name := range order {
			_, y := find(t, s, name)
			if y <= last {
				t.Fatalf("%q is out of order:\n%s", name, s.Text())
			}
			last = y
		}
		tm.Press("down", "down", "down", "down", "down")
		tm.Press("space")
		tm.WaitFor("[ ] drafts/")
		tm.WaitFor("4 notes in this order")
		tm.Type("t")
		tm.WaitFor("Title page: on")
		tm.Type("c")
		tm.WaitFor("Contents: on")
	})
	page := exportRead(t, tm, "exports/book.html")
	exportExpect(t, page,
		`<p class="cover-title">book</p>`, `<nav class="toc"`,
		"Intro source.", "Methods source.", `href="#fn-1">1</a>`, `href="#fn-2">2</a>`,
		`<h2 id="protocol-1">Protocol</h2>`, `href="#protocol-1">02 Methods › Protocol</a>`, `href="#note-02-methods">02 Methods</a>`,
		"and Roadmap.</p>", `<a href="#protocol">Back</a>`,
	)
	if strings.Contains(page, "draft") {
		t.Errorf("the left-out drafts folder was compiled")
	}
	if strings.Contains(page, ".html\"") {
		t.Errorf("a link still points at another page:\n%s", page)
	}
	intro, methods, end, appendix := strings.Index(page, "Intro claim"), strings.Index(page, "Methods claim"), strings.Index(page, "End text"), strings.Index(page, "Appendix text")
	if !(intro < methods && methods < end && end < appendix) {
		t.Errorf("chapters out of order: %d %d %d %d", intro, methods, end, appendix)
	}
	if !strings.Contains(configFile(t, tm), "compile_title_page = true") {
		t.Errorf("the title page choice was not remembered")
	}
}

func TestUJMasterNoteEmbedsSectionsAndBreaksBetweenChapters(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Book.md": "# Book\n\n![[Ch1]]\n\n![[Ch2]]\n\n![[Ref#Usage]]\n",
		"Ch1.md":  "## One\n\nFirst[^1].\n\n[^1]: First note.\n",
		"Ch2.md":  "## Two\n\nSecond[^1].\n\n<!-- pagebreak -->\n\nStill two.\n\n[^1]: Second note.\n",
		"Ref.md":  "# Ref\n\n## Setup\n\nSetup text.\n\n## Usage\n\nUsage text[^u].\n\n### Detail\n\nDetail text.\n\n## Later\n\nLater text.\n\n[^u]: Usage note.\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Book.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Book.html")
	page := exportRead(t, tm, "exports/Book.html")
	exportExpect(t, page, "First note.", "Second note.", "Usage text", "Detail text.", "Usage note.", `<h2 id="usage">Usage</h2>`)
	for _, absent := range []string{"Setup text.", "Later text."} {
		if strings.Contains(page, absent) {
			t.Errorf("the section embed pulled in %q", absent)
		}
	}
	if n := strings.Count(page, `<div class="page-break"></div>`); n != 2 {
		t.Errorf("%d page breaks, want one between the chapters and one from the marker", n)
	}
}

func TestUJExportChooserFindsAndRemembersTheFormat(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	exportOpenChooser(tm)
	tm.WaitFor("4  Plain text")
	tm.Type("plain")
	tm.WaitFor("Find: plain")
	tm.WaitFor("Markup stripped")
	tm.Press("enter")
	exportAccept(tm, "Save to", "exports/Note.txt")
	exportOpenChooser(tm)
	tm.WaitFor("Markup stripped")
	tm.Press("enter")
	tm.WaitFor("exports/Note.txt")
	tm.Press("esc")
	if !strings.Contains(configFile(t, tm), `last_format = "export.text"`) {
		t.Errorf("the format was not remembered:\n%s", configFile(t, tm))
	}
}

func TestUJExportToastOpensTheFile(t *testing.T) {
	t.Parallel()
	opener := t.TempDir()
	script, log := filepath.Join(opener, "opener.sh"), filepath.Join(opener, "opened.log")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$1\" >> '"+log+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Env: []string{"MDO_OPENER=" + script}}, "Note.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Note.html")
	tm.WaitFor("Open or Copy Path")
	runFromPalette(tm, "Run Last Notification Action")
	tm.WaitFor("Show in Folder")
	tm.Press("enter")
	tm.WaitFor("Opened Note.html")
	want := filepath.Join(ujRealDir(t, dir), "exports", "Note.html") + "\n"
	if got := harness.ReadFile(t, log); got != want {
		t.Fatalf("the opener got %q, want %q", got, want)
	}
}

func TestUJInsertPageBreakReachesTheExport(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": "# Note\n\nFirst page.\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	tm.Press("ctrl+end")
	runFromPalette(tm, "Insert Page Break")
	tm.WaitFor("<!-- pagebreak -->")
	tm.Type("Second page.")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Note.html")
	page := exportRead(t, tm, "exports/Note.html")
	exportExpect(t, page, "<p>First page.</p>\n<div class=\"page-break\"></div>\n<p>Second page.</p>")
	clickMenu(t, tm, "Insert")
	tm.WaitFor("Insert Page Break")
}

func TestUJPDFUsesTheLocalePaper(t *testing.T) {
	if exportChrome() == "" {
		t.Skip("no Chrome or Chromium on PATH")
	}
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Tasks.md": "# Tasks\n\n- [x] done\n- [ ] open\n"})
	tm := exportStart(t, harness.Launch{Dir: dir, Env: []string{"LC_ALL=", "LC_PAPER=en_GB.UTF-8"}}, "Tasks.md")
	runFromPalette(tm, "Export as PDF (via Browser)")
	tm.WaitFor("exports/Tasks.pdf")
	tm.Press("enter")
	pdf := filepath.Join(dir, "exports", "Tasks.pdf")
	tm.WaitForFunc("Tasks.pdf to be written", func(*rig.Screen) bool {
		info, err := os.Stat(pdf)
		return err == nil && info.Size() > 0
	}, 90*time.Second)
	tm.WaitFor("Exported to", 90*time.Second)
	data, err := os.ReadFile(pdf)
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("no PDF: %v", err)
	}
	box := regexp.MustCompile(`/MediaBox\s*\[\s*0\s+0\s+([\d.]+)\s+([\d.]+)`).FindSubmatch(data)
	if box == nil || !strings.HasPrefix(string(box[1]), "59") || !strings.HasPrefix(string(box[2]), "84") {
		t.Fatalf("the page is not A4: %q", box)
	}
}

func TestUJDeckChooserKeepsDocumentNumbers(t *testing.T) {
	t.Parallel()
	deck := "# One\n\nfirst\n\n---\n\n# Two\n\nsecond\n\n---\n\n# Three\n\nthird\n"
	dir := vaultWith(t, map[string]string{"Talk.md": deck})
	tm := exportStart(t, harness.Launch{Dir: dir, Env: []string{"PATH=" + t.TempDir()}}, "Talk.md")
	th := builtinTheme(theme.DefaultID)
	exportOpenChooser(tm)
	scr := tm.WaitFor("8  Slides (PDF)")
	for _, want := range []string{"9  Slides (HTML)", "1  HTML, print-friendly light", "4  Plain text", "5  PDF (via browser)", "7  Copy as plain text"} {
		if !scr.Contains(want) {
			t.Errorf("the deck chooser lacks %q:\n%s", want, scr.Text())
		}
	}
	sx, sy := find(t, scr, "Slides (PDF)")
	tm.ExpectCellFg(sx, sy, rigColor(th.Style(theme.MenuItemDisabled).FG))
	tm.Type("app theme")
	tm.WaitFor("One self-contained file styled with")
	tm.Press("esc")
	tm.WaitGone("Find: app theme")
	tm.Press("4")
	exportAccept(tm, "Save to", "exports/Talk.txt")
}
