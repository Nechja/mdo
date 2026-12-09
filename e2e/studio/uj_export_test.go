package studio

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func ujExportChoose(tm *rig.Term, key, wantPath string) {
	exportOpenChooser(tm)
	tm.Press(key)
	tm.WaitFor("Save to")
	tm.WaitFor(wantPath)
	tm.Press("enter")
}

func ujRealDir(t testing.TB, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func ujPNG(t testing.TB) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestUJExportHTMLDefaultsToLightPaperInTheExportsFolder(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Config: exportTheme("trans-dark")}, "Note.md")
	runFromPalette(tm, "Export as HTML")
	tm.WaitFor("Save to")
	tm.WaitFor("exports/Note.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	tm.WaitFor("Open or Copy Path")
	page := exportRead(t, tm, "exports/Note.html")
	exportExpect(t, page, "color-scheme:light", "--bg:#ffffff;", `<a class="wikilink" href="Roadmap.html">the plan</a>`)
	runFromPalette(tm, "Run Last Notification Action")
	tm.WaitFor("Exported Note.html")
	tm.Type("copy")
	tm.WaitFor("Copy Path")
	tm.Press("enter")
	tm.ExpectClipboard(filepath.ToSlash(filepath.Join(ujRealDir(t, dir), "exports", "Note.html")))

	ujExportChoose(tm, "2", "exports/Note.html")
	tm.WaitFor("Replace File?")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	page = exportRead(t, tm, "exports/Note.html")
	exportExpect(t, page, `<meta name="mdo-theme" content="trans-dark">`, "color-scheme:dark")

	ujExportChoose(tm, "3", "exports/Note.html")
	tm.WaitFor("Replace File?")
	tm.Press("enter")
	waitFile(tm, filepath.Join(dir, "exports", "Note.html"), `content="neutral"`)
	page = exportRead(t, tm, "exports/Note.html")
	exportExpect(t, page, "color-scheme:light", "--bg:#ffffff;")
	if strings.Contains(page, `<span style="background`) {
		t.Errorf("the neutral page still has the theme stripes")
	}
}

func TestUJExportMirrorsTheNoteFolderAndKeepsPictures(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"trip/Day.md":  "# Day\n\n![sea](sea.png)\n\nSee [[Roadmap]].\n",
		"trip/sea.png": ujPNG(t),
	})
	tm := exportStart(t, harness.Launch{Dir: dir}, "trip/Day.md")
	runFromPalette(tm, "Export as HTML")
	tm.WaitFor("exports/trip/Day.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	page := exportRead(t, tm, "exports/trip/Day.html")
	exportExpect(t, page, `src="../../trip/sea.png"`, `href="../Roadmap.html"`)
}

func TestUJExportReplaceKeepsCancelDefaultOutsideExports(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote, "Other.html": "keep me"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	qaExportPrompt(tm, "Export as HTML", "Other")
	tm.Press("enter")
	tm.WaitFor("Replace File?")
	tm.Press("enter")
	tm.WaitFor("Export cancelled")
	if got := harness.ReadFile(t, filepath.Join(dir, "Other.html")); got != "keep me" {
		t.Fatalf("Enter replaced a file that is not an export: %q", got)
	}
}

func TestUJExportExpandsEmbeddedNotes(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Book.md":        "# Book\n\n![[Chapter One]]\n\n```\n![[Chapter Two]]\n```\n\n![[Loop]]\n",
		"Chapter One.md": "---\ntitle: Ignored\n---\n## One\n\nFirst chapter text.\n\n![[Chapter Two]]\n",
		"Chapter Two.md": "## Two\n\nSecond chapter text.\n",
		"Loop.md":        "Loop text.\n\n![[Loop]]\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Book.md")
	runFromPalette(tm, "Export as HTML")
	tm.WaitFor("exports/Book.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	page := exportRead(t, tm, "exports/Book.html")
	exportExpect(t, page, `<h2 id="one">One</h2>`, "<p>First chapter text.</p>", `<h2 id="two">Two</h2>`,
		"<p>Second chapter text.</p>", "![[Chapter Two]]", "<p>Loop text.</p>", `class="wikilink"`)
	if strings.Contains(page, "Ignored") {
		t.Errorf("the embedded note's front matter leaked into the page")
	}
	if n := strings.Count(page, "Loop text."); n != 1 {
		t.Errorf("the self-embedding note appears %d times, want it expanded once and then left as a link", n)
	}
	exportExpect(t, page, `href="Loop.html">Loop</a>`)
}

