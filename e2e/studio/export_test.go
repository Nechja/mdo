package studio

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const exportNote = `# Export Me

Some **bold** text with a note[^n] and [[Roadmap|the plan]].

- [x] done
- [ ] open

[^n]: A footnote.
`

func exportTheme(id string) string {
	return "theme = \"" + id + "\"\n\n[ui]\nreduced_motion = true\n"
}

const exportPixelNote = "# Art\n\n```pixels\nsize: 4x2\npalette:\n  .: transparent\n  a: #ff0000\n---\naa..\n.aa.\n```\n"

func exportStart(t testing.TB, l harness.Launch, file string) *rig.Term {
	t.Helper()
	l.Args = []string{".", file}
	tm := start(t, l)
	tm.WaitFor(filepath.Base(file))
	return tm
}

func exportOpenChooser(tm *rig.Term) {
	runFromPalette(tm, "Export…")
	tm.WaitFor("HTML, print-friendly light")
}

func exportAccept(tm *rig.Term, prompt, wantPath string) {
	tm.WaitFor(prompt)
	tm.WaitFor(wantPath)
	tm.Press("enter")
	tm.WaitFor("Exported to")
}

func exportRead(t testing.TB, tm *rig.Term, rel string) string {
	t.Helper()
	path := filepath.Join(tm.Dir(), rel)
	waitFile(tm, path, "")
	return harness.ReadFile(t, path)
}

func exportExpect(t testing.TB, page string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(page, want) {
			t.Errorf("the export does not contain %q", want)
		}
	}
	if t.Failed() {
		t.Logf("export:\n%s", page)
	}
}

func exportAbsent(t testing.TB, tm *rig.Term, rel string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(tm.Dir(), rel)); err == nil {
		t.Fatalf("%s should not have been written", rel)
	}
}

func exportVariable(t testing.TB, page, name string) string {
	t.Helper()
	m := regexp.MustCompile(`--` + regexp.QuoteMeta(name) + `:(#[0-9a-f]{6});`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("the stylesheet has no --%s variable", name)
	}
	return m[1]
}

func exportChrome() string {
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func exportScreenshot(t testing.TB, tm *rig.Term, rel, name string) {
	t.Helper()
	chrome := exportChrome()
	if os.Getenv("MDO_SNAPSHOTS") == "" || chrome == "" {
		return
	}
	out := filepath.Join(tm.ArtifactDir(), name+".png")
	os.MkdirAll(filepath.Dir(out), 0o755)
	cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--hide-scrollbars", "--user-data-dir="+t.TempDir(),
		"--screenshot="+out, "--window-size=1000,1500", "file://"+filepath.Join(tm.Dir(), rel))
	if err := cmd.Run(); err != nil {
		t.Logf("chrome screenshot: %v", err)
		return
	}
	t.Logf("browser screenshot: %s", out)
}

