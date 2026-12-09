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
