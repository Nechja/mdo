package pixels

import (
	"sort"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type focusZone int

const (
	zoneCanvas focusZone = iota
	zoneRail
	zoneOptions
	zonePalette
	zoneHeader
	zoneCount
)

var zoneNames = map[focusZone]string{
	zoneRail: "Tools", zoneOptions: "Tool options", zonePalette: "Colours", zoneHeader: "View bar",
}

func (v *canvasView) zoneRect(z focusZone) draw.Rect {
	switch z {
	case zoneRail:
		return v.layout.rail
	case zoneOptions:
		return v.layout.options
	case zonePalette:
		return v.layout.palette
	case zoneHeader:
		return v.layout.header
	}
	return draw.Rect{}
}

func (v *canvasView) zoneHits(z focusZone) []hit {
	area := v.zoneRect(z)
	if area.Empty() {
		return nil
	}
	var out []hit
	for _, h := range v.hits {
		if area.Contains(h.rect.X, h.rect.Y) {
			out = append(out, h)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].rect, out[j].rect
		return a.Y < b.Y || a.Y == b.Y && a.X < b.X
	})
	return out
}

func (v *canvasView) cycleZone(step int) {
	z := v.zone
	for range zoneCount {
		z = (z + focusZone(step) + zoneCount) % zoneCount
		if z == zoneCanvas || len(v.zoneHits(z)) > 0 {
			break
		}
	}
	v.zone, v.zoneItem = z, 0
	if z == zoneCanvas {
		if v.zoom == 1 {
			v.p.h.SetStatusMessage("Canvas: arrows move, Space paints, Tab picks the half pixel, Shift+Tab moves to the tools")
			return
		}
		v.p.h.SetStatusMessage("Canvas: arrows move, Space paints, Tab moves to the tools")
		return
	}
	v.p.h.SetStatusMessage(zoneNames[z] + ": arrows choose, Enter picks, Tab moves on, Esc back to the canvas")
}

func (v *canvasView) focusedHit() (hit, bool) {
	hits := v.zoneHits(v.zone)
	if len(hits) == 0 {
		return hit{}, false
	}
	v.zoneItem = min(max(v.zoneItem, 0), len(hits)-1)
	return hits[v.zoneItem], true
}

func (v *canvasView) zoneKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "tab":
		if v.zone == zoneCanvas && v.zoom == 1 {
			return false
		}
		v.cycleZone(1)
		return true
	case "shift+tab":
		v.cycleZone(-1)
		return true
	}
	if v.zone == zoneCanvas {
		return false
	}
	switch e.Key {
	case "esc":
		v.zone = zoneCanvas
		v.p.h.SetStatusMessage("")
		return true
	case "left", "up":
		v.zoneItem = max(0, v.zoneItem-1)
	case "right", "down":
		v.zoneItem = min(v.zoneItem+1, max(0, len(v.zoneHits(v.zone))-1))
	case "home":
		v.zoneItem = 0
	case "end":
		v.zoneItem = max(0, len(v.zoneHits(v.zone))-1)
	}
	switch e.Key {
	case "left", "up", "right", "down", "home", "end":
		if h, ok := v.focusedHit(); ok && h.tip != "" {
			v.p.h.SetStatusMessage(h.tip)
		}
		return true
	case "enter", "space":
		if h, ok := v.focusedHit(); ok {
			v.finishPen()
			h.run(plugin.MouseEvent{X: h.rect.X, Y: h.rect.Y, Action: draw.MousePress, Button: draw.ButtonLeft, Clicks: 1})
		}
	default:
		return false
	}
	return true
}

func (v *canvasView) drawFocus(c draw.Canvas) {
	if v.zone == zoneCanvas {
		return
	}
	h, ok := v.focusedHit()
	if !ok {
		return
	}
	c.Restyle(h.rect, func(st draw.Style) draw.Style { return st.With(draw.Reverse | draw.Bold) })
}