func TestExportHTMLFromFileMenuFollowsTheCurrentTheme(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Config: exportTheme("trans-dark")}, "README.md")
	th := builtinTheme("trans-dark")
	clickMenu(t, tm, "File")
	tm.WaitFor("Export As")
	tm.ClickText("Export…")
	tm.WaitFor("Export README.md")
	tm.WaitFor("Slides (PDF)")
	tm.Press("down", "down", "down")
	tm.WaitFor("One self-contained file styled with " + th.Name)
	tm.SnapshotPNG("chooser-dark")
	tm.Press("enter")
	tm.WaitFor("Export as HTML in App Theme")
	tm.SnapshotPNG("prompt-dark")
	exportAccept(tm, "Save to", "exports/README.html")
	tm.SnapshotPNG("toast-dark")
	page := exportRead(t, tm, "exports/README.html")
	exportScreenshot(t, tm, "exports/README.html", "page-trans-dark")

	exportExpect(t, page,
		"<!DOCTYPE html>", "<title>Sample Vault</title>", `<meta name="mdo-theme" content="trans-dark">`,
		`<p class="doc-title">Sample Vault</p>`,
		`<h1 id="markdown-office-sample-vault">Markdown Office sample vault</h1>`,
		`<h2 id="tasks">Tasks</h2>`, `<h3 id="a-table">A table</h3>`, `<h6 id="smallest-heading">Smallest heading</h6>`,
		`<strong><em>bold italic</em></strong>`, `<del>strikethrough</del>`, `<mark>highlight</mark>`, `<code>inline code</code>`,
		`<a href="https://example.com" title="Example">regular link</a>`,
		`<a class="wikilink" href="Roadmap.html">Roadmap</a>`,
		`<a class="wikilink" href="projects/Budget.html">the budget</a>`,
		`<span class="wikilink broken" title="Note not found">Nowhere</span>`,
		`<li class="task done"><input type="checkbox" disabled checked><span class="task-text">Write the shell</span></li>`,
		`<span class="tag">#todo</span>`, "<ol>\n<li>Cake</li>\n<li>More cake</li>\n</ol>",
		"<blockquote>\n<p>A quote with <strong>bold</strong> inside.",
		`<aside class="callout callout-note">`, `<p class="callout-title">Callout title</p>`,
		`<th class="al">Item</th><th class="ar">Qty</th><th class="ar">Price</th>`, `<td class="ar">4.50</td>`,
		`<pre class="code" data-lang="go"><code><span class="k">package</span>`, `<span class="k">func</span>`,
		`<span class="s">&#34;hello, 世界&#34;</span>`, `<span class="c">// greet</span>`,
		`data-lang="python"`, "<hr>",
	)
	for name, role := range map[string]theme.Role{
		"h1": theme.MDHeading1, "h2": theme.MDHeading2, "text": theme.Text, "link": theme.MDLinkText,
		"code-k": theme.CodeKeyword, "code-s": theme.CodeString, "code-c": theme.CodeComment,
	} {
		if got, want := exportVariable(t, page, name), th.Style(role).FG.Hex(); got != want {
			t.Errorf("--%s is %s, the theme says %s", name, got, want)
		}
	}
	if got, want := exportVariable(t, page, "bg"), th.Style(theme.EditorBG).BG.Hex(); got != want {
		t.Errorf("--bg is %s, the theme says %s", got, want)
	}
	for _, stripe := range th.Stripes() {
		exportExpect(t, page, `<span style="background:`+stripe.Hex())
	}
	if strings.Contains(page, "<script") || strings.Contains(page, `<link `) || strings.Contains(page, "@import") {
		t.Error("the page is not self-contained")
	}
	if strings.Contains(harness.ReadFile(t, filepath.Join(tm.Dir(), "README.md")), "<h1") {
		t.Error("exporting changed the document")
	}
	tm.ExpectNoText("●")
}

func TestExportTablesShowComputedValuesAndRelativeLinks(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{}, "projects/Budget.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/projects/Budget.html")
	page := exportRead(t, tm, "exports/projects/Budget.html")
	exportExpect(t, page,
		`<td class="computed" title="=B2-C2">400</td>`, `<td class="computed" title="=B3-C3">560</td>`,
		`<td class="computed" title="=SUM(D2:D3)">960</td>`, `<td class="ar">1200</td>`,
		`<a class="wikilink" href="../Roadmap.html">Roadmap</a>`, "<title>Budget</title>",
	)
	if strings.Contains(page, "=B2-C2</td>") || strings.Contains(page, "SUM(D2:D3)</td>") {
		t.Error("formulas leaked into the table instead of their values")
	}
}

func TestExportLinkExtensionOptionKeepsMarkdownTargets(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Config: "[plugins.export]\nlink_extension = \"md\"\n"}, "projects/Budget.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/projects/Budget.html")
	exportExpect(t, exportRead(t, tm, "exports/projects/Budget.html"), `<a class="wikilink" href="../../Roadmap.md">Roadmap</a>`)
}

