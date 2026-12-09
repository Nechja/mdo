package markdown

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func codeDoc(lang string, d *doc) *Cache {
	c := NewCache(d)
	c.SetLanguage(lang)
	return c
}

func assertCodeFresh(t *testing.T, lang string, c *Cache, d *doc, upto int) {
	t.Helper()
	fresh := codeDoc(lang, d)
	for i := 0; i <= upto && i < d.Len(); i++ {
		got, want := c.Line(i), fresh.Line(i)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s line %d %q\n incremental: %s\n       fresh: %s\ndoc:\n%s", lang, i, d.lines[i], dump(d.lines[i], got), dump(d.lines[i], want), strings.Join(d.lines, "\n"))
		}
		checkSpans(t, d.lines[i], got)
	}
}

func goSource(funcs int) *doc {
	d := &doc{}
	for i := range funcs {
		d.lines = append(d.lines,
			fmt.Sprintf("// f%d adds things", i),
			fmt.Sprintf("func f%d(a int) string {", i),
			"\ts := `raw",
			"text` + \"x\"",
			"\t/* note */ return s",
			"}",
		)
	}
	return d
}

func TestCodeFileKindsAndInfo(t *testing.T) {
	d := &doc{lines: []string{"# comment, not a heading", "def f(x):", `    return "s"  # tail`}}
	c := codeDoc("Python", d)
	want := []string{
		`CodeComment"# comment, not a heading"`,
		`CodeKeyword"def" CodeBlock" " CodeFunction"f" CodePunctuation"(" CodeBlock"x" CodePunctuation"):"`,
		`CodeBlock"    " CodeKeyword"return" CodeBlock" " CodeString"\"s\"" CodeBlock"  " CodeComment"# tail"`,
	}
	for i, w := range want {
		if got := dump(d.lines[i], c.Line(i)); got != w {
			t.Errorf("line %d: %s\nwant %s", i, got, w)
		}
		if c.Info(i).Block != BlockCode || c.HeadingLevel(i) != 0 {
			t.Errorf("line %d info %+v", i, c.Info(i))
		}
	}
	c.SetLanguage(LanguageText)
	if c.Line(0) != nil && dump(d.lines[0], c.Line(0)) != `CodeBlock"# comment, not a heading"` {
		t.Errorf("plain text line 0: %s", dump(d.lines[0], c.Line(0)))
	}
	if c.Info(0).Block != BlockParagraph {
		t.Errorf("plain text info %+v", c.Info(0))
	}
	c.SetLanguage(LanguageMarkdown)
	if c.HeadingLevel(0) != 1 {
		t.Errorf("markdown again: heading level %d", c.HeadingLevel(0))
	}
}

func TestCodeFileTypingRelexesLocally(t *testing.T) {
	d := goSource(2000)
	c := codeDoc("Go", d)
	c.Prepare(d.Len() - 1)
	for _, at := range []int{1, 6001, 11999} {
		before := c.code.lexed
		d.replace(c, at, at, d.lines[at]+" ")
		c.Prepare(d.Len() - 1)
		if got := c.code.lexed - before; got > 64 {
			t.Errorf("editing line %d re-lexed %d lines", at, got)
		}
	}
	assertCodeFresh(t, "Go", c, d, d.Len()-1)
}

func TestCodeFileOpeningACommentRelexesUntilItCloses(t *testing.T) {
	d := goSource(50)
	c := codeDoc("Go", d)
	c.Prepare(d.Len() - 1)
	d.replace(c, 7, 7, "func f1(a int) string { /*")
	c.Prepare(d.Len() - 1)
	assertCodeFresh(t, "Go", c, d, d.Len()-1)
	if dump(d.lines[8], c.Line(8))[:11] != "CodeComment" {
		t.Errorf("line after an opened block comment: %s", dump(d.lines[8], c.Line(8)))
	}
	d.replace(c, 7, 7, "func f1(a int) string {")
	c.Prepare(d.Len() - 1)
	assertCodeFresh(t, "Go", c, d, d.Len()-1)
}

func TestCodeFileRandomEditsMatchAFreshLex(t *testing.T) {
	pieces := []string{"`", "/*", "*/", `"`, "x := 1", "// c", "}", "func g() {", "", "\t", "\"\"\"", "'"}
	for k, lang := range []string{"Go", "Python", "JavaScript", "Bash", "JSON", "YAML", "Go", "Rust", "C", "Go"} {
		rng := rand.New(rand.NewPCG(uint64(k), uint64(len(lang))))
		d := goSource(40)
		c := codeDoc(lang, d)
		for step := range 300 {
			n := d.Len()
			first := rng.IntN(n + 1)
			oldLast := min(first+rng.IntN(3)-1, n-1)
			var repl []string
			for range rng.IntN(3) {
				repl = append(repl, d.lines[rng.IntN(n)]+pieces[rng.IntN(len(pieces))])
			}
			if first == n && len(repl) == 0 {
				continue
			}
			d.replace(c, first, oldLast, repl...)
			view := rng.IntN(d.Len() + 1)
			c.Prepare(view)
			if step%7 == 0 {
				assertCodeFresh(t, lang, c, d, d.Len()-1)
			}
		}
		assertCodeFresh(t, lang, c, d, d.Len()-1)
	}
}

