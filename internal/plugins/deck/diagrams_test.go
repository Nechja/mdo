package deck

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

type laterHost struct {
	thumbHost
	jobs    []func()
	redraws int
}

func (h *laterHost) Go(work func() any, done func(any)) {
	h.jobs = append(h.jobs, func() { done(work()) })
}

func (h *laterHost) Redraw() { h.redraws++ }

func (h *laterHost) finish() {
	jobs := h.jobs
	h.jobs = nil
	for _, job := range jobs {
		job()
	}
}

func bigFlowchart(n int) string {
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart TD\n")
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, "  N%d --> N%d\n", i-1, i)
	}
	b.WriteString("```\n")
	return b.String()
}

func TestABigDiagramIsDrawnOffTheUIAndShowsItsCodeUntilThen(t *testing.T) {
	h := &laterHost{thumbHost: thumbHost{th: theme.NewRegistry().GetOrDefault("rainbow-dark"), ic: icons.New(icons.KindUnicode)}}
	p := New()
	p.h = h
	st := stateOf("## Flow\n\n" + bigFlowchart(30))
	first := p.page(st, 0, 200, 260, false)
	if len(h.jobs) != 1 {
		t.Fatalf("%d background jobs for one big diagram, want 1", len(h.jobs))
	}
	if !strings.Contains(first.Text(0), "flowchart TD") {
		t.Fatalf("while drawing, the slide should show the code:\n%s", first.Text(0))
	}
	again := p.page(st, 0, 200, 260, false)
	if len(h.jobs) != 1 || again != first {
		t.Fatal("asking again while drawing started a second job or rendered again")
	}
	h.finish()
	if h.redraws == 0 {
		t.Fatal("finishing the drawing did not ask for a redraw")
	}
	done := p.page(st, 0, 200, 260, false)
	if strings.Contains(done.Text(0), "flowchart TD") || !strings.Contains(done.Text(0), "N29") {
		t.Fatalf("after drawing, the slide should show the diagram:\n%s", done.Text(0))
	}
	if len(h.jobs) != 0 {
		t.Fatal("a drawn diagram was drawn again")
	}
}

func TestASmallDiagramIsDrawnAtOnce(t *testing.T) {
	h := &laterHost{thumbHost: thumbHost{th: theme.NewRegistry().GetOrDefault("rainbow-dark"), ic: icons.New(icons.KindUnicode)}}
	p := New()
	p.h = h
	page := p.page(stateOf("## Flow\n\n"+bigFlowchart(3)), 0, 120, 40, false)
	if len(h.jobs) != 0 || strings.Contains(page.Text(0), "flowchart TD") || !strings.Contains(page.Text(0), "N2") {
		t.Fatalf("a small diagram should draw on the spot:\n%s", page.Text(0))
	}
}

func TestOnlyAFewBigDiagramsAreDrawnAtOnce(t *testing.T) {
	h := &laterHost{thumbHost: thumbHost{th: theme.NewRegistry().GetOrDefault("rainbow-dark"), ic: icons.New(icons.KindUnicode)}}
	p := New()
	p.h = h
	for n := 30; n < 40; n++ {
		p.page(stateOf("## Flow\n\n"+bigFlowchart(n)), 0, 200, 260, false)
	}
	if len(h.jobs) > drawingLimit {
		t.Fatalf("%d diagrams drawing at once, want at most %d", len(h.jobs), drawingLimit)
	}
	h.finish()
	p.page(stateOf("## Flow\n\n"+bigFlowchart(39)), 0, 200, 260, false)
	if len(h.jobs) != 1 {
		t.Fatalf("once the drawings finished the latest diagram should start, %d jobs", len(h.jobs))
	}
}
