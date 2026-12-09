package deck

import (
	"fmt"
	"strings"

	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

type stagePreview struct {
	Body       string
	HasBody    bool
	Theme      string
	Look       string
	Style      slide.Style
	Transition string
}

func (p *Plugin) beginStagePreview(d plugin.Document) bool {
	if p.stage == nil || p.stage.doc != d || p.stage.closed {
		p.start = startAtLine
		if err := p.h.OpenView(d, viewID, d.Buffer().Cursor().Line); err != nil {
			return false
		}
		if p.stage == nil {
			return false
		}
		p.stage.previewOpened = true
	}
	p.stage.preview = &stagePreview{}
	return true
}

func (p *Plugin) updateStagePreview(sp stagePreview) {
	v := p.stage
	if v == nil || v.closed || v.preview == nil {
		return
	}
	v.setPreview(sp)
}

func (p *Plugin) endStagePreview() {
	v := p.stage
	if v == nil || v.closed || v.preview == nil {
		return
	}
	v.clearPreview()
	if v.previewOpened {
		v.previewOpened = false
		v.exit()
	}
}

func (v *presenter) setPreview(sp stagePreview) {
	v.preview = &sp
	v.previewPage, v.previewKey = nil, ""
	v.applyDeckTheme(v.state())
	if sp.Transition != "" {
		v.replay(sp.Transition)
	}
}

func (v *presenter) clearPreview() {
	v.preview = nil
	v.previewPage, v.previewKey = nil, ""
	v.applyDeckTheme(v.state())
}

func (v *presenter) pageFor(st *docState, width, height int) *slide.Page {
	sp := v.preview
	if sp == nil || !sp.HasBody && sp.Style.Empty() || v.index < 0 || v.index >= st.count() {
		return v.p.page(st, v.index, width, height, false)
	}
	v.p.recheckPictures(false)
	th := v.p.h.Theme()
	span := st.slides[v.index]
	body := slide.Body(st.lines, span)
	if sp.HasBody {
		body = strings.Split(sp.Body, "\n")
	}
	inherited := st.inherited(v.index)
	key := fmt.Sprintf("%d\x00%d\x00%d\x00%p\x00%v\x00%d\x00%v\x00%v\x00%s", v.index, width, height, th, sp.Style, v.p.pictureEpoch, st.meta, inherited, strings.Join(body, "\n"))
	if v.previewPage != nil && v.previewKey == key {
		return v.previewPage
	}
	s := slide.ParseOne(body, v.index, span, st.meta, inherited)
	style := sp.Style.Over(s.Spot.Over(inherited))
	page := slide.Render(s, slide.Options{Width: width, Height: height, Theme: th, Icons: v.p.h.Icons(), Meta: st.meta, Style: style, Picture: v.p.pictureResolver(st.dir), Diagram: v.p.drawDiagram})
	v.previewPage, v.previewKey = page, key
	return page
}
