package texmath

import "testing"

func TestUJUnicodeReadsLikeTheFormula(t *testing.T) {
	for tex, want := range map[string]string{
		`\frac{1}{2}`:      "½",
		`E = mc^2`:         "E = mc²",
		`x_{i+1}`:          "xᵢ₊₁",
		`\alpha \le \beta`: "α ≤ β",
		`\frac{a+b}{c}`:    "(a+b)/c",
		`\sqrt{x}`:         "√x",
		`\sqrt{x+1}`:       "√(x+1)",
		`\sum_{i=1}^{n} i`: "∑ᵢ₌₁ⁿ i",
		`\text{if } x > 0`: "if x > 0",
		`\sin \theta`:      "sin θ",
		`\left( x \right)`: "( x )",
		`e^{i\pi}`:         "e^(iπ)",
		`\unknowncmd x`:    `\unknowncmd x`,
	} {
		if got := Unicode(tex); got != want {
			t.Errorf("Unicode(%q) = %q, want %q", tex, got, want)
		}
	}
}