func TestExportPixelsBlocksBecomePNGDataURIs(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Art.md": exportPixelNote})
	tm := exportStart(t, harness.Launch{Dir: dir, Config: "[plugins.export]\npixel_scale = 5\n"}, "Art.md")
	exportOpenChooser(tm)
	tm.Press("1")
	exportAccept(tm, "Save to", "exports/Art.html")
	page := exportRead(t, tm, "exports/Art.html")
	m := regexp.MustCompile(`<img alt="Pixel art, 4×2" width="\d+" height="\d+" src="data:image/png;base64,([A-Za-z0-9+/=]+)">`).FindStringSubmatch(page)
	if m == nil {
		t.Fatalf("no pixel art image in the export:\n%s", page)
	}
	raw, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("the data URI is not a PNG: %v", err)
	}
	if size := img.Bounds().Size(); size.X != 20 || size.Y != 10 {
		t.Fatalf("the PNG is %dx%d, want 20x10", size.X, size.Y)
	}
	r, g, b, a := img.At(0, 0).RGBA()
	if r>>8 != 0xff || g != 0 || b != 0 || a>>8 != 0xff {
		t.Fatalf("the first pixel is not the palette red: %d %d %d %d", r>>8, g>>8, b>>8, a>>8)
	}
	exportScreenshot(t, tm, "exports/Art.html", "page-pixels")
}

func TestExportPlainTextIsStrippedAndWrappedAtTheConfiguredWidth(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Config: "[plugins.export]\nwrap = 40\n"}, "README.md")
	exportOpenChooser(tm)
	tm.Press("down", "down", "down", "down", "down")
	tm.WaitFor("Markup stripped, wrapped at 40 columns.")
	tm.Press("enter")
	exportAccept(tm, "Export as Plain Text", "exports/README.txt")
	text := exportRead(t, tm, "exports/README.txt")
	exportExpect(t, text,
		"Markdown Office sample vault\n", "Welcome to the sample vault. It", "- [x] Write the shell\n", "  1. Cake\n",
		"> A quote with bold inside. Second line\n> of the quote.\n", "> NOTE: Callout title\n",
		"Item          Qty  Price\n", "Notebook        2   4.50\n", "    func main() {\n",
		"(https://example.com)",
	)
	for _, line := range strings.Split(text, "\n") {
		if n := len([]rune(line)); n > 40 && !strings.HasPrefix(line, "    ") {
			t.Errorf("line is %d wide: %q", n, line)
		}
	}
	prose := regexp.MustCompile(`(?m)^ *[=.-]+$`).ReplaceAllString(text, "")
	for _, markup := range []string{"**", "~~", "==", "[[", "```", "title: Sample Vault", "# Markdown"} {
		if strings.Contains(prose, markup) {
			t.Errorf("markup %q survived in the plain text", markup)
		}
	}
}

func TestExportCopiesHTMLAndPlainTextToTheClipboard(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Dir: vaultWith(t, map[string]string{"Note.md": exportNote})}, "Note.md")
	exportOpenChooser(tm)
	tm.Press("6")
	tm.WaitFor("Copied Note as HTML")
	tm.ExpectClipboard("<h1 id=\"export-me\">Export Me</h1>\n" +
		"<p>Some <strong>bold</strong> text with a note<sup class=\"fn\"><a id=\"fnref-1\" href=\"#fn-1\">1</a></sup> and <a class=\"wikilink\" href=\"Roadmap.html\">the plan</a>.</p>\n" +
		"<ul>\n<li class=\"task done\"><input type=\"checkbox\" disabled checked><span class=\"task-text\">done</span></li>\n" +
		"<li class=\"task\"><input type=\"checkbox\" disabled><span class=\"task-text\">open</span></li>\n</ul>\n" +
		"<section class=\"footnotes\">\n<ol>\n<li id=\"fn-1\">A footnote.<a class=\"back\" href=\"#fnref-1\" aria-label=\"Back to text\">↩</a></li>\n</ol>\n</section>\n")
	clickMenu(t, tm, "File")
	tm.WaitFor("Export As")
	tm.ClickText("Export As")
	tm.WaitFor("Copy as Plain Text")
	tm.SnapshotPNG("file-menu")
	tm.ClickText("Copy as Plain Text")
	tm.WaitFor("Copied Note as plain text")
	tm.ExpectClipboard("Export Me\n=========\n\nSome bold text with a note[1] and the plan.\n\n- [x] done\n- [ ] open\n\n------------\n[1] A footnote.\n")
	exportAbsent(t, tm, "Note.html")
	exportAbsent(t, tm, "Note.txt")
	exportAbsent(t, tm, "exports")
}

