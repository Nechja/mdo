package deck

import (
	"mdoffice/internal/core/locale"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

type thumbHost struct {
	plugin.Host
	th *theme.Theme
	ic icons.Set
}

func (h thumbHost) Theme() *theme.Theme { return h.th }
func (h thumbHost) Icons() icons.Set    { return h.ic }

func stateOf(source string) *docState {
	st := &docState{lines: strings.Split(source, "\n")}
	st.meta, st.slides = slide.Outline(st.lines, locale.Locale{})
	return st
}

func thumbs(p *Plugin, st *docState) []*slide.Page {
	out := make([]*slide.Page, st.count())
	for i := range out {
		out[i] = p.page(st, i, 24, 6, true)
	}
	return out
}

func TestThumbnailsRecomputeOnlyTheEditedSlide(t *testing.T) {
	p := New()
	p.h = thumbHost{th: theme.NewRegistry().GetOrDefault("rainbow-dark"), ic: icons.New(icons.KindUnicode)}
	source := "# One\n\nalpha\n\n---\n\n## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n\n---\n\n## Four\n\ndelta\n"
	before := thumbs(p, stateOf(source))
	edited := thumbs(p, stateOf(strings.Replace(source, "gamma", "gamma ray", 1)))
	for i := range before {
		same := before[i] == edited[i]
		if i == 2 && same {
			t.Fatalf("the edited slide kept its stale thumbnail")
		}
		if i != 2 && !same {
			t.Fatalf("slide %d was rendered again although only slide 3 changed", i+1)
		}
	}
	if !strings.Contains(edited[2].Text(1<<20), "gamma ray") {
		t.Fatalf("the new thumbnail does not show the edit:\n%s", edited[2].Text(1<<20))
	}
	grown := strings.Replace(strings.Replace(source, "gamma", "gamma ray", 1), "alpha", "alpha\n\nmore\n\nlines", 1)
	shifted := thumbs(p, stateOf(grown))
	for i := 1; i < len(shifted); i++ {
		if shifted[i] != edited[i] {
			t.Fatalf("slide %d was rendered again because lines were added above it", i+1)
		}
	}
	p.h = thumbHost{th: theme.NewRegistry().GetOrDefault("rainbow-light"), ic: icons.New(icons.KindUnicode)}
	if relit := thumbs(p, stateOf(source)); relit[1] == before[1] {
		t.Fatalf("a theme change must redraw the thumbnails")
	}
}
