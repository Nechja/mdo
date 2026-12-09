package diagrams

import (
	"testing"

	"mdoffice/internal/core/theme"
)

func roleOf(tokens []token, line, text string) (theme.Role, bool) {
	for i := 0; i+len(text) <= len(line); i++ {
		if line[i:i+len(text)] != text {
			continue
		}
		for _, t := range tokens {
			if t.start == i && t.end == i+len(text) {
				return t.role, true
			}
		}
	}
	return 0, false
}

func TestHighlightTellsArrowsFromIdentifiersThatContainOAndX(t *testing.T) {
	cases := []struct {
		line, text string
		role       theme.Role
	}{
		{"    foo-->box", "-->", theme.CodeOperator},
		{"    a --o b", "--o", theme.CodeOperator},
		{"    a o--o b", "o--o", theme.CodeOperator},
		{"    A -.-> B", "-.->", theme.CodeOperator},
		{"    A ==> B", "==>", theme.CodeOperator},
		{"    CUSTOMER ||--o{ ORDER : places", "||--o{", theme.CodeOperator},
		{"    CUSTOMER ||--o{ ORDER : places", " places", theme.CodeString},
		{"    U->>B: Sign in", "->>", theme.CodeOperator},
		{"    A-->>-B: 401", "-->>-", theme.CodeOperator},
		{"    Animal <|-- Dog", "<|--", theme.CodeOperator},
		{"    check -->|Yes| build[Build it]", "Yes", theme.CodeString},
		{"    check -->|Yes| build[Build it]", "Build it", theme.CodeString},
		{"    db[(Postgres)]", "Postgres", theme.CodeString},
		{"    a[Write] --> b[Review]", "-->", theme.CodeOperator},
		{"    a[Write] --> b[Review]", "Review", theme.CodeString},
		{"    s([Go]) --> t{{Hex}}", "Go", theme.CodeString},
		{"    s([Go]) --> t{{Hex}}", "Hex", theme.CodeString},
		{"    q[\"a ] b\"] --> r", "\"a ] b\"", theme.CodeString},
		{"    p[/In/] --> r", "In", theme.CodeString},
		{"flowchart LR", "flowchart", theme.CodeKeyword},
		{"flowchart LR", "LR", theme.CodeKeyword},
		{"    subgraph ci [Build]", "subgraph", theme.CodeKeyword},
		{"    %% mdo: pos a 4 2", "%% mdo: pos a 4 2", theme.CodeComment},
		{"    A --> B %% why", "%% why", theme.CodeComment},
		{"    classDef hot fill:#f00,stroke:#333", "#f00", theme.CodeConstant},
		{"    classDef hot fill:#f00,stroke:#333", "stroke", theme.CodeProperty},
		{"    A:::hot --> B", ":::hot", theme.CodeType},
		{"    \"a [b] c\" : 40", "\"a [b] c\"", theme.CodeString},
	}
	for _, c := range cases {
		got, ok := roleOf(highlightLine(c.line), c.line, c.text)
		if !ok || got != c.role {
			t.Errorf("%q: %q got role %v (found %v), want %v; tokens %v", c.line, c.text, got, ok, c.role, highlightLine(c.line))
		}
	}
	for _, line := range []string{"        string title", "    A --> end2", "    note --> state"} {
		for _, tk := range highlightLine(line) {
			if tk.role == theme.CodeKeyword && tk.start > 8 {
				t.Errorf("%q: a field or id after the first word is highlighted as a keyword: %v", line, tk)
			}
		}
	}
	for _, line := range []string{"    box --> fox", "    xeno --> oxen", "    mix --> box"} {
		for _, word := range []string{"box", "fox", "xeno", "oxen", "mix"} {
			if role, ok := roleOf(highlightLine(line), line, word[:1]); ok && role == theme.CodeOperator {
				t.Errorf("%q: the identifier %q lost its first letter to an arrow", line, word)
			}
		}
	}
}

func TestHighlightNeverPanicsOnOddInput(t *testing.T) {
	for _, line := range []string{"", "[", "a[", "a[(", "|", "\"", "a-->|", ":", ":::", "o", "x-", "-", "%%", "classDef", "style", "a{{b", "é[ü]", "a\x00b"} {
		for _, tk := range highlightLine(line) {
			if tk.start < 0 || tk.end > len(line) || tk.start > tk.end {
				t.Errorf("%q: token %v is outside the line", line, tk)
			}
		}
	}
}
