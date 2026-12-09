package mathlines

import "mdoffice/internal/plugin"

func (g *gridView) KeyMenu() (x, y int, items []plugin.MenuItem) {
	g.commitEdit()
	if slot, ok := g.lay.slotOf(g.cur.Col); ok {
		x = slot.x
	}
	if row, visible := g.rowY(g.cur.Row); visible {
		y = row
	}
	return x, y, g.cellMenu()
}
