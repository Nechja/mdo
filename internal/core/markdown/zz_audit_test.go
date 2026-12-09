package markdown

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func auditGo(lines int) []string {
	var b strings.Builder
	b.WriteString("package big\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\n")
	n := 7
	for i := 0; n < lines; i++ {
		fmt.Fprintf(&b, "type Thing%d struct {\n\tName  string\n\tCount int\n}\n\n", i)
		fmt.Fprintf(&b, "func (t *Thing%d) Describe(prefix string) string {\n", i)
		b.WriteString("\tvar parts []string\n\tfor i := 0; i < t.Count; i++ {\n\t\tif i%2 == 0 {\n\t\t\tparts = append(parts, fmt.Sprintf(\"%s-%d\", prefix, i))\n\t\t} else {\n\t\t\tparts = append(parts, strings.ToUpper(t.Name))\n\t\t}\n\t}\n\treturn strings.Join(parts, \",\")\n}\n\n")
		n += 18
	}
	return strings.Split(b.String(), "\n")
}

func TestAuditCodeRelex(t *testing.T) {
	lines := Lines(auditGo(10000))
	c := NewCache(lines)
	c.SetLanguage("go")
	began := time.Now()
	c.Prepare(len(lines) - 1)
	t.Logf("full prepare of %d Go lines: %v, lexed %d", len(lines), time.Since(began), c.code.lexed)
	const edit = 5004
	top, bottom := edit-28, edit+28
	for i := top; i <= bottom; i++ {
		c.Line(i)
	}
	var total time.Duration
	before := c.code.lexed
	const n = 200
	for k := 0; k < n; k++ {
		lines[edit] = lines[edit] + "a"
		began := time.Now()
		c.Invalidate(edit, edit, edit)
		for i := top; i <= bottom; i++ {
			c.Line(i)
		}
		total += time.Since(began)
	}
	t.Logf("per keystroke on line %d (visible %d..%d): %v, lexed %d lines per keystroke", edit, top, bottom, total/n, (c.code.lexed-before)/n)
}
