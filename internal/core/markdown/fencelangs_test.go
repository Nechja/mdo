package markdown

import (
	"strings"
	"testing"
)

func kindOf(t *testing.T, text string, needle string) Kind {
	t.Helper()
	d := &doc{lines: strings.Split(text, "\n")}
	c := NewCache(d)
	for i, l := range d.lines {
		at := strings.Index(l, needle)
		if at < 0 {
			continue
		}
		for _, sp := range c.Line(i) {
			if sp.Start <= at && at < sp.End {
				if sp.End < at+len(needle) {
					t.Errorf("%q is split: span %s ends inside it", needle, dump(l, []Span{sp}))
				}
				return sp.Kind
			}
		}
		return KindText
	}
	t.Fatalf("no %q in\n%s", needle, text)
	return 0
}

func TestFencedLanguagesMapTokensToRoles(t *testing.T) {
	type probe struct {
		needle string
		want   Kind
	}
	cases := []struct {
		info, code string
		probes     []probe
	}{
		{"go", "func main() {\n\ts := \"hi\\n\" // note\n\treturn nil\n}", []probe{{"func", KindCodeKeyword}, {`"hi`, KindCodeString}, {"// note", KindCodeComment}, {"nil", KindCodeConstant}, {"main", KindCodeFunction}}},
		{"golang", "var x int = 0x1F", []probe{{"var", KindCodeKeyword}, {"int", KindCodeType}, {"0x1F", KindCodeNumber}}},
		{"python", "@cache\ndef f(x):\n    return len(x) # c", []probe{{"def", KindCodeKeyword}, {"len", KindCodeBuiltin}, {"# c", KindCodeComment}, {"@cache", KindCodeFunction}}},
		{"py", "print(True)", []probe{{"print", KindCodeBuiltin}, {"True", KindCodeConstant}}},
		{"js", "const re = /ab+c/g; let s = `t ${x}`", []probe{{"const", KindCodeKeyword}, {"/ab+c/g", KindCodeRegex}, {"${", KindCodeEscape}}},
		{"ts", "interface A { b: string }", []probe{{"interface", KindCodeKeyword}, {"string", KindCodeType}}},
		{"rust", "fn main() { let v: Vec<u8> = vec![]; }", []probe{{"fn", KindCodeKeyword}, {"u8", KindCodeType}}},
		{"json", "{\n  \"key\": \"value\",\n  \"n\": 1.5,\n  \"ok\": true\n}", []probe{{`"key"`, KindCodeTag}, {`"value"`, KindCodeString}, {"1.5", KindCodeNumber}, {"true", KindCodeConstant}}},
		{"yaml", "name: demo # c\nlist:\n  - 1", []probe{{"name", KindCodeTag}, {"# c", KindCodeComment}}},
		{"yml", "k: v", []probe{{"k", KindCodeTag}}},
		{"toml", "[server]\nport = 8080", []probe{{"8080", KindCodeNumber}}},
		{"sql", "SELECT name FROM users WHERE id = 1;", []probe{{"SELECT", KindCodeKeyword}, {"1", KindCodeNumber}}},
		{"sh", "echo \"$HOME\" # c", []probe{{"echo", KindCodeBuiltin}, {"$HOME", KindCodeName}, {"# c", KindCodeComment}}},
		{"shell", "if [ -f x ]; then exit 1; fi", []probe{{"if", KindCodeKeyword}}},
		{"bash", "export A=1", []probe{{"export", KindCodeBuiltin}}},
		{"console", "$ ls -la\ntotal 0", []probe{{"$", KindCodeKeyword}}},
		{"diff", "--- a\n+++ b\n@@ -1 +1 @@\n-old line\n+new line", []probe{{"-old line", KindCodeDeleted}, {"+new line", KindCodeInserted}}},
		{"html", "<a href=\"x\">t &amp; u</a>", []probe{{"href", KindCodeAttribute}, {`"x"`, KindCodeString}, {"&amp;", KindCodeEscape}}},
		{"html", "<div>x</div>", []probe{{"div", KindCodeTag}}},
		{"css", ".btn { color: #fff; }", []probe{{"color", KindCodeKeyword}, {"#fff", KindCodeNumber}}},
		{"markdown", "# Title\n\nsome *text*", []probe{{"# Title", KindCodeHeading}}},
		{"dockerfile", "FROM golang:1.22\nRUN go build", []probe{{"FROM", KindCodeKeyword}, {"RUN", KindCodeKeyword}}},
		{"c", "#include <stdio.h>\nint main(void) { return 0; }", []probe{{"#include", KindCodeKeyword}, {"int", KindCodeType}}},
		{"cpp", "std::string s = \"x\";", []probe{{`"x"`, KindCodeString}}},
		{"java", "public class A { }", []probe{{"public", KindCodeKeyword}, {"A", KindCodeType}}},
		{"no-such-language", "func main() { \"x\" }", []probe{{"func", KindCodeBlock}}},
	}
	for _, c := range cases {
		doc := "```" + c.info + "\n" + c.code + "\n```"
		for _, p := range c.probes {
			if got := kindOf(t, doc, p.needle); got != p.want {
				t.Errorf("```%s: %q is %s, want %s", c.info, p.needle, got, p.want)
			}
		}
	}
}

func TestEveryCodeKindHasARoleAndAClass(t *testing.T) {
	seen := map[string]bool{}
	for k := KindCodeBlock; k <= KindCodeHeading; k++ {
		if _, ok := CodeRole(k); !ok {
			t.Errorf("%s has no theme role", k)
		}
		class := CodeClassOf(k)
		if k != KindCodeBlock && class == "" {
			t.Errorf("%s has no export class", k)
		}
		if seen[class] {
			t.Errorf("class %q used twice", class)
		}
		seen[class] = true
	}
}