func TestExportAsksBeforeReplacingAndEveryCancelLeavesTheDiskAlone(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote, "Note.html": "precious"})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	target := filepath.Join(dir, "Note.html")

	exportOpenChooser(tm)
	tm.Press("esc")
	tm.WaitGone("HTML, print-friendly light")

	exportOpenChooser(tm)
	tm.Press("enter")
	tm.WaitFor("Save to")
	tm.Press("esc")
	tm.WaitGone("Save to")
	tm.WaitFor("Export cancelled")

	qaExportPrompt(tm, "Export as HTML", "Note.html")
	tm.Press("enter")
	tm.WaitFor("Note.html already exists")
	tm.SnapshotPNG("replace")
	tm.Press("enter")
	tm.WaitGone("already exists")
	if got := harness.ReadFile(t, target); got != "precious" {
		t.Fatalf("Cancel replaced the file: %q", got)
	}

	qaExportPrompt(tm, "Export as HTML", "Note.html")
	tm.Press("enter")
	tm.WaitFor("Note.html already exists")
	tm.Press("esc")
	tm.WaitGone("already exists")
	if got := harness.ReadFile(t, target); got != "precious" {
		t.Fatalf("Esc replaced the file: %q", got)
	}

	qaExportPrompt(tm, "Export as HTML", "Note.html")
	tm.Press("enter")
	tm.WaitFor("Note.html already exists")
	buttons := tm.Screen().FindAll("Replace")
	last := buttons[len(buttons)-1]
	tm.Click(last.X+1, last.Y)
	tm.WaitFor("Exported to")
	waitFile(tm, target, "<h1 id=\"export-me\">")
}

func TestExportPathPromptValidatesAndAcceptsOtherLocations(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	outside := t.TempDir()
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	runFromPalette(tm, "Export as HTML")
	tm.WaitFor("Save to")
	tm.Press("ctrl+a", "backspace")
	tm.WaitFor("Enter a file name")
	tm.Press("enter")
	tm.WaitFor("Enter a file name")
	tm.Type("missing/out.html")
	tm.WaitFor("The folder missing does not exist")
	tm.Press("ctrl+a")
	tm.Type("Note.md")
	tm.WaitFor("That would overwrite the document itself")
	tm.Press("ctrl+a")
	tm.Type("projects")
	tm.WaitFor("That is a folder")
	tm.Press("enter")
	tm.WaitFor("That is a folder")
	tm.Press("ctrl+a")
	tm.Type("projects/copy")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	waitFile(tm, filepath.Join(dir, "projects", "copy.html"), "Export Me")

	runFromPalette(tm, "Export as Plain Text")
	tm.WaitFor("Save to")
	tm.Press("ctrl+a")
	tm.Type(filepath.Join(outside, "elsewhere.txt"))
	tm.Press("enter")
	tm.WaitFor("Exported to")
	waitFile(tm, filepath.Join(outside, "elsewhere.txt"), "Export Me")
}

