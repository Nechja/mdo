package diagrams

import (
	"testing"

	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type iconHost struct{ plugin.Host }

func (iconHost) Icons() icons.Set { return icons.New(icons.KindUnicode) }

func TestStalePreviewsKeepOneEntryPerBlockAndForgetBlocksThatMoved(t *testing.T) {
	p := New()
	p.h = iconHost{}
	body := []string{"flowchart LR", "    a --> b"}
	for width := 30; width < 130; width++ {
		p.previewFor(1, 4, body, width, previewMaxRows)
		p.previewFor(1, 4, body, 0, 0)
	}
	for start := 5; start < 105; start++ {
		p.previewFor(1, start, body, 80, previewMaxRows)
		p.pruneStale(1, []int{start})
	}
	p.previewFor(2, 0, body, 80, previewMaxRows)
	if len(p.stale) != 2 {
		t.Fatalf("stale previews = %d, want one for the moved block and one for the other document", len(p.stale))
	}
	if _, ok := p.stale[staleKey{1, 104, true}]; !ok {
		t.Fatalf("the block's current preview was pruned: %v", p.stale)
	}
}
