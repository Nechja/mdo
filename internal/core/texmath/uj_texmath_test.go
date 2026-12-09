package texmath

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

func body(t *testing.T, tex string) string {
	t.Helper()
	out := MathML(tex, false)
	start := strings.Index(out, "<semantics>") + len("<semantics>")
	end := strings.Index(out, `<annotation encoding="application/x-tex">`)
	if start < len("<semantics>") || end < start {
		t.Fatalf("%q: no semantics wrapper in %s", tex, out)
	}
	return out[start:end]
}

func TestConvertsTheCommonSubset(t *testing.T) {
	cases := []struct {
		tex   string
		wants []string
	}{
		{`x`, []string{"<mi>x</mi>"}},
		{`3.14 + 42`, []string{"<mn>3.14</mn>", "<mo>+</mo>", "<mn>42</mn>"}},
		{`a - b`, []string{"<mo>−</mo>"}},
		{`E = mc^2`, []string{"<mi>E</mi><mo>=</mo><mi>m</mi><msup><mi>c</mi><mn>2</mn></msup>"}},
		{`x_i^2`, []string{"<msubsup><mi>x</mi><mi>i</mi><mn>2</mn></msubsup>"}},
		{`x^2_i`, []string{"<msubsup><mi>x</mi><mi>i</mi><mn>2</mn></msubsup>"}},
		{`x^{n+1}`, []string{"<msup><mi>x</mi><mrow><mi>n</mi><mo>+</mo><mn>1</mn></mrow></msup>"}},
		{`x^23`, []string{"<msup><mi>x</mi><mn>2</mn></msup><mn>3</mn>"}},
		{`f'(x)`, []string{"<msup><mi>f</mi><mo>′</mo></msup>"}},
		{`\frac{a}{b}`, []string{"<mfrac><mrow><mi>a</mi></mrow><mrow><mi>b</mi></mrow></mfrac>"}},
		{`\frac12`, []string{"<mfrac><mn>1</mn><mn>2</mn></mfrac>"}},
		{`\dfrac{1}{2}`, []string{`<mrow displaystyle="true"><mfrac>`}},
		{`\sqrt{x}`, []string{"<msqrt><mrow><mi>x</mi></mrow></msqrt>"}},
		{`\sqrt[3]{x}`, []string{"<mroot><mrow><mi>x</mi></mrow><mrow><mn>3</mn></mrow></mroot>"}},
		{`\sum_{i=1}^{n} i`, []string{`<munderover><mo largeop="true" movablelimits="true">∑</mo><mrow><mi>i</mi><mo>=</mo><mn>1</mn></mrow><mrow><mi>n</mi></mrow></munderover>`}},
		{`\prod_k`, []string{`<munder><mo largeop="true" movablelimits="true">∏</mo><mi>k</mi></munder>`}},
		{`\int_0^\infty`, []string{`<msubsup><mo largeop="true">∫</mo><mn>0</mn><mi mathvariant="normal">∞</mi></msubsup>`}},
		{`\int\limits_0^1`, []string{`<munderover><mo largeop="true">∫</mo>`}},
		{`\lim_{n \to \infty} a_n`, []string{`<munder><mo movablelimits="true" form="prefix" lspace="0" rspace="0.1667em">lim</mo>`, "<mo>→</mo>"}},
		{`\alpha + \Omega`, []string{"<mi>α</mi>", `<mi mathvariant="normal">Ω</mi>`}},
		{`\varepsilon \epsilon \varphi \phi`, []string{"<mi>ε</mi>", "<mi>ϵ</mi>", "<mi>φ</mi>", "<mi>ϕ</mi>"}},
		{`a \le b \ge c \ne d \approx e`, []string{"<mo>≤</mo>", "<mo>≥</mo>", "<mo>≠</mo>", "<mo>≈</mo>"}},
		{`\pm \times \cdot \in \forall \exists \to \rightarrow`, []string{"<mo>±</mo>", "<mo>×</mo>", "<mo>⋅</mo>", "<mo>∈</mo>", "<mo>∀</mo>", "<mo>∃</mo>", "<mo>→</mo><mo>→</mo>"}},
		{`\partial \nabla \infty`, []string{`<mi mathvariant="normal">∂</mi>`, `<mi mathvariant="normal">∇</mi>`}},
		{`\left( \frac{1}{2} \right)`, []string{`<mo fence="true" stretchy="true" symmetric="true">(</mo><mfrac>`, `</mfrac><mo fence="true" stretchy="true" symmetric="true">)</mo>`}},
		{`\left. x \right|`, []string{`<mrow><mi>x</mi><mo fence="true" stretchy="true" symmetric="true">|</mo></mrow>`}},
		{`\left\{ x \right\}`, []string{`symmetric="true">{</mo>`, `symmetric="true">}</mo>`}},
		{`(a)[b]`, []string{`<mo stretchy="false">(</mo>`, `<mo stretchy="false">]</mo>`}},
		{`\text{if } x`, []string{"<mtext>if </mtext>"}},
		{`\mathbf{v} \mathbb{R} \mathbb{N} \mathcal{L} \mathit{h}`, []string{"<mi>𝐯</mi>", "<mi>ℝ</mi>", "<mi>ℕ</mi>", "<mi>ℒ</mi>", "<mi>ℎ</mi>"}},
		{`\mathrm{d}x`, []string{`<mi mathvariant="normal">d</mi>`}},
		{`\hat{x} \bar{y} \vec{v} \dot{q} \tilde{n}`, []string{`<mover accent="true"><mrow><mi>x</mi></mrow><mo stretchy="false">^</mo></mover>`, ">¯</mo>", ">→</mo>", ">˙</mo>", ">˜</mo>"}},
		{`\begin{pmatrix} a & b \\ c & d \end{pmatrix}`, []string{`symmetric="true">(</mo><mtable><mtr><mtd><mrow><mi>a</mi></mrow></mtd><mtd><mrow><mi>b</mi></mrow></mtd></mtr><mtr>`, `</mtable><mo fence="true" stretchy="true" symmetric="true">)</mo>`}},
		{`\begin{bmatrix} 1 \\ 2 \\ \end{bmatrix}`, []string{`symmetric="true">[</mo><mtable><mtr><mtd><mrow><mn>1</mn></mrow></mtd></mtr><mtr><mtd><mrow><mn>2</mn></mrow></mtd></mtr></mtable>`}},
		{`\begin{matrix} a \end{matrix}`, []string{"<mtable><mtr><mtd><mrow><mi>a</mi></mrow></mtd></mtr></mtable>"}},
		{`|x| = \begin{cases} x & x \ge 0 \\ -x & \text{otherwise} \end{cases}`, []string{`symmetric="true">{</mo><mtable>`, `<mtd style="text-align:left">`, "<mtext>otherwise</mtext>"}},
		{`\begin{aligned} a &= b \\ &= c \end{aligned}`, []string{`<mtable displaystyle="true">`, `<mtd style="text-align:right;padding-right:0">`, `<mtd style="text-align:left;padding-left:0"><mrow><mo>=</mo><mi>c</mi></mrow></mtd>`}},
		{`a &= b \\ c &= d`, []string{`<mtable displaystyle="true"><mtr><mtd style="text-align:right;padding-right:0">`}},
		{`a \quad b \, c`, []string{`<mspace width="1em"/>`, `<mspace width="0.1667em"/>`}},
		{`\operatorname{rank} A`, []string{"<mi>rank</mi><mspace width=\"0.1667em\"/>"}},
		{`\log x + \sin(x) + \exp`, []string{"<mi>log</mi><mspace", "<mi>sin</mi><mo stretchy=\"false\">(</mo>", "<mi>exp</mi>"}},
		{`\sin^2 x`, []string{"<msup><mi>sin</mi><mn>2</mn></msup><mspace"}},
		{`\binom{n}{k}`, []string{`<mfrac linethickness="0">`}},
		{`\not\in \not=`, []string{"<mo>∉</mo>", "<mo>≠</mo>"}},
		{`\{1, 2\}`, []string{`<mo stretchy="false">{</mo>`, `<mo stretchy="false">}</mo>`}},
		{`\underbrace{a+b}_{n}`, []string{"<munder><munder><mrow><mi>a</mi><mo>+</mo><mi>b</mi></mrow><mo stretchy=\"true\">⏟</mo></munder><mrow><mi>n</mi></mrow></munder>"}},
		{`50\%`, []string{"<mn>50</mn><mo>%</mo>"}},
	}
	for _, c := range cases {
		got := body(t, c.tex)
		for _, want := range c.wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s\n got  %s\n want %s", c.tex, got, want)
			}
		}
		if strings.Contains(got, "tex-unknown") {
			t.Errorf("%s: flagged as unknown: %s", c.tex, got)
		}
	}
}

