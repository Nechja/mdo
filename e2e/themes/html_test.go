package themes

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const htmlNote = "# Talk\n\n```go\n// note\nfunc main() { fmt.Println(\"hi\", 42) }\n```\n"

func (s *session) palette(query, label string) {
	s.Press("f1")
	s.WaitFor("Type a command")
	s.Type(query)
	s.WaitFor(label)
	s.Press("enter")
	s.WaitGone("─ Command Palette ─")
}

func (s *session) exported(name string) string {
	path := filepath.Join(s.dir, name)
	s.WaitForFunc(name+" written", func(*rig.Screen) bool {
		return strings.Contains(harness.ReadFile(s.t, path), "</html>")
	})
	return harness.ReadFile(s.t, path)
}

func hexOf(th *theme.Theme, r theme.Role) string { return th.Style(r).FG.Hex() }

var codeSpans = []string{
	`<span class="c">// note</span>`,
	`<span class="k">func</span>`,
	`<span class="s">&#34;hi&#34;</span>`,
	`<span class="n">42</span>`,
}

func expectSpans(t *testing.T, page string) {
	t.Helper()
	for _, want := range codeSpans {
		if !strings.Contains(strings.ReplaceAll(page, "&quot;", "&#34;"), want) {
			t.Errorf("the page has no %s", want)
		}
	}
}

func TestDeckHTMLUsesTheThemesCodeColours(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"cyberpunk-tokyo-dark", "ohcanada-light"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			th := themeOf(t, id)
			s := openFile(t, "talk.md", htmlNote, id)
			s.palette("export to html", "Deck: Export to HTML")
			s.WaitFor("Exported 1 slide")
			page := s.exported("exports/talk.html")
			expectSpans(t, page)
			for _, c := range []struct {
				class string
				role  theme.Role
			}{{"k", theme.CodeKeyword}, {"s", theme.CodeString}, {"c", theme.CodeComment}, {"n", theme.CodeNumber}} {
				if want := "pre ." + c.class + "{color:" + hexOf(th, c.role) + "}"; !strings.Contains(page, want) {
					t.Errorf("the deck stylesheet lacks %s", want)
				}
			}
		})
	}
}

func TestDocumentHTMLExportUsesTheThemesCodeColours(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"vikingers-dark", "cat-cafe-light"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			th := themeOf(t, id)
			s := openFile(t, "talk.md", htmlNote, id)
			s.palette("export as html in app theme", "Export as HTML in App Theme")
			s.WaitFor("Save to")
			s.Press("enter")
			s.WaitFor("Exported to")
			page := s.exported("exports/talk.html")
			expectSpans(t, page)
			if !strings.Contains(page, ".k{color:var(--code-k)}") {
				t.Error("the stylesheet does not colour keywords")
			}
			for _, c := range []struct {
				class string
				role  theme.Role
			}{{"k", theme.CodeKeyword}, {"s", theme.CodeString}} {
				m := regexp.MustCompile(`--code-` + c.class + `:(#[0-9a-f]{6});`).FindStringSubmatch(page)
				if m == nil {
					t.Fatalf("no --code-%s variable", c.class)
				}
				got, _ := theme.Hex(m[1])
				if theme.Contrast(got, th.Style(c.role).FG) > 1.25 {
					t.Errorf("--code-%s is %s, the theme draws %s", c.class, m[1], hexOf(th, c.role))
				}
			}
		})
	}
}
