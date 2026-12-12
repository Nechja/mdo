package draw

import (
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

func TestAllocBudgetFrameReset(t *testing.T) {
	th := theme.NewRegistry().GetOrDefault("rainbow-dark")
	ic := icons.New(icons.KindUnicode)
	f := &Frame{}
	bg := Style{BG: RGB(1, 2, 3)}
	f.Reset(200, 60, th, ic, bg)

	allocs := testing.AllocsPerRun(50, func() {
		f.Reset(200, 60, th, ic, bg)
	})
	if allocs > 0 {
		t.Fatalf("Frame.Reset allocated %.1f times per call, want 0", allocs)
	}
}
