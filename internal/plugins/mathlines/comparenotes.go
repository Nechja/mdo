package mathlines

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
)

const shownCellChanges = 2

func (p *Plugin) registerCompareNotes() {
	remove := plugin.CompareNotesOf(p.h).Add(func(before, after string) string {
		return cellChanges(before, after, p.maxDecimals, p.arrow(), p.locale)
	})
	p.h.AddDeactivateHook(remove)
}

func cellChanges(before, after string, decimals int, arrow string, l locale.Locale) string {
	oldLines, nowLines := strings.Split(before, "\n"), strings.Split(after, "\n")
	old := parseTables(oldLines, decimals, sheet.WithNumbers(sheet.DocumentNumbers(oldLines, l)))
	now := parseTables(nowLines, decimals, sheet.WithNumbers(sheet.DocumentNumbers(nowLines, l)))
	oldTables, nowTables := old.indexes(), now.indexes()
	var changes []string
	for i := 0; i < min(len(oldTables), len(nowTables)); i++ {
		changes = append(changes, sheetChanges(old.book.Sheet(oldTables[i]), now.book.Sheet(nowTables[i]), arrow)...)
	}
	if len(changes) == 0 {
		return ""
	}
	if len(changes) > shownCellChanges {
		changes = append(changes[:shownCellChanges], strconv.Itoa(len(changes)-shownCellChanges)+" more")
	}
	return strings.Join(changes, " · ")
}

func rowKeys(sh *sheet.Sheet) map[string]int {
	keys := map[string]int{}
	for row := 1; row < sh.Rows(); row++ {
		key := displayText(sh, sheet.Ref{Row: row})
		if _, seen := keys[key]; !seen && key != "" {
			keys[key] = row
		}
	}
	return keys
}

func columnKeys(sh *sheet.Sheet) map[string]int {
	keys := map[string]int{}
	for col := 0; col < sh.Columns(); col++ {
		key := displayText(sh, sheet.Ref{Col: col})
		if _, seen := keys[key]; !seen {
			keys[key] = col
		}
	}
	return keys
}

func sheetChanges(old, now *sheet.Sheet, arrow string) []string {
	oldRows, oldColumns, nowRows := rowKeys(old), columnKeys(old), rowKeys(now)
	var out []string
	for row := 1; row < now.Rows(); row++ {
		key := displayText(now, sheet.Ref{Row: row})
		if key == "" || nowRows[key] != row {
			continue
		}
		was, ok := oldRows[key]
		if !ok {
			out = append(out, key+" added")
			continue
		}
		for col := 1; col < now.Columns(); col++ {
			header := displayText(now, sheet.Ref{Col: col})
			oldCol, ok := oldColumns[header]
			if !ok || oldCol == 0 {
				continue
			}
			before, after := displayText(old, sheet.Ref{Col: oldCol, Row: was}), displayText(now, sheet.Ref{Col: col, Row: row})
			if before != after {
				out = append(out, key+" "+header+" "+orBlank(before)+" "+arrow+" "+orBlank(after))
			}
		}
	}
	for row := 1; row < old.Rows(); row++ {
		key := displayText(old, sheet.Ref{Row: row})
		if _, kept := nowRows[key]; key != "" && !kept && oldRows[key] == row {
			out = append(out, key+" removed")
		}
	}
	return out
}

func orBlank(text string) string {
	if text == "" {
		return "(blank)"
	}
	return text
}
