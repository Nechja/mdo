package code

import (
	"strings"
)

const (
	scoreKeyword    = 100
	scoreSignature  = 90
	scoreBinding    = 80
	scoreTopAssign  = 70
	scoreMember     = 70
	scoreImpl       = 60
	scoreShortDecl  = 60
	scoreSpec       = 55
	scoreField      = 50
	scoreGroupValue = 25
	scoreLocalAlloc = 45
	scoreNested     = 45
	scorePrototype  = 40
	scoreAssign     = 20
	scoreImport     = 3
)

var definingKeywords = map[string]bool{
	"func": true, "def": true, "class": true, "struct": true, "enum": true, "trait": true, "interface": true,
	"type": true, "fn": true, "function": true, "fun": true, "module": true, "namespace": true, "union": true,
	"record": true, "object": true, "protocol": true, "mod": true, "macro": true, "defmacro": true, "defun": true,
	"sub": true, "proc": true, "actor": true, "extension": true, "typealias": true, "alias": true,
}

var bindingKeywords = map[string]bool{
	"var": true, "let": true, "const": true, "val": true, "static": true, "local": true, "my": true,
	"our": true, "mut": true, "readonly": true, "declare": true,
}

var definitionModifiers = map[string]bool{
	"public": true, "private": true, "protected": true, "static": true, "async": true, "export": true,
	"default": true, "override": true, "readonly": true, "abstract": true, "get": true, "set": true,
	"pub": true, "internal": true, "final": true, "virtual": true, "open": true, "suspend": true, "inline": true,
	"(": true, ")": true, "crate": true, "super": true, "self": true, "*": true, "#": true, "unsafe": true,
}

var usageKeywords = map[string]bool{
	"return": true, "go": true, "defer": true, "new": true, "delete": true, "throw": true, "await": true,
	"yield": true, "if": true, "else": true, "case": true, "not": true, "and": true, "or": true, "in": true,
	"print": true, "echo": true, "while": true, "for": true, "switch": true, "when": true, "elif": true,
}

func DefinitionScore(language, line, name string) int {
	if name == "" || len(line) > maxSymbolLine {
		return 0
	}
	fam := familyOf(language)
	trim := strings.TrimSpace(line)
	if commentedOut(fam, trim) {
		return 0
	}
	if importLine(trim) {
		if wholeWordIn(line, name) {
			return scoreImport
		}
		return 0
	}
	best := 0
	for from := 0; from < len(line); {
		i := strings.Index(line[from:], name)
		if i < 0 {
			break
		}
		at := from + i
		from = at + len(name)
		if at > 0 && isIdentByte(line[at-1]) || from < len(line) && isIdentByte(line[from]) {
			continue
		}
		best = max(best, scoreOccurrence(fam, line, trim, at, name))
	}
	return best
}

func wholeWordIn(line, name string) bool {
	for from := 0; from < len(line); {
		i := strings.Index(line[from:], name)
		if i < 0 {
			return false
		}
		at := from + i
		from = at + len(name)
		if (at == 0 || !isIdentByte(line[at-1])) && (from >= len(line) || !isIdentByte(line[from])) {
			return true
		}
	}
	return false
}

func commentedOut(fam symbolFamily, trim string) bool {
	switch {
	case strings.HasPrefix(trim, "//"), strings.HasPrefix(trim, "/*"), strings.HasPrefix(trim, "*/"),
		strings.HasPrefix(trim, "* "), trim == "*":
		return true
	case strings.HasPrefix(trim, "--"):
		return fam == familyLua
	case strings.HasPrefix(trim, "#"):
		switch fam {
		case familyC, familyNone:
			return !strings.HasPrefix(strings.TrimSpace(trim[1:]), "define")
		case familyRust:
			return !strings.HasPrefix(trim, "#[") && !strings.HasPrefix(trim, "#!")
		}
		return true
	}
	return false
}

func importLine(trim string) bool {
	for _, p := range []string{"import ", "from ", "use ", "#include", "require ", "using ", "package ", "extern crate "} {
		if strings.HasPrefix(trim, p) {
			return true
		}
	}
	return strings.Contains(trim, "require(") && !strings.Contains(trim, "function")
}

