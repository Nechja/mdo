package editor

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func TestIndentGuidesMarkEachIndentLevelIncludingBlankLines(t *testing.T) {
	r := newRig(t, "func f() {\n    if x {\n        y()\n\n    }\n}", 30, 6, func(c *Config) {
		plain(c)
		c.IndentGuides = true
	})
	want := []string{"func f() {", "|   if x {", "|   |   y()", "|", "|   }", "}"}
	for y, w := range want {
		if got := r.text(y); got != w {
			t.Fatalf("row %d = %q, want %q\n%s", y, got, w, r.frame.PlainText())
		}
	}
}

func TestStickyScrollPinsTheEnclosingScopeHeaders(t *testing.T) {
	lines := []string{"outer {", "  inner {"}
	for i := 0; i < 30; i++ {
		lines = append(lines, fmt.Sprintf("    body %d", i))
	}
	lines = append(lines, "  }", "}")
	r := newRig(t, strings.Join(lines, "\n"), 30, 9, func(c *Config) {
		plain(c)
		c.StickyScroll = true
	})
	r.e.SetHooks(Hooks{Folds: folds(plugin.FoldRange{Start: 0, End: 32}, plugin.FoldRange{Start: 1, End: 31})})
	r.e.ScrollBy(10)
	r.draw()
	if r.text(0) != "outer {" || r.text(1) != "  inner {" || !strings.Contains(r.text(2), "body") {
		t.Fatalf("sticky headers:\n%s", r.frame.PlainText())
	}
	r.click(3, 1)
	r.wantCursor(1, 0)
}
