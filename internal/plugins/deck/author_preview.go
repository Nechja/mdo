package deck

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type livePreview struct {
	p         *Plugin
	d         plugin.Document
	on        bool
	selection buffer.Selection
	version   uint64
}

func (p *Plugin) openLivePreview(d plugin.Document) *livePreview {
	b := d.Buffer()
	lp := &livePreview{p: p, d: d, selection: b.Selection(), version: b.Version()}
	lp.on = p.beginStagePreview(d)
	return lp
}

func (lp *livePreview) show(sp stagePreview) {
	if lp.on {
		lp.p.updateStagePreview(sp)
	}
}

func (lp *livePreview) close() {
	if !lp.on {
		return
	}
	lp.on = false
	lp.p.endStagePreview()
	b := lp.d.Buffer()
	if b.Version() == lp.version && b.Selection() != lp.selection {
		b.SetSelection(lp.selection)
	}
	lp.p.h.FocusEditor()
}

func previewBody(lines []string) string { return strings.Join(lines, "\n") }
