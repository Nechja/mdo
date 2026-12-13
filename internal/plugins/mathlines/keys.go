package mathlines

import (
	"slices"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

func (p *Plugin) gridKey(g *gridView, key string, editing bool) bool {
	for _, command := range p.commands {
		if editing && !command.whileEditing {
			continue
		}
		if !slices.Contains(p.h.AllCommandKeys(command.id), key) {
			continue
		}
		if command.enabled != nil && !command.enabled(g) {
			if command.refusal == "" {
				continue
			}
			g.p.h.SetStatusMessage(command.refusal)
			return true
		}
		command.run(g)
		return true
	}
	return false
}

func (g *gridView) presetNavKey(key string) string {
	switch settings.NormalizeKeymap(g.p.h.Settings().Keymap) {
	case settings.KeymapThePro:
		switch key {
		case "alt+h":
			return "left"
		case "alt+j":
			return "down"
		case "alt+k":
			return "up"
		case "alt+l":
			return "right"
		}
	case settings.KeymapTheWizard:
		switch key {
		case "ctrl+b":
			return "left"
		case "ctrl+n":
			return "down"
		case "ctrl+p":
			return "up"
		case "ctrl+f":
			return "right"
		case "ctrl+a":
			return "home"
		case "ctrl+e":
			return "end"
		}
	}
	return key
}

func (g *gridView) navigate(key string) bool {
	key = g.presetNavKey(key)
	extend := strings.Contains(key, "shift+")
	plain := strings.Replace(key, "shift+", "", 1)
	last := sheet.Ref{Col: g.sh.Columns() - 1, Row: g.sh.Rows() - 1}
	tabStart := g.tabStart
	g.tabStart = -1
	switch plain {
	case "left":
		g.move(-1, 0, extend)
	case "right":
		g.move(1, 0, extend)
	case "up":
		g.move(0, -1, extend)
	case "down":
		if extend || g.cur.Row < last.Row {
			g.move(0, 1, extend)
		} else {
			g.growPastLastRow()
		}
	case "tab":
		if extend {
			g.move(-1, 0, false)
		} else {
			g.tabStart = tabStart
			if g.cur.Col == last.Col {
				g.hintLastColumn()
			}
			g.move(1, 0, false)
		}
	case "home":
		g.moveTo(sheet.Ref{Row: g.cur.Row}, extend)
	case "end":
		g.moveTo(sheet.Ref{Col: last.Col, Row: g.cur.Row}, extend)
	case "ctrl+home":
		g.moveTo(sheet.Ref{}, extend)
	case "ctrl+end":
		g.moveTo(last, extend)
	case "ctrl+left":
		g.moveTo(g.dataEdge(-1, 0), extend)
	case "ctrl+right":
		g.moveTo(g.dataEdge(1, 0), extend)
	case "ctrl+up":
		g.moveTo(g.dataEdge(0, -1), extend)
	case "ctrl+down":
		g.moveTo(g.dataEdge(0, 1), extend)
	case "pgup":
		g.move(0, -g.pageRows(), extend)
	case "pgdown":
		g.move(0, g.pageRows(), extend)
	default:
		g.tabStart = tabStart
		return false
	}
	return true
}

func (g *gridView) HandleKey(e plugin.KeyEvent) bool {
	g.notice = ""
	handled := g.handleKey(e)
	g.dropUnusedGrowth(false)
	return handled
}

func (g *gridView) handleKey(e plugin.KeyEvent) bool {
	key := keys.Normalize(e.Key)
	switch {
	case g.nameBox != nil:
		return g.nameBoxKey(e)
	case g.finder != nil:
		return g.findKey(e)
	case g.edit != nil:
		return g.editKey(e)
	}
	if slices.Contains(g.p.h.AllCommandKeys("file.save"), key) {
		g.leaveSpareRowOut()
		return false
	}
	resuming := g.spare != nil
	g.resumeSpareRow(key, strings.TrimSpace(e.Text) != "")
	if resuming && (key == "enter" || key == "down") && g.spare == nil && g.grown.set {
		return true
	}
	if key == "shift+enter" {
		g.move(0, -1, false)
		return true
	}
	if g.navigate(key) || g.p.gridKey(g, key, false) {
		return true
	}
	switch key {
	case "enter":
		if g.tabStart < 0 {
			g.editCurrent()
			break
		}
		start := g.tabStart
		g.tabStart = -1
		g.addRowBelow(g.cur.Row, false)
		g.moveTo(g.clampRef(sheet.Ref{Col: start, Row: g.cur.Row + 1}), false)
	case "backspace":
		g.clearSelection()
	case "esc":
		switch {
		case g.cancelCut():
		case g.anchor != g.cur:
			g.moveTo(g.cur, false)
			g.p.h.SetStatusMessage("Selection cleared, Esc again returns to Write")
		default:
			g.p.h.CloseView(g.doc)
			if reopen := g.p.h.CommandKeys(commandOpen); reopen != "" {
				g.p.h.ToastHere(plugin.ToastInfo, "Back to editing text · "+reopen+" reopens the sheet")
			}
		}
	default:
		if e.Text == "" || strings.TrimSpace(e.Text) == "" {
			return false
		}
		if g.autoFilled(g.cur) && g.anchor == g.cur {
			g.typeOverFilled(e.Text)
			return true
		}
		g.beginEdit(e.Text, true)
	}
	return true
}

func (g *gridView) growPastLastRow() {
	row := g.cur.Row
	if row >= 2 && g.sh.AggregatesRowsAbove(row) {
		row--
	}
	if row < 1 || !g.addRowBelow(row, false) {
		g.hintGrowth("Last row", "insert-row-below", "a row")
		return
	}
	g.moveTo(sheet.Ref{Col: g.cur.Col, Row: row + 1}, false)
}
