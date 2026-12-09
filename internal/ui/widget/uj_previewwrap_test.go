package widget

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJPickerPreviewCanWrapParagraphs(t *testing.T) {
	long := "We leave on Friday morning and drive to the coast with the dogs, stopping for lunch somewhere quiet along the way before the ferry."
	for _, wrap := range []bool{false, true} {
		p := NewPicker(plugin.PickOptions{
			Items: []plugin.PickItem{{Label: "Today 09:00"}}, WrapPreview: wrap,
			Preview: func(plugin.PickItem) []string { return []string{long} },
		}, nil)
		f := newFrame(110, 12)
		p.Draw(f.Canvas(), true)
		text := f.PlainText()
		if got := strings.Contains(text, "the ferry."); got != wrap {
			t.Fatalf("wrap=%v shows the end of the paragraph: %v\n%s", wrap, got, text)
		}
	}
}
