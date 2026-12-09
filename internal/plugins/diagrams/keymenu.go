package diagrams

import "mdoffice/internal/plugin"

func (v *diagramView) KeyMenu() (x, y int, items []plugin.MenuItem) {
	at, ok := v.itemCenter(v.focus)
	if !ok {
		at = v.scenePoint(v.canvas.X+v.canvas.W/2, v.canvas.Y+v.canvas.H/2)
	}
	x, y = v.toScreen(at)
	return x, y, v.contextItems(at)
}
