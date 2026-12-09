package themes

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const goSource = "package main\n\nimport \"fmt\"\n\n// Greet says hello.\nfunc Greet(name string) string {\n\treturn fmt.Sprintf(\"hello %s\", name) + \"!\"\n}\n\nconst answer = 42\n"

func TestGoFileIsHighlightedAsGoInEveryTheme(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"rainbow-dark", "paper"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			th := themeOf(t, id)
			s := openFile(t, "main.go", goSource, id)
			s.expectFg("func", fgOf(th, theme.CodeKeyword))
			s.expectFg(`"hello %s"`, fgOf(th, theme.CodeString))
			s.expectFg("// Greet says hello.", fgOf(th, theme.CodeComment))
			s.expectFg("42", fgOf(th, theme.CodeNumber))
			s.expectStatus("Go")
			if strings.Contains(s.statusLine(), "Markdown") {
				t.Fatalf("status still says Markdown: %q", s.statusLine())
			}
			s.expectStatus("Tabs:")
		})
	}
}

func TestPythonCommentIsNotAMarkdownHeading(t *testing.T) {
	t.Parallel()
	th := themeOf(t, "rainbow-dark")
	src := "# Settings loader\n\ndef load(path):\n    \"\"\"Read **all** of it.\"\"\"\n    return open(path).read()  # done\n"
	s := openFile(t, "load.py", src, "rainbow-dark")
	s.expectFg("# Settings loader", fgOf(th, theme.CodeComment))
	s.ExpectStyleAt("# Settings loader", func(c rig.Cell) bool { return c.Content == " " || !c.Bold })
	s.expectFg("def", fgOf(th, theme.CodeKeyword))
	s.expectFg("**all**", fgOf(th, theme.CodeString))
	s.expectStatus("Python")
}

func TestPlainTextFileHasNoMarkdownStyling(t *testing.T) {
	t.Parallel()
	th := themeOf(t, "rainbow-dark")
	s := openFile(t, "notes.txt", "# not a heading\nsome **not bold** text\n- [ ] not a task\n", "rainbow-dark")
	text := fgOf(th, theme.Text)
	s.expectFg("# not a heading", text)
	s.ExpectStyleAt("**not bold**", func(c rig.Cell) bool { return c.Fg == text && !c.Bold })
	s.expectStatus("Plain Text")
}

func TestLanguageCanBeChangedFromTheStatusBar(t *testing.T) {
	t.Parallel()
	th := themeOf(t, "rainbow-dark")
	s := openFile(t, "draft.txt", "# Title\n\nbody\n", "rainbow-dark")
	s.expectFg("# Title", fgOf(th, theme.Text))
	s.expectStatus("Plain Text")
	x, y, ok := s.Screen().Find("Plain Text")
	if !ok {
		t.Fatal("no language in the status bar")
	}
	s.Click(x+2, y)
	s.ExpectText("Language Mode")
	s.Type("markdown")
	s.Press("enter")
	s.ExpectNoText("Language Mode")
	s.expectFg("Title", fgOf(th, theme.MDHeading1))

	s.Press("f1")
	s.Type("change language mode")
	s.Press("enter")
	s.ExpectText("Language Mode")
	s.Type("python")
	s.Press("enter")
	s.expectFg("# Title", fgOf(th, theme.CodeComment))
	s.expectStatus("Python")
}

func TestGoFileKeepsTabsAndHasNoMarkdownAutoPairs(t *testing.T) {
	t.Parallel()
	s := openFile(t, "x.go", "package x\n\nfunc f() {\n}\n", "rainbow-dark")
	s.expectStatus("Go")
	s.expectStatus("Tabs:")
	s.Press("ctrl+home", "down", "down", "end", "enter", "home", "home")
	s.Press("tab")
	s.Type("s := *p_ + (q")
	s.Press("ctrl+s")
	s.WaitForFunc("saved", func(*rig.Screen) bool {
		return strings.Contains(harness.ReadFile(t, s.path), "s := *p_")
	})
	got := harness.ReadFile(t, s.path)
	if !strings.Contains(got, "{\n\ts := *p_ + (q)\n}") && !strings.Contains(got, "{\n\t\ts := *p_ + (q)\n}") {
		t.Fatalf("saved file:\n%q", got)
	}
}

func bigGoFile(funcs int) string {
	var b strings.Builder
	b.WriteString("package big\n\n")
	for i := range funcs {
		fmt.Fprintf(&b, "// F%05d returns a greeting.\nfunc F%05d(name string) string {\n\tmsg := `raw\nline`\n\treturn \"hi \" + name + msg\n}\n\n", i, i)
	}
	return b.String()
}

func within(t *testing.T, limit time.Duration, what string, step func()) {
	t.Helper()
	began := time.Now()
	step()
	if took := time.Since(began); took > limit {
		t.Fatalf("%s took %v, the limit is %v", what, took, limit)
	} else {
		t.Logf("%s: %v", what, took.Round(time.Millisecond))
	}
}

func TestTenThousandLineGoFileStaysFastWhileTyping(t *testing.T) {
	rig.Build(t, "./cmd/mdo")
	th := themeOf(t, "rainbow-dark")
	src := bigGoFile(1430)
	if n := strings.Count(src, "\n"); n < 10000 {
		t.Fatalf("only %d lines", n)
	}
	s := openFile(t, "big.go", src, "rainbow-dark")
	s.ExpectText("F00000 returns")
	within(t, 2*time.Second, "jumping to the end", func() {
		s.Press("ctrl+end")
		s.ExpectText("F01429 returns")
	})
	s.expectFg("// F01429 returns a greeting.", fgOf(th, theme.CodeComment))
	within(t, 2*time.Second, "typing forty characters at the end", func() {
		s.Type("var typedAtTheEnd = \"quick brown fox\" // ok")
		s.ExpectText(`"quick brown fox"`)
	})
	s.expectFg(`"quick brown fox"`, fgOf(th, theme.CodeString))
	s.Press("ctrl+home")
	s.ExpectText("F00000 returns")
	s.Press("ctrl+g")
	s.Type("5000")
	s.Press("enter")
	within(t, 2*time.Second, "typing a block comment opener mid-file", func() {
		s.Press("end")
		s.Type(" /* open")
		s.ExpectText("/* open")
	})
	within(t, 2*time.Second, "closing it again", func() {
		s.Type(" */")
		s.ExpectText("/* open */")
	})
	s.expectFg("/* open */", fgOf(th, theme.CodeComment))
}

func TestFiveMegabyteGoFileDegradesGracefully(t *testing.T) {
	rig.Build(t, "./cmd/mdo")
	th := themeOf(t, "rainbow-dark")
	src := bigGoFile(48000)
	if len(src) < 5<<20 {
		t.Fatalf("only %d bytes", len(src))
	}
	var s *session
	within(t, 4*time.Second, "opening a 5 MB Go file", func() {
		s = openFile(t, "huge.go", src, "rainbow-dark")
		s.ExpectText("F00000 returns")
	})
	s.expectFg("func", fgOf(th, theme.CodeKeyword))
	within(t, 2*time.Second, "jumping to the end", func() {
		s.Press("ctrl+end")
		s.ExpectText("F47999 returns")
	})
	s.expectFg("// F47999 returns a greeting.", fgOf(th, theme.CodeComment))
	within(t, 2*time.Second, "typing at the end", func() {
		s.Type("var tail = \"end\"")
		s.ExpectText(`var tail = "end"`)
	})
	s.expectFg(`"end"`, fgOf(th, theme.CodeString))
}