func TestExportPrintFriendlyUsesTheLightCounterpartOnWhite(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Config: exportTheme("lesbian-dark")}, "README.md")
	exportOpenChooser(tm)
	tm.Press("3")
	exportAccept(tm, "Export as HTML", "exports/README.html")
	page := exportRead(t, tm, "exports/README.html")
	exportScreenshot(t, tm, "exports/README.html", "page-print")
	exportExpect(t, page, `<meta name="mdo-theme" content="lesbian-light">`, "--bg:#ffffff;", "color-scheme:light")
	white := theme.MustHex("#ffffff")
	for _, name := range []string{"text", "h1", "h3", "link", "muted", "table-head"} {
		c, err := theme.Hex(exportVariable(t, page, name))
		if err != nil {
			t.Fatal(err)
		}
		if ratio := theme.Contrast(c, white); ratio < 4.45 {
			t.Errorf("--%s has contrast %.2f on white paper", name, ratio)
		}
	}
	for _, stripe := range builtinTheme("lesbian-light").Stripes() {
		exportExpect(t, page, `<span style="background:`+stripe.Hex())
	}
}

func TestExportPDFThroughTheBrowser(t *testing.T) {
	if exportChrome() == "" {
		t.Skip("no Chrome or Chromium on PATH")
	}
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Note.md": exportNote})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Note.md")
	exportOpenChooser(tm)
	tm.Press("down", "down", "down", "down")
	tm.WaitFor("Printed to PDF by a headless browser.")
	tm.Press("enter")
	tm.WaitFor("Export as PDF")
	tm.WaitFor("exports/Note.pdf")
	tm.Press("enter")
	tm.WaitFor("Exported to", 90*time.Second)
	data, err := os.ReadFile(filepath.Join(dir, "exports", "Note.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || len(data) < 1000 {
		t.Fatalf("Note.pdf is not a PDF (%d bytes)", len(data))
	}
}

func TestExportPDFIsDisabledWithAHintWhenNoBrowserIsInstalled(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Env: []string{"PATH=" + t.TempDir()}}, "README.md")
	th := builtinTheme(theme.DefaultID)
	exportOpenChooser(tm)
	scr := tm.WaitFor("needs Chrome")
	x, y := find(t, scr, "PDF (via browser)")
	tm.ExpectCellFg(x, y, rigColor(th.Style(theme.MenuItemDisabled).FG))
	sx, sy := find(t, scr, "Slides (PDF)")
	tm.ExpectCellFg(sx, sy, rigColor(th.Style(theme.MenuItemDisabled).FG))
	tm.Press("7")
	scr = tm.WaitFor("PDF needs Chrome or Chromium on your PATH.")
	tm.SnapshotPNG("pdf-disabled")
	wx, wy := find(t, scr, "PDF needs Chrome")
	tm.ExpectCellFg(wx, wy, rigColor(th.Style(theme.GutterWarning).FG))
	tm.Press("enter")
	tm.Click(x+2, y)
	tm.WaitFor("PDF needs Chrome or Chromium on your PATH.")
	tm.ExpectNoText("Save to")
	tm.Press("esc")
	tm.WaitGone("needs Chrome")

	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Export as P")
	tm.WaitFor("Export as Plain Text")
	tm.ExpectNoText("Export as PDF")
	tm.Press("esc")
	exportAbsent(t, tm, "exports/README.pdf")
}

func TestExportChooserWorksWithTheMouseInALightTheme(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Config: exportTheme("nonbinary-light")}, "README.md")
	th := builtinTheme("nonbinary-light")
	exportOpenChooser(tm)
	tm.Press("down", "down")
	scr := tm.WaitFor("One file in light colours on white paper.")
	tm.SnapshotPNG("chooser-light")
	x, y := find(t, scr, "HTML, print-friendly light")
	tm.ExpectCellBg(x, y, rigColor(th.Style(theme.PickerItemSelected).BG))
	tm.ExpectCellFg(x, y, rigColor(th.Style(theme.PickerItemSelected).FG))
	px, py := find(t, scr, "Plain text")
	tm.ExpectCellBg(px, py, rigColor(th.Style(theme.PickerItem).BG))
	tm.Click(px+1, py)
	tm.WaitFor("Export as Plain Text")
	tm.SnapshotPNG("prompt-light")
	exportAccept(tm, "Save to", "exports/README.txt")
	tm.SnapshotPNG("toast-light")
	exportExpect(t, exportRead(t, tm, "exports/README.txt"), "Markdown Office sample vault")

	runFromPalette(tm, "Export as HTML in App Theme")
	exportAccept(tm, "Save to", "exports/README.html")
	page := exportRead(t, tm, "exports/README.html")
	exportScreenshot(t, tm, "exports/README.html", "page-nonbinary-light")
	if got, want := exportVariable(t, page, "bg"), th.Style(theme.EditorBG).BG.Hex(); got != want {
		t.Errorf("--bg is %s, the light theme says %s", got, want)
	}
	exportExpect(t, page, "color-scheme:light")
}