func TestCodeFileDegradesOnHugeAndBrokenLines(t *testing.T) {
	d := &doc{lines: []string{"x := 1", strings.Repeat("a", maxCodeLine+1), "bad \xff utf8", "y := 2"}}
	c := codeDoc("Go", d)
	if got := dump(d.lines[3], c.Line(3)); !strings.Contains(got, "CodePunctuation") && !strings.Contains(got, "CodeOperator") {
		t.Errorf("line after broken lines not highlighted: %s", got)
	}
	if len(c.Line(1)) != 1 || c.Line(1)[0].Kind != KindCodeBlock {
		t.Errorf("huge line should be plain")
	}
	big := &doc{}
	for range maxCodeFileLines + 1 {
		big.lines = append(big.lines, "x := 1")
	}
	c = codeDoc("Go", big)
	if sp := c.Line(maxCodeFileLines); len(sp) != 1 || sp[0].Kind != KindCodeBlock {
		t.Errorf("a file past the line cap should be plain, got %s", dump(big.lines[0], sp))
	}
}

func TestDetectLanguage(t *testing.T) {
	cases := map[[2]string]string{
		{"/a/main.go", ""}:                      "Go",
		{"/a/notes.md", ""}:                     LanguageMarkdown,
		{"/a/notes.markdown", ""}:               LanguageMarkdown,
		{"", ""}:                                LanguageMarkdown,
		{"/a/README", ""}:                       LanguageMarkdown,
		{"/a/todo.txt", ""}:                     LanguageText,
		{"/a/go.mod", ""}:                       LanguageText,
		{"/a/go.sum", ""}:                       LanguageText,
		{"/a/.gitignore", ""}:                   LanguageText,
		{"/a/Dockerfile", ""}:                   "Docker",
		{"/a/Dockerfile.prod", ""}:              "Docker",
		{"/a/Makefile", ""}:                     "Makefile",
		{"/a/x.yml", ""}:                        "YAML",
		{"/a/x.json", ""}:                       "JSON",
		{"/a/x.sh", ""}:                         "Bash",
		{"/a/x.py", ""}:                         "Python",
		{"/a/x.rs", ""}:                         "Rust",
		{"/a/x.sql", ""}:                        "SQL",
		{"/a/x.weirdext", ""}:                   LanguageText,
		{"/a/run", "#!/usr/bin/env python3"}:    "Python",
		{"/a/run", "#!/usr/bin/env -S node -e"}: "JavaScript",
		{"/a/run", "#!/bin/bash -e"}:            "Bash",
		{"/a/run", "#!/usr/bin/perl"}:           "Perl",
		{"/a/run.md", "#!/bin/sh"}:              LanguageMarkdown,
		{`C:\a\main.go`, ""}:                    "Go",
	}
	for in, want := range cases {
		if got := DetectLanguage(in[0], in[1]); got != want {
			t.Errorf("DetectLanguage(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
	for _, name := range []string{"go", "golang", "py", "yml", "sh", "Docker"} {
		if lang, ok := NormalizeLanguage(name); !ok || lang == "" || lang == LanguageText {
			t.Errorf("NormalizeLanguage(%q) = %q, %v", name, lang, ok)
		}
	}
}

func TestCodeFileJumpingFarIsBoundedAndRefinesOnTheWayBack(t *testing.T) {
	d := goSource(20000)
	c := codeDoc("Go", d)
	last := d.Len() - 1
	c.Line(last)
	if c.code.lexed > codeLookback+maxCodeWindow {
		t.Fatalf("jumping to the end lexed %d lines", c.code.lexed)
	}
	if got := dump(d.lines[last-5], c.Line(last-5)); !strings.HasPrefix(got, "CodeComment") {
		t.Errorf("comment near the end lexed from a bad restart point: %s", got)
	}
	if got := dump(d.lines[last-1], c.Line(last-1)); !strings.Contains(got, "CodeKeyword\"return\"") {
		t.Errorf("line near the end not highlighted: %s", got)
	}
	before := c.code.lexed
	if got := dump(d.lines[61], c.Line(61)); !strings.Contains(got, "CodeKeyword\"func\"") {
		t.Errorf("line far above the jump not refined: %s", got)
	}
	if c.code.lexed-before > refineSpan+maxCodeWindow {
		t.Errorf("refining one line lexed %d lines", c.code.lexed-before)
	}
	d.replace(c, 62, 62, "\ts := `edited")
	c.Prepare(200)
	if got := dump(d.lines[63], c.Line(63)); !strings.HasPrefix(got, "CodeString") {
		t.Errorf("edit inside a refined region: %s", got)
	}
}

func TestCodeFileTypingPatchesMatchAFreshLex(t *testing.T) {
	pieces := []string{"`", "/*", "*/", `"`, "x", " // c", "}", "{", "'", "\\", "#", "\"\"\"", "<<EOF"}
	for k, lang := range []string{"Go", "Python", "JavaScript", "Bash", "YAML", "Rust", "C", "Ruby"} {
		rng := rand.New(rand.NewPCG(uint64(k), 7))
		d := goSource(80)
		c := codeDoc(lang, d)
		c.Prepare(d.Len() - 1)
		for step := range 400 {
			at := rng.IntN(d.Len())
			line := d.lines[at]
			if rng.IntN(3) == 0 && line != "" {
				line = line[:rng.IntN(len(line))]
			} else {
				line += pieces[rng.IntN(len(pieces))]
			}
			d.replace(c, at, at, line)
			c.Prepare(min(d.Len()-1, at+30))
			if step%5 == 0 {
				assertCodeFresh(t, lang, c, d, d.Len()-1)
			}
		}
		assertCodeFresh(t, lang, c, d, d.Len()-1)
	}
}