func TestDisplayAndAnnotation(t *testing.T) {
	out := MathML(`a<b`, true)
	if !strings.HasPrefix(out, `<math display="block"><semantics>`) || !strings.HasSuffix(out, `<annotation encoding="application/x-tex">a&lt;b</annotation></semantics></math>`) {
		t.Fatalf("got %s", out)
	}
	if inline := MathML("x", false); !strings.HasPrefix(inline, "<math><semantics>") {
		t.Fatalf("got %s", inline)
	}
}

func TestUnknownCommandsKeepTheirSource(t *testing.T) {
	cases := map[string][]string{
		`\foo{x} + 1`:                   {`<mtext class="tex-unknown">\foo</mtext><mrow><mi>x</mi></mrow><mo>+</mo><mn>1</mn>`},
		`\color{red}{x}`:                {`<mtext class="tex-unknown">\color</mtext>`, "<mi>r</mi><mi>e</mi><mi>d</mi>", "<mi>x</mi>"},
		`\begin{weird} a \end{weird}`:   {`<mtext class="tex-unknown">\begin{weird}</mtext><mtable>`, "<mi>a</mi>"},
		`\end{x} y`:                     {`<mtext class="tex-unknown">\end{x}</mtext>`, "<mi>y</mi>"},
		`a } b`:                         {`<mi>a</mi><mtext class="tex-unknown">}</mtext><mi>b</mi>`},
		`\href{javascript:alert(1)}{x}`: {`<mtext class="tex-unknown">\href</mtext>`},
	}
	for tex, wants := range cases {
		got := body(t, tex)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s\n got  %s\n want %s", tex, got, want)
			}
		}
	}
}