func TestExportChooserFitsATinyTerminalSurvivesResizeAndASCIIIcons(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{Cols: 60, Rows: 16, Env: []string{"MDO_ICONS=ascii"}}, "README.md")
	exportOpenChooser(tm)
	tm.Press("down", "down")
	labels := []string{"1  Slides (PDF)", "2  Slides (HTML)", "3  HTML, print-friendly light", "4  HTML in app theme", "5  HTML, neutral black on white", "6  Plain text", "7  PDF (via browser)", "8  Copy as HTML", "One file in light colours", "b  Keep line breaks: off", "Enter export . 1-9 quick pick . Esc cancel"}
	for _, label := range labels {
		tm.WaitFor(label)
	}
	tm.SnapshotPNG("tiny")
	bx, by := find(t, tm.Screen(), "Export README.md")
	for _, line := range tm.Screen().Region(bx-3, by, 58, 10).Lines() {
		for _, r := range line {
			if r > 0x7f && !strings.ContainsRune("─│╭╮╰╯…▐", r) {
				t.Fatalf("non-ASCII glyph %q with ascii icons: %q", r, line)
			}
		}
	}
	tm.Resize(100, 30)
	for _, label := range append(labels, "9  Copy as plain text") {
		tm.WaitFor(label)
	}
	tm.Resize(60, 16)
	tm.WaitFor("8  Copy as HTML")
	tm.Press("down", "down", "down", "enter")
	tm.WaitFor("Save to")
	tm.Resize(44, 12)
	tm.WaitFor("README.txt")
	tm.SnapshotPNG("tiny-prompt")
	tm.Resize(60, 16)
	exportAccept(tm, "Save to", "exports/README.txt")
	exportExpect(t, exportRead(t, tm, "exports/README.txt"), "Markdown Office sample vault")
}

func TestExportUntitledUnsavedAndEmptyDocuments(t *testing.T) {
	t.Parallel()
	tm := exportStart(t, harness.Launch{}, "README.md")
	tm.Press("ctrl+n")
	tm.WaitFor("Untitled")
	exportOpenChooser(tm)
	tm.Press("7")
	tm.WaitFor("The document is empty; nothing was copied")
	tm.Type("# Fresh\n\nNot saved *yet*.")
	tm.WaitFor("Not saved")
	exportOpenChooser(tm)
	tm.Press("1")
	tm.WaitFor("Save to")
	tm.WaitFor("exports/Untitled.html")
	tm.Press("enter")
	tm.WaitFor("Exported to")
	exportExpect(t, exportRead(t, tm, "exports/Untitled.html"), `<h1 id="fresh">Fresh</h1>`, "<p>Not saved <em>yet</em>.</p>", "<title>Fresh</title>")
	tm.Press("ctrl+z")
	tm.WaitGone("yet")
}

func TestExportIsUnavailableWithoutADocument(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Empty: true})
	th := builtinTheme(theme.DefaultID)
	tm.WaitFor("File")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Export")
	tm.WaitFor("Export")
	tm.ExpectNoText("Export…")
	tm.ExpectNoText("Copy as HTML")
	tm.Press("esc")
	tm.WaitGone("─ Command Palette ─")
	clickMenu(t, tm, "File")
	scr := tm.WaitFor("Export As")
	x, y := find(t, scr, "Export…")
	tm.ExpectCellFg(x, y, rigColor(th.Style(theme.MenuItemDisabled).FG))
	tm.Click(x, y)
	tm.ExpectNoText("HTML, print-friendly light")
}