func scoreOccurrence(fam symbolFamily, line, trim string, at int, name string) int {
	before := strings.TrimSpace(line[:at])
	after := strings.TrimLeft(line[at+len(name):], " \t")
	if strings.Count(line[:at], `"`)%2 == 1 {
		if strings.HasPrefix(after, `"`) && strings.HasPrefix(strings.TrimLeft(after[1:], " \t"), ":") && fam != familyPython {
			return scoreField
		}
		return 0
	}
	bt := symTokens(before, maxTokensOnLine)
	last, prev := tokAt(bt, len(bt)-1), tokAt(bt, len(bt)-2)
	first := tokAt(bt, 0)
	switch {
	case last == "define" && prev == "#":
		return scoreKeyword
	case definingKeywords[last]:
		return scoreKeyword
	case last == "*" && prev == "function":
		return scoreKeyword
	case last == "!" && prev == "macro_rules":
		return scoreKeyword
	case (last == ")" || last == "]") && first == "func" && (strings.HasPrefix(after, "(") || strings.HasPrefix(after, "[")):
		return scoreKeyword
	case (last == "." || last == ":") && len(bt) >= 3 && (definingKeywords[first] || (first == "local" && tokAt(bt, 1) == "function")):
		return scoreKeyword
	case last == "impl" || (last == "for" && first == "impl"):
		return scoreImpl
	case bindingKeywords[last]:
		return scoreBinding
	}
	if s := assignmentScore(fam, line, at, bt, before, after); s > 0 {
		return s
	}
	if s := memberScore(fam, trim, before, bt, after); s > 0 {
		return s
	}
	return signatureScore(fam, line, trim, bt, after)
}

func assignmentScore(fam symbolFamily, line string, at int, bt []symTok, before, after string) int {
	if strings.HasPrefix(after, ":=") {
		return scoreShortDecl
	}
	if fam == familyGo && strings.HasPrefix(after, ",") {
		if decl := strings.Index(line, ":="); decl > at && identList(bt) && identList(symTokens(line[at:decl], maxTokensOnLine)) {
			return scoreShortDecl
		}
	}
	if before != "" || !strings.HasPrefix(after, "=") || strings.HasPrefix(after, "==") || strings.HasPrefix(after, "=>") {
		return 0
	}
	indent := indentWidth(line)
	switch fam {
	case familyPython, familyRuby, familyShell, familyLua, familyNone:
		if indent == 0 {
			return scoreTopAssign
		}
		return scoreNested
	case familyGo:
		if indent > 0 && indent <= 8 && strings.HasPrefix(line, "\t") != strings.HasPrefix(line, "\t\t") {
			return scoreGroupValue
		}
	}
	return scoreAssign
}

func memberScore(fam symbolFamily, trim, before string, bt []symTok, after string) int {
	for _, k := range bt {
		if !definitionModifiers[k.s] {
			return 0
		}
	}
	switch {
	case strings.HasPrefix(after, "::"):
		return 0
	case strings.HasPrefix(after, ":") || strings.HasPrefix(after, "?:"):
		if fam == familyPython || fam == familyShell {
			return 0
		}
		return scoreField
	case strings.HasPrefix(after, "("):
		if strings.HasSuffix(trim, "{") && fam != familyGo && fam != familyC && closesIntoBody(after) {
			return scoreMember
		}
		if fam == familyGo && before == "" {
			return goInterfaceMethod(after)
		}
	case fam == familyGo && before == "" && goFieldType(after):
		return scoreField
	case fam == familyGo && before == "" && goTypedValue(after):
		return scoreGroupValue
	}
	return 0
}

func goInterfaceMethod(after string) int {
	t := symTokens(after, maxTokensOnLine)
	end := skipParens(t, 0)
	if end >= len(t) {
		return 0
	}
	next := t[end].s
	if t[end].ident() || next == "(" || next == "*" || next == "[" {
		return scoreSpec
	}
	return 0
}

func goFieldType(after string) bool {
	if after == "" || strings.ContainsAny(after, "=") {
		return false
	}
	c := after[0]
	return isIdentStart(c) || c == '*' || c == '[' || c == '.'
}

func signatureScore(fam symbolFamily, line, trim string, bt []symTok, after string) int {
	if len(bt) == 0 || !typeishPrefix(bt) || usageKeywords[bt[0].s] {
		return 0
	}
	for _, k := range bt {
		if k.s == "." {
			return 0
		}
	}
	switch fam {
	case familyC, familyJVM, familyNone:
	default:
		return 0
	}
	switch {
	case strings.HasPrefix(after, "("):
		if strings.HasSuffix(trim, ";") {
			return scorePrototype
		}
		return scoreSignature
	case strings.HasPrefix(after, ";"), strings.HasPrefix(after, "=") && !strings.HasPrefix(after, "=="), strings.HasPrefix(after, "["), strings.HasPrefix(after, ","):
		return scoreLocalAlloc
	}
	return 0
}

func identList(t []symTok) bool {
	for _, k := range t {
		if k.s != "," && !k.ident() {
			return false
		}
	}
	return true
}

func closesIntoBody(after string) bool {
	t := symTokens(after, maxTokensOnLine)
	end := skipParens(t, 0)
	if end == 0 || end >= len(t) {
		return false
	}
	switch t[end].s {
	case "{", ":", "throws", "->", "where":
		return true
	}
	return false
}

func goTypedValue(after string) bool {
	t := symTokens(after, 4)
	return len(t) >= 2 && t[0].ident() && t[1].s == "="
}
