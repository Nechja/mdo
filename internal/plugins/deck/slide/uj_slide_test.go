package slide

import (
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

const flowSlide = "## Flow\n\n```mermaid\nflowchart TD\n    a[Alpha] --> b[Beta]\n    b --> c[Gamma]\n    c --> d[Delta]\n```\n"

func TestUJThumbnailsDrawDiagramsNotMermaidSource(t *testing.T) {
	for _, size := range [][2]int{{16, 5}, {24, 7}, {30, 9}, {40, 12}} {
		o := testOptions(size[0], size[1])
		o.Thumbnail = true
		page := Render(deckOf(flowSlide).Slides[0], o)
		text := page.Text(0)
		if strings.Contains(text, "flowchart") || strings.Contains(text, "-->") {
			t.Fatalf("a %dx%d thumbnail shows the mermaid source:\n%s", size[0], size[1], text)
		}
		if !strings.ContainsAny(text, "╭┌─│+|") {
			t.Fatalf("a %dx%d thumbnail draws no diagram:\n%s", size[0], size[1], text)
		}
	}
}

func TestUJPictureFollowedByTextKeepsBoth(t *testing.T) {
	s := deckOf("## Cat\n\n![cat](cat.png) Our office cat, Miso\n").Slides[0]
	var kinds []BlockKind
	for _, b := range s.Blocks {
		kinds = append(kinds, b.Kind)
	}
	if len(s.Blocks) < 2 || s.Blocks[len(s.Blocks)-2].Kind != BlockImage || s.Blocks[len(s.Blocks)-1].Kind != BlockParagraph {
		t.Fatalf("blocks are %v, want a picture then a paragraph", kinds)
	}
	last := s.Blocks[len(s.Blocks)-1]
	var text strings.Builder
	for _, r := range last.Text {
		text.WriteString(r.Text)
	}
	if text.String() != "Our office cat, Miso" {
		t.Fatalf("paragraph text is %q", text.String())
	}
	if s.Blocks[len(s.Blocks)-2].Source != "cat.png" {
		t.Fatalf("picture source is %q", s.Blocks[len(s.Blocks)-2].Source)
	}
}

func TestUJExportedSlidesHaveNotesAndKeyHelp(t *testing.T) {
	page := ExportHTML(deckOf("# One\n\n<!-- notes: say hello -->\n\n---\n\n## Two\n"), theme.NewRegistry().GetOrDefault(""), "talk")
	for _, want := range []string{
		"case'n':case'N':notes.hidden=!notes.hidden",
		"case'?':keys.hidden=!keys.hidden",
		"['F','full screen']",
		"['N','speaker notes']",
		"Click','next",
		".printing .mdo-panel{display:none!important}",
		`<aside class="notes" hidden>say hello</aside>`,
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("exported slides lack %q", want)
		}
	}
}

func TestUJFrontMatterDurationIsRead(t *testing.T) {
	for source, want := range map[string]string{
		"---\nduration: 10m\n---\n# One\n":         "10m0s",
		"---\ndeck:\n  duration: 90\n---\n# One\n": "1h30m0s",
		"---\nduration: 1h30m\n---\n# One\n":       "1h30m0s",
		"---\nduration: soon\n---\n# One\n":        "0s",
	} {
		if got := deckOf(source).Meta.Duration.String(); got != want {
			t.Fatalf("%q gives %s, want %s", source, got, want)
		}
	}
}