func TestUJCompileFolderInTreeOrderWithPageBreaks(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"book/Chapter 10.md": "## Ten\n\nTenth text.\n",
		"book/Chapter 2.md":  "## Two\n\nSecond text.\n",
		"book/Chapter 1.md":  "---\ntitle: First\n---\n## One\n\nFirst text.\n",
	})
	tm := exportStart(t, harness.Launch{Dir: dir}, "book/Chapter 1.md")
	runFromPalette(tm, "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("enter")
	tm.WaitFor("Enter choose format")
	tm.Press("enter")
	tm.WaitFor("HTML, print-friendly light")
	tm.Press("1")
	tm.WaitFor("exports/book.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	page := exportRead(t, tm, "exports/book.html")
	exportExpect(t, page, "<title>book</title>")
	first, second, tenth := strings.Index(page, "First text."), strings.Index(page, "Second text."), strings.Index(page, "Tenth text.")
	if first < 0 || !(first < second && second < tenth) {
		t.Errorf("chapters out of order: 1@%d 2@%d 10@%d", first, second, tenth)
	}
	if n := strings.Count(page, `<div class="page-break"></div>`); n != 2 {
		t.Errorf("%d page breaks, want 2", n)
	}
	exportExpect(t, page, "break-before:page")

	if exportChrome() == "" {
		return
	}
	runFromPalette(tm, "Compile Folder…")
	tm.WaitFor("Folder to compile")
	tm.Press("enter")
	tm.WaitFor("Enter choose format")
	tm.Press("enter")
	tm.WaitFor("HTML, print-friendly light")
	tm.Press("5")
	tm.WaitFor("exports/book.pdf")
	tm.Press("enter")
	pdf := filepath.Join(dir, "exports", "book.pdf")
	tm.WaitForFunc("book.pdf to be written", func(*rig.Screen) bool {
		info, err := os.Stat(pdf)
		return err == nil && info.Size() > 0
	}, 90*time.Second)
	tm.WaitFor("book.pdf", 90*time.Second)
	data, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("book.pdf is not a PDF")
	}
	if pages := len(regexp.MustCompile(`/Type\s*/Page\b`).FindAll(data, -1)); pages != 3 {
		t.Errorf("the compiled PDF has %d pages, want 3", pages)
	}
}

func TestUJExportKeepLineBreaksFromTheChooser(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Invoice.md": "# Invoice\n\nBill to:\nAcme Corp\n1 Main St\n"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Invoice.md")
	exportOpenChooser(tm)
	tm.WaitFor("Keep line breaks: off")
	tm.Press("b")
	tm.WaitFor("Keep line breaks: on")
	tm.Press("1")
	tm.WaitFor("exports/Invoice.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	page := exportRead(t, tm, "exports/Invoice.html")
	exportExpect(t, page, "<p>Bill to:<br>\nAcme Corp<br>\n1 Main St</p>")
	if !strings.Contains(configFile(t, tm), "line_breaks = true") {
		t.Errorf("the choice was not remembered:\n%s", configFile(t, tm))
	}
}

func TestUJExportEmbedFromAnotherFolderKeepsItsPicturesAndLinks(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Book.md":          "# Book\n\n![[One]]\n",
		"chapters/One.md":  "## One\n\n![fig](fig.png)\n\nOn to [the next](Two.md).\n",
		"chapters/Two.md":  "## Two\n",
		"chapters/fig.png": ujPNG(t),
	})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Book.md")
	runFromPalette(tm, "Export as HTML")
	tm.WaitFor("exports/Book.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	page := exportRead(t, tm, "exports/Book.html")
	exportExpect(t, page, `src="../chapters/fig.png"`, `<a href="chapters/Two.html">the next</a>`)
}

func TestUJQuickOpenLeavesExportsOut(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Zebra.md": "# Zebra\n", "exports/Zebra.html": "<p>old</p>"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "README.md")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("zebra")
	tm.WaitFor("Zebra.md")
	tm.WaitStable(300 * time.Millisecond)
	tm.ExpectNoText("Zebra.html")
}
