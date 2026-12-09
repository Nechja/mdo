package studio

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

const ujMathNote = `# Chapter 2

The energy is $E = mc^2$ and costs $5 or $10.

$$
\sum_{i=1}^{n} \frac{1}{i^2} \le \frac{\pi^2}{6}
$$

Escaped \$x$ and code ` + "`$y$`" + ` and $\text{</math><script>alert(1)</script>}$.
`

func TestUJMathExportsAsMathMLAndKeepsTeXInText(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Thesis.md": ujMathNote})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Thesis.md")
	runFromPalette(tm, "Export as HTML")
	exportAccept(tm, "Save to", "exports/Thesis.html")
	page := exportRead(t, tm, "exports/Thesis.html")
	exportExpect(t, page,
		"The energy is <math><semantics><mrow><mi>E</mi><mo>=</mo>",
		"costs $5 or $10.",
		`<math display="block"><semantics>`, "<munderover>", "<mfrac>",
		"Escaped $x$ and code <code>$y$</code>",
		"&lt;/math&gt;&lt;script&gt;",
	)
	if strings.Contains(page, "<script") {
		t.Error("TeX in the note became a live script")
	}

	runFromPalette(tm, "Export as Plain Text")
	exportAccept(tm, "Save to", "exports/Thesis.txt")
	text := exportRead(t, tm, "exports/Thesis.txt")
	exportExpect(t, text, "The energy is $E = mc^2$", "$$\n\\sum_{i=1}^{n} \\frac{1}{i^2} \\le \\frac{\\pi^2}{6}\n$$")
}

func TestUJMathExportsToPDFThroughTheBrowser(t *testing.T) {
	if exportChrome() == "" {
		t.Skip("no Chrome or Chromium on PATH")
	}
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Thesis.md": ujMathNote})
	tm := exportStart(t, harness.Launch{Dir: dir}, "Thesis.md")
	runFromPalette(tm, "Export as PDF (via Browser)")
	tm.WaitFor("exports/Thesis.pdf")
	tm.Press("enter")
	tm.WaitFor("Exported to", 90*time.Second)
	data, err := os.ReadFile(filepath.Join(dir, "exports", "Thesis.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) || len(data) < 1000 {
		t.Fatalf("Thesis.pdf is not a PDF (%d bytes)", len(data))
	}
}