var tagPattern = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)([^<>]*?)(/?)>`)

func wellFormed(t *testing.T, name, out string) {
	t.Helper()
	var stack []string
	for _, m := range tagPattern.FindAllStringSubmatch(out, -1) {
		switch {
		case m[4] == "/":
		case m[1] == "":
			stack = append(stack, m[2])
		default:
			if len(stack) == 0 || stack[len(stack)-1] != m[2] {
				t.Fatalf("%s: </%s> closes %v", name, m[2], stack[max(0, len(stack)-3):])
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) != 0 {
		t.Fatalf("%s: unclosed %v", name, stack[max(0, len(stack)-3):])
	}
	allowed := map[string]bool{"math": true, "semantics": true, "annotation": true, "mrow": true, "mi": true, "mn": true, "mo": true, "mtext": true, "mspace": true, "msub": true, "msup": true, "msubsup": true, "munder": true, "mover": true, "munderover": true, "mfrac": true, "msqrt": true, "mroot": true, "mtable": true, "mtr": true, "mtd": true}
	for _, m := range tagPattern.FindAllStringSubmatch(out, -1) {
		if !allowed[m[2]] {
			t.Fatalf("%s: unexpected element <%s>", name, m[2])
		}
		if strings.Contains(strings.ToLower(m[3]), " on") || strings.Contains(m[3], "href") {
			t.Fatalf("%s: suspicious attribute %q", name, m[3])
		}
	}
	text := tagPattern.ReplaceAllString(out, "")
	if i := strings.IndexAny(text, "<>"); i >= 0 {
		t.Fatalf("%s: raw %q in text", name, text[i])
	}
	if strings.Count(out, "</math>") != 1 || !strings.HasSuffix(out, "</math>") {
		t.Fatalf("%s: </math> appears out of place", name)
	}
}

func TestHostileInputStaysContainedAndTerminates(t *testing.T) {
	cases := map[string]string{
		"script in text":     `\text{</math><script>alert(1)</script>}`,
		"bare script":        `</math><script>alert(1)</script>`,
		"attribute break":    `\operatorname{" onload="x} \hspace{1em" onclick="x}`,
		"ampersand entities": `&lt;script&gt; \text{&amp;}`,
		"open braces":        strings.Repeat("{", 10_000),
		"close braces":       strings.Repeat("}", 10_000),
		"nested braces":      strings.Repeat("{x", 10_000) + strings.Repeat("}", 10_000),
		"nested fracs":       strings.Repeat(`\frac{1}{`, 10_000) + "x",
		"bare fracs":         strings.Repeat(`\frac`, 10_000),
		"nested left":        strings.Repeat(`\left(`, 10_000),
		"nested sqrt":        strings.Repeat(`\sqrt[`, 10_000),
		"nested envs":        strings.Repeat(`\begin{matrix}`, 10_000),
		"displaystyles":      strings.Repeat(`\displaystyle`, 10_000),
		"scripts":            strings.Repeat("x^", 5_000) + strings.Repeat("_", 5_000),
		"carets":             `x^^^^__''`,
		"dangling":           `\frac{a}`,
		"trailing backslash": `x\`,
		"lone right":         `\right) \middle| \left`,
		"unclosed text":      `\text{abc`,
		"invalid utf8":       "a\xff\xfeb\x00c",
		"huge":               strings.Repeat(`\alpha+`, 1<<20/7),
		"only space":         "   ",
		"empty":              "",
	}
	for name, tex := range cases {
		began := time.Now()
		out := MathML(tex, true)
		if took := time.Since(began); took > 2*time.Second {
			t.Errorf("%s: took %v", name, took)
		}
		wellFormed(t, name, out)
		if strings.Contains(out, "<script") {
			t.Errorf("%s: live script tag", name)
		}
	}
}

func TestOversizedAndTooDeepInputIsShownAsSource(t *testing.T) {
	huge := strings.Repeat("x", MaxSource+1)
	if got := body(t, huge); got != `<mrow><mtext class="tex-unknown">`+huge+"</mtext></mrow>" {
		t.Errorf("oversized input was not kept as source text")
	}
	deep := strings.Repeat("{", 200) + "tail" + strings.Repeat("}", 200)
	got := body(t, deep)
	if !strings.Contains(got, `<mtext class="tex-unknown">`) || !strings.Contains(got, "tail") {
		t.Errorf("deep nesting lost its tail: %s", got)
	}
}

func TestNothingTypedIsDropped(t *testing.T) {
	for _, tex := range []string{`\foo \qux{x} \baz`, `}}} a {{{ b`, `\end{q} c \\ d & e`} {
		out := body(t, tex)
		text := tagPattern.ReplaceAllString(out, "")
		for _, r := range strings.Fields(strings.NewReplacer(`\`, " ", "{", " ", "}", " ", "&", " ").Replace(tex)) {
			if !strings.Contains(text, r) && !strings.Contains(out, r) {
				t.Errorf("%q lost %q: %s", tex, r, out)
			}
		}
	}
}
