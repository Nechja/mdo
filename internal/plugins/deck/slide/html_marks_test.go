package slide

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func TestCodeMarkGroupsBecomeSlideSteps(t *testing.T) {
	d := deckOf("## Walk\n\n- intro\n<!-- pause -->\n\n```go {1|3-4,9|2,3}\na\nb\nc\nd\n```\n")
	s := d.Slides[0]
	var code Block
	for _, b := range s.Blocks {
		if b.Kind == BlockCode {
			code = b
		}
	}
	got := markSteps(code)
	base := code.Step
	want := [][]int{{base}, {base + 2}, {base + 1, base + 2}, {base + 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("line steps %v, want %v (block step %d)", got, want, base)
	}
	if steps := slideSteps(s); steps != base+3 {
		t.Fatalf("slide has %d steps, want %d so every group is reachable", steps, base+3)
	}
	out := ExportHTML(d, theme.NewRegistry().GetOrDefault("rainbow-dark"), "x")
	if !strings.Contains(out, `data-marks="`+strconv.Itoa(base)+"-"+strconv.Itoa(base+2)+`"`) || !strings.Contains(out, `<span class="line mark on" data-on="`+strconv.Itoa(base)+`">`) {
		t.Fatalf("marked code markup is wrong:\n%s", out[strings.Index(out, "<pre"):])
	}
}

func TestExportedLinksAndPicturesNeverRunScript(t *testing.T) {
	d := deckOf("## Links\n\n[one](\x01javascript:alert(1)) [two](JaVa\tScRiPt:alert(2)) [three](data:text/html,x) [ok](https://example.org/a) [mail](mailto:a@b.c) [rel](notes/next.html)\n\n![bad](\x01javascript:alert(3))\n\n![svg](data:image/svg+xml,<svg>)\n\n<https://example.org/auto>\n")
	out := ExportHTML(d, theme.NewRegistry().GetOrDefault("rainbow-dark"), "x")
	lower := strings.ToLower(out)
	for _, bad := range []string{"javascript:", "data:text/html", "data:image/svg+xml,"} {
		if strings.Contains(lower, bad) {
			t.Errorf("the export still carries %q", bad)
		}
	}
	for _, kept := range []string{`href="https://example.org/a"`, `href="mailto:a@b.c"`, `href="notes/next.html"`, `href="https://example.org/auto"`, `<span class="missing-picture">bad</span>`} {
		if !strings.Contains(out, kept) {
			t.Errorf("the export lost %s", kept)
		}
	}
}
