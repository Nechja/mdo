package ui

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const minTabStripWidth = 24

type viewSlot struct {
	id          string
	name        string
	glyph       string
	openCommand string
	active      bool
	detected    bool
	label       string
	w           int
}

type switcherDetectKey struct {
	docID      int
	version    uint64
	isMarkdown bool
	viewCount  int
}

type switcherLayoutKey struct {
	detect     switcherDetectKey
	viewID     string
	cursorLine int
	barWidth   int
	writeGlyph string
}

type switcherCache struct {
	detectKey switcherDetectKey
	detected  []bool
	layoutKey switcherLayoutKey
	slots     []viewSlot
	width     int
}

func (m *Model) tabStripWidth(barWidth int) int {
	if barWidth <= 0 {
		return 0
	}
	if _, w := m.viewSwitcher(barWidth); w > 0 {
		return barWidth - w - 2
	}
	return barWidth
}

func (m *Model) detectedViews(key switcherDetectKey, d plugin.Document, views []plugin.ViewSpec) []bool {
	if m.switcher.detectKey == key && len(m.switcher.detected) == len(views) {
		return m.switcher.detected
	}
	flags := make([]bool, len(views))
	for i, spec := range views {
		if !spec.Hidden && spec.Detected != nil {
			flags[i] = spec.Detected(d)
		}
	}
	m.switcher.detectKey = key
	m.switcher.detected = flags
	return flags
}

func (m *Model) viewSwitcher(barWidth int) ([]viewSlot, int) {
	t := m.currentTab()
	if t == nil || t.welcome || t.doc == nil || barWidth <= minTabStripWidth+2 {
		return nil, 0
	}
	views := m.registry.Views()
	if len(views) == 0 {
		return nil, 0
	}
	line := t.doc.Buffer().Cursor().Line
	writeGlyph := m.icons.Glyph(icons.Write)
	dKey := switcherDetectKey{
		docID:      t.doc.ID(),
		version:    t.doc.Buffer().Version(),
		isMarkdown: t.doc.Markdown().IsMarkdown(),
		viewCount:  len(views),
	}
	lKey := switcherLayoutKey{
		detect:     dKey,
		viewID:     t.viewID,
		cursorLine: line,
		barWidth:   barWidth,
		writeGlyph: writeGlyph,
	}
	if m.switcher.layoutKey == lKey {
		return m.switcher.slots, m.switcher.width
	}
	detected := m.detectedViews(dKey, t.doc, views)
	slots := []viewSlot{{
		name:   "Write",
		glyph:  writeGlyph,
		active: t.viewID == "",
	}}
	for i, spec := range views {
		if spec.Hidden {
			continue
		}
		if spec.Available != nil && !spec.Available(t.doc, line) {
			continue
		}
		slots = append(slots, viewSlot{
			id:          spec.ID,
			name:        spec.Name,
			glyph:       m.icons.Glyph(spec.Icon),
			openCommand: spec.OpenCommand,
			active:      t.viewID == spec.ID,
			detected:    detected[i],
		})
	}
	var out []viewSlot
	width := 0
	if len(slots) > 1 {
		avail := barWidth - minTabStripWidth - 2
		if labeled, w := layoutViewSlots(slots, true); w <= avail {
			out, width = labeled, w
		} else if compact, w := layoutViewSlots(slots, false); w <= avail {
			out, width = compact, w
		}
	}
	m.switcher.layoutKey = lKey
	m.switcher.slots = out
	m.switcher.width = width
	return out, width
}

func layoutViewSlots(slots []viewSlot, showLabels bool) ([]viewSlot, int) {
	out := make([]viewSlot, len(slots))
	total := 0
	for i, s := range slots {
		if showLabels && (s.active || s.detected) {
			s.label = " " + s.glyph + " " + s.name + " "
		} else {
			s.label = " " + s.glyph + " "
		}
		s.w = draw.TextWidth(s.label)
		total += s.w
		out[i] = s
	}
	return out, total
}

func (m *Model) drawViewSwitcher(c draw.Canvas, x int, slots []viewSlot) {
	styles := m.tabStyles(c)
	muted := c.StyleOn(theme.TextMuted, theme.TabBar).WithBG(styles.strip.BG)
	active := styles.active.With(draw.Bold)
	active.Underline, active.UL = draw.UnderlineNone, draw.Color{}
	detected := styles.inactive
	detected.Underline, detected.UL = draw.UnderlineNone, draw.Color{}
	for _, s := range slots {
		st := muted
		switch {
		case s.active:
			st = active
		case s.detected:
			st = detected
		}
		c.Text(x, 0, s.label, st)
		slot := s
		c.OnMouse(draw.Rect{X: x, W: slot.w, H: c.Height()}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				m.switchToView(slot)
			}
		})
		x += s.w
	}
}

func (m *Model) switchToView(slot viewSlot) {
	t := m.currentTab()
	if t == nil || t.welcome || t.doc == nil {
		return
	}
	if slot.id == "" {
		m.closeView(t.doc)
		return
	}
	if t.viewID == slot.id {
		return
	}
	if slot.openCommand != "" {
		m.runCommand(slot.openCommand)
		return
	}
	_ = m.openView(t.doc, slot.id, t.doc.Buffer().Cursor().Line)
}
