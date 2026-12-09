package slide

import (
	"strings"
	"testing"
)

func TestUJPresenterDrawsMathAsUnicode(t *testing.T) {
	_, page := render(t, "## Energy\n\nHalf is $\\frac{1}{2}$ and $E = mc^2$ with $\\alpha \\le \\beta$.\n\n$$\n\\sum_{i=1}^{n} \\frac{a+b}{c} \\le \\sqrt{x}\n$$\n", 0, 80, 20)
	text := page.Text(0)
	for _, want := range []string{"½", "E = mc²", "α ≤ β", "∑", "(a+b)/c", "√x"} {
		if !strings.Contains(text, want) {
			t.Errorf("the slide lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, `\frac`) || strings.Contains(text, `\alpha`) || strings.Contains(text, "^") {
		t.Errorf("raw TeX shows on the slide:\n%s", text)
	}
}
