package studio

import (
	"bytes"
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

const qaExportHostileNote = `---
title: Review
author: Ada Lovelace
date: 2026-12-02
---
# Hostile

<script>document.title='pwned'</script>

<img src=x onerror="document.title='pwned'">

![i](x" onerror="document.title='pwned') [c](<java	script:document.title='pwned'>) [d](javascript:alert(1))

See [[Roadmap]], [[Nowhere|the void]], [plan](Roadmap.md), [lost](Lost.md) and [spaced](<No Such Note.md>).

## Second

Supercalifragilisticexpialidociouspneumonoultramicroscopicsilicovolcanoconiosissupercalifragilisticexpialidocious
`

func qaExportPrompt(tm *rig.Term, command, path string) {
	runFromPalette(tm, command)
	tm.WaitFor("Save to")
	tm.Press("ctrl+a")
	tm.Type(path)
	tm.WaitFor(path)
}

func qaExportChromeRun(t testing.TB, args ...string) string {
	t.Helper()
	chrome := exportChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium on PATH")
	}
	base := []string{"--headless=new", "--disable-gpu", "--no-first-run", "--user-data-dir=" + t.TempDir()}
	if os.Geteuid() == 0 {
		base = append(base, "--no-sandbox")
	}
	cmd := exec.Command(chrome, append(base, args...)...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		t.Fatalf("chrome: %v", err)
	}
	return stdout.String()
}

func TestQAExportHostileDocumentRunsNoScriptAndMarksMissingNotes(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Hostile.md": qaExportHostileNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Config: "[plugins.export]\ntoc = true\n"}, "Hostile.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Hostile.html")
	page := exportRead(t, tm, "exports/Hostile.html")
	exportExpect(t, page,
		"<title>Review</title>", `<meta name="author" content="Ada Lovelace">`, `<p class="doc-meta">Ada Lovelace · 2026-12-02</p>`,
		`<a class="wikilink" href="Roadmap.html">Roadmap</a>`, `<a href="Roadmap.html">plan</a>`,
		`<span class="wikilink broken" title="Note not found">the void</span>`,
		`<span class="wikilink broken" title="Note not found">lost</span>`,
		`<span class="wikilink broken" title="Note not found">spaced</span>`,
		`<li class="toc-1"><a href="#hostile">Hostile</a></li>`, `<li class="toc-2"><a href="#second">Second</a></li>`,
		"&lt;script&gt;document.title=&#39;pwned&#39;&lt;/script&gt;", `<a href="#">c</a>`, `<a href="#">d</a>`)
	for _, dead := range []string{"Lost.html", "Nowhere.html", "No%20Such", "<script>", "onerror=\"document"} {
		if strings.Contains(page, dead) {
			t.Errorf("the export contains %q", dead)
		}
	}
	dom := qaExportChromeRun(t, "--virtual-time-budget=2000", "--dump-dom", "file://"+filepath.Join(dir, "exports", "Hostile.html"))
	if !strings.Contains(dom, "<title>Review</title>") {
		t.Errorf("a script changed the page, or it did not load:\n%.400s", dom)
	}
	probe := filepath.Join(dir, "probe.html")
	harness.WriteFile(t, probe, strings.Replace(page, "</body>",
		"<script>document.title='w'+document.documentElement.scrollWidth+'/'+document.documentElement.clientWidth</script></body>", 1))
	dom = qaExportChromeRun(t, "--window-size=600,800", "--virtual-time-budget=2000", "--dump-dom", "file://"+probe)
	m := regexp.MustCompile(`<title>w(\d+)/(\d+)</title>`).FindStringSubmatch(dom)
	if m == nil || m[1] != m[2] {
		t.Errorf("a long word makes the page scroll sideways: %v", m)
	}
}

func TestQAExportTildeMeansHomeAndTheToastNamesWhereTheFileWent(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	home := t.TempDir()
	tm := exportStart(t, harness.Launch{Dir: dir, Home: home}, "Note.md")
	qaExportPrompt(tm, "Export as HTML", "~")
	tm.WaitFor("That is a folder; add a file name")
	tm.Press("enter")
	tm.WaitFor("That is a folder; add a file name")
	tm.Type("/")
	tm.WaitFor("That is a folder; add a file name")
	tm.Type("out")
	tm.WaitGone("That is a folder")
	tm.Press("enter")
	tm.WaitFor("Exported to ~/out.html")
	waitFile(tm, filepath.Join(home, "out.html"), "Export Me")
	exportAbsent(t, tm, "~.html")
	exportAbsent(t, tm, "~")

	qaExportPrompt(tm, "Export as HTML", "~/out")
	tm.Press("enter")
	tm.WaitFor("~/out.html already exists")
	tm.Press("esc")
	tm.WaitGone("already exists")

	qaExportPrompt(tm, "Export as Plain Text", ".notes")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	tm.WaitFor(".notes.txt")
	waitFile(tm, filepath.Join(dir, ".notes.txt"), "Export Me")
}

func TestQAExportToAReadOnlyFolderSaysSoWithoutTemporaryFileNames(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o555); err != nil {
		t.Fatal(err)
	}
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	qaExportPrompt(tm, "Export as HTML", "locked/page")
	tm.Press("enter")
	tm.WaitFor("Export failed: no permission to write to")
	scr := tm.WaitFor("locked/page.html")
	if scr.Contains(".tmp") {
		t.Errorf("the failure names a temporary file:\n%s", scr.Text())
	}
	exportAbsent(t, tm, "locked/page.html")
	tm.ExpectNoText("Exported to")
}

func TestQAExportUsesTheUnsavedBufferAndLeavesTheSourceAlone(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	tm.Press("ctrl+end")
	tm.Type("Unsaved *words*.")
	tm.WaitFor("Unsaved *words*.")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Note.html")
	exportExpect(t, exportRead(t, tm, "exports/Note.html"), "<p>Unsaved <em>words</em>.</p>")
	if got := harness.ReadFile(t, filepath.Join(dir, "Note.md")); got != exportNote {
		t.Errorf("exporting saved the document: %q", got)
	}
	tm.WaitFor("Note.md ●")
}

func TestQAExportPDFOfThreeUnbreakableBlocksHasThreePages(t *testing.T) {
	if exportChrome() == "" {
		t.Skip("no Chrome or Chromium on PATH")
	}
	t.Parallel()
	block := "```\n" + strings.Repeat("line of code\n", 26) + "```\n\n"
	dir := vaultWith(t, map[string]string{"Pages.md": strings.Repeat(block, 3)})
	tm := exportStart(t, harness.Launch{Dir: dir, Config: exportTheme("rainbow-dark")}, "Pages.md")
	runFromPalette(tm, "Export as PDF (via Browser)")
	tm.WaitFor("Save to")
	tm.WaitFor("exports/Pages.pdf")
	tm.Press("enter")
	tm.WaitFor("Exported to", 90*time.Second)
	data, err := os.ReadFile(filepath.Join(dir, "exports", "Pages.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("Pages.pdf is not a PDF (%d bytes)", len(data))
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(data, -1)); pages != 3 {
		t.Errorf("the PDF has %d pages, want 3", pages)
	}
}
