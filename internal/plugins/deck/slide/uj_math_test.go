package slide

import (
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func TestUJSlideMathExportsAsMathML(t *testing.T) {
	d := deckOf("## Energy\n\nRest energy $E = mc^2$ of a body.\n\n$$\n\\frac{a}{b} < \\text{</math><script>}\n$$\n")
	out := ExportHTML(d, theme.NewRegistry().GetOrDefault("rainbow-light"), "deck")
	for _, want := range []string{
		"<math><semantics><mrow><mi>E</mi><mo>=</mo><mi>m</mi><msup><mi>c</mi><mn>2</mn></msup></mrow>",
		`<div class="math center"><math display="block">`, "<mfrac>", "&lt;/math&gt;&lt;script&gt;", ".tex-unknown{color:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("slide HTML is missing %q", want)
		}
	}
	if strings.Contains(out, "$E") || strings.Contains(out, "</math><script>") {
		t.Error("TeX source leaked as markup or dollars")
	}
}
