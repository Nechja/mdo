package mathlines

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/sheet"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
	"mdoffice/internal/ui/widget"
)

type pointRef struct {
	start, end   int
	anchor, head sheet.Ref
	table        int
}

type cellEditor struct {
	ref       sheet.Ref
	home      int
	original  string
	input     *widget.Input
	typed     bool
	inBar     bool
	point     *pointRef
	names     *widget.CompletionList
	namesAt   int
	dismissed string
	scroll    int
	barScroll int
}

func (ed *cellEditor) value() string { return ed.input.Value() }

func (ed *cellEditor) caret() int { return ed.input.Cursor() }

func (ed *cellEditor) namesShown() bool { return ed.namesAt >= 0 && len(ed.names.Items()) > 0 }

func (g *gridView) beginEdit(initial string, typed bool) {
	g.nameBox = nil
	g.anchor = g.cur
	ed := &cellEditor{ref: g.cur, home: g.table, original: editableText(g.sh, g.cur), input: widget.NewInput(), typed: typed, names: widget.NewCompletionList(), namesAt: -1}
	ed.input.SetValue(initial)
	ed.names.OnAccept = func(item plugin.CompletionItem) { g.acceptName(item.Label) }
	g.edit = ed
	g.reveal = true
	g.refreshNames()
}

func (g *gridView) editCurrent() { g.beginEdit(editableText(g.sh, g.cur), false) }

func (g *gridView) away() bool { return g.edit != nil && g.edit.home != g.table }

func (g *gridView) returnHome() {
	ed := g.edit
	if ed == nil || ed.home == g.table {
		return
	}
	g.edit = nil
	g.show(ed.home)
	g.edit = ed
	g.cur, g.anchor = ed.ref, ed.ref
}

func (g *gridView) cancelEdit() {
	g.returnHome()
	g.edit = nil
}

func (g *gridView) visit(table int) {
	ed := g.edit
	if table != ed.home && g.set.book.Sheet(table).Name() == "" {
		g.p.h.Toast(plugin.ToastWarn, "Name "+g.set.label(table)+" to refer to it from another sheet")
		return
	}
	if pt := ed.point; pt != nil {
		value := ed.value()
		ed.input.SetValue(value[:pt.start] + value[pt.end:])
		ed.input.SetCursor(pt.start)
		ed.point = nil
	}
	ed.namesAt = -1
	ed.inBar = table != ed.home
	g.edit = nil
	g.show(table)
	g.edit = ed
	if table == ed.home {
		g.cur, g.anchor = ed.ref, ed.ref
	}
}

func (g *gridView) commitEdit() (clean bool) { return g.commitEditGrowing(false, false) }

func (g *gridView) commitEditGrowing(grow, tabRun bool) (clean bool) {
	ed := g.edit
	if ed == nil {
		return true
	}
	g.returnHome()
	g.edit = nil
	g.cur, g.anchor = ed.ref, ed.ref
	replaced := g.sh.IsFormula(ed.ref) && strings.TrimSpace(ed.value()) != "" && !isFormulaText(ed.value())
	was := g.sh.Value(ed.ref)
	changed, err := g.sh.SetCell(ed.ref, ed.value())
	if !g.report("Edit cell", err) {
		return false
	}
	if replaced {
		g.keepLayout(ed.ref, was)
		g.p.h.SetStatusMessage("Replaced the formula in " + ed.ref.String() + " · " + g.p.h.CommandKeys(gridID("undo")) + " to undo")
	}
	if kept := g.sh.KeepOutOfTotalsBelow(ed.ref); len(kept) > 0 {
		g.p.h.SetStatusMessage("Kept row " + strconv.Itoa(ed.ref.Row+1) + " out of the total in " + kept[0].String())
	}
	_, failed := g.sh.FormulaError(ed.ref)
	g.offerNaming(ed.ref)
	var before [][]string
	if !failed && grow {
		before = g.bookLines()
	}
	grew := !failed && grow && changed != nil && g.growBelow(ed.ref.Row, tabRun)
	if changed != nil || grew {
		g.write("Edit cell")
	}
	if grew {
		g.markGrown(ed.ref.Row+1, before)
	}
	return !failed
}

func (g *gridView) keepLayout(ref sheet.Ref, was sheet.Value) {
	now := g.sh.Value(ref)
	if was.Kind != sheet.KindNumber || now.Kind != sheet.KindNumber || now.Layout != sheet.LayoutGeneral {
		return
	}
	switch was.Layout {
	case sheet.LayoutCurrency, sheet.LayoutGrouped, sheet.LayoutPlaces:
		was.Num = now.Num
		_, _ = g.sh.SetCell(ref, sheet.LocalNumber(sheet.FormatValue(was, g.p.maxDecimals), g.sh.DecimalComma()))
	}
}

func (g *gridView) insertToday() {
	today := time.Now().Format("2006-01-02")
	if ed := g.edit; ed != nil {
		ed.point = nil
		value, caret := ed.value(), ed.caret()
		ed.input.SetValue(value[:caret] + today + value[caret:])
		ed.input.SetCursor(caret + len(today))
		g.refreshNames()
		return
	}
	g.beginEdit(today, true)
}

func (g *gridView) rowBlank(row int) bool {
	for col := 0; col < g.sh.Columns(); col++ {
		if !g.empty(sheet.Ref{Col: col, Row: row}) {
			return false
		}
	}
	return true
}

func (g *gridView) growBelow(row int, tabRun bool) bool {
	next := row + 1
	switch {
	case g.rowBlank(row):
		return false
	case g.sh.AggregatesRowsAbove(row) && !(tabRun && next == g.sh.Rows()):
		return false
	case next == g.sh.Rows():
	case g.sh.AggregatesRowsAbove(next) && row >= 1:
	default:
		return false
	}
	if g.set.book.ExtendRows(g.table, next) != nil {
		return false
	}
	g.sh.FillFormulasFromAbove(next)
	return true
}

func (g *gridView) addRowBelow(row int, tabRun bool) bool {
	before := g.bookLines()
	if !g.growBelow(row, tabRun) {
		return false
	}
	g.write("Add row")
	g.markGrown(row+1, before)
	return true
}

func (g *gridView) markGrown(row int, before [][]string) {
	g.grown = grownRow{table: g.table, row: row, version: g.doc.Buffer().Version(), set: true, before: before}
}

type spareRow struct {
	table int
	at    sheet.Ref
}

func (g *gridView) leaveSpareRowOut() {
	grown := g.grown
	if !grown.set || grown.table != g.table || g.cur.Row != grown.row || grown.version != g.doc.Buffer().Version() || g.edit != nil {
		return
	}
	at := sheet.Ref{Col: g.cur.Col, Row: grown.row - 1}
	g.dropUnusedGrowth(true)
	if g.grown.set || g.sh.Rows() <= at.Row {
		return
	}
	g.moveTo(at, false)
	g.spare = &spareRow{table: g.table, at: at}
}

func (g *gridView) resumeSpareRow(key string, typed bool) {
	spare := g.spare
	g.spare = nil
	if spare == nil || spare.table != g.table || g.cur != spare.at || g.anchor != g.cur {
		return
	}
	if (typed || key == "enter" || key == "down") && g.addRowBelow(spare.at.Row, false) {
		g.moveTo(sheet.Ref{Col: spare.at.Col, Row: spare.at.Row + 1}, false)
	}
}

type grownRow struct {
	table, row int
	version    uint64
	set        bool
	before     [][]string
}

func (g *gridView) bookLines() [][]string {
	lines := make([][]string, g.set.book.Tables())
	for table := range lines {
		lines[table] = g.set.book.Sheet(table).Lines()
	}
	return lines
}

func (g *gridView) dropUnusedGrowth(leaving bool) {
	grown := g.grown
	if !grown.set || g.edit != nil || g.nameBox != nil || g.drag.kind != dragNone || (!leaving && g.cur.Row == grown.row && g.table == grown.table) {
		return
	}
	g.grown = grownRow{}
	book := g.set.book
	if len(grown.before) != book.Tables() || grown.version != g.doc.Buffer().Version() || grown.row >= book.Sheet(grown.table).Rows() {
		return
	}
	b := g.doc.Buffer()
	var edits []buffer.Edit
	for table, lines := range grown.before {
		span := book.Span(table)
		if sameLines(b, span, lines) {
			continue
		}
		edits = append(edits, buffer.Edit{
			Range: buffer.Range{Start: buffer.Pos{Line: span.First}, End: buffer.Pos{Line: span.End - 1, Col: len(b.Line(span.End - 1))}},
			Text:  strings.Join(lines, "\n"),
		})
	}
	first := g.span().First
	if grownSpan := book.Span(grown.table); grownSpan.First < first {
		first -= grownSpan.End - grownSpan.First - len(grown.before[grown.table])
	}
	same := grown.table == g.table
	g.expectLine = first
	err := g.doc.Apply(edits)
	g.expectLine = -1
	if !g.report("Remove unused row", err) || !same {
		return
	}
	for _, ref := range []*sheet.Ref{&g.cur, &g.anchor} {
		if ref.Row > grown.row {
			ref.Row--
		}
	}
	g.cur, g.anchor = g.clampRef(g.cur), g.clampRef(g.anchor)
}

func (g *gridView) commitAndMove(dCol, dRow int) {
	if g.commitEdit() {
		g.move(dCol, dRow, false)
	}
	g.reveal = true
}

func (g *gridView) commitAndReturn() {
	start := g.tabStart
	g.tabStart = -1
	tabRun := start >= 0
	if !g.commitEditGrowing(tabRun || g.edit != nil && g.edit.original == "", tabRun) {
		g.reveal = true
		return
	}
	if tabRun && g.cur.Row == g.sh.Rows()-1 {
		g.addRowBelow(g.cur.Row, true)
	}
	col := g.cur.Col
	if start >= 0 {
		col = start
	}
	g.moveTo(sheet.Ref{Col: col, Row: g.cur.Row + 1}, false)
}

func (g *gridView) refreshNames() {
	ed := g.edit
	if ed == nil {
		return
	}
	start, prefix, ok := functionPrefix(ed.value(), ed.caret())
	ok = ok && !g.away()
	if !ok || prefix == ed.dismissed {
		ed.namesAt = -1
		if !ok {
			ed.dismissed = ""
		}
		return
	}
	ed.dismissed = ""
	names := matchingFunctions(prefix)
	if len(names) == 1 && strings.EqualFold(names[0], prefix) && strings.HasPrefix(ed.value()[ed.caret():], "(") {
		names = nil
	}
	previous, _ := ed.names.Selected()
	items := make([]plugin.CompletionItem, len(names))
	keep := 0
	for i, name := range names {
		positions := make([]int, len(prefix))
		for j := range positions {
			positions[j] = j
		}
		items[i] = plugin.CompletionItem{Label: name, Detail: hintFor(name).signature, Positions: positions}
		if name == previous.Label {
			keep = i
		}
	}
	ed.names.SetItems(items)
	ed.names.Move(keep)
	ed.namesAt = start
}

func (g *gridView) acceptName(name string) {
	ed := g.edit
	if ed == nil || ed.namesAt < 0 {
		return
	}
	value, caret := ed.value(), ed.caret()
	insert := name
	if !strings.HasPrefix(value[caret:], "(") {
		insert += "("
	}
	ed.input.SetValue(value[:ed.namesAt] + insert + value[caret:])
	ed.input.SetCursor(ed.namesAt + len(insert))
	ed.namesAt = -1
	ed.point = nil
}

func (g *gridView) insertFunction(name string) {
	if g.edit == nil {
		g.beginEdit("=", true)
	}
	ed := g.edit
	ed.point = nil
	value, caret := ed.value(), ed.caret()
	if !isFormulaText(value) {
		value, caret = "="+value, caret+1
	}
	if start, _, ok := functionPrefix(value, caret); ok {
		value, caret = value[:start]+value[caret:], start
	}
	ed.input.SetValue(value[:caret] + name + "(" + value[caret:])
	ed.input.SetCursor(caret + len(name) + 1)
	ed.namesAt = -1
}

func (g *gridView) canPoint() bool {
	ed := g.edit
	return ed != nil && (ed.point != nil || acceptsReference(ed.value(), ed.caret()))
}

func (g *gridView) writePoint() {
	ed := g.edit
	pt := ed.point
	text := areaOf(pt.anchor, pt.head).text()
	if pt.table != ed.home {
		text = g.set.book.Sheet(pt.table).Name() + "!" + text
	}
	value := ed.value()
	ed.input.SetValue(value[:pt.start] + text + value[pt.end:])
	pt.end = pt.start + len(text)
	ed.input.SetCursor(pt.end)
	ed.namesAt = -1
	g.reveal = true
}

func (g *gridView) pointAt(ref sheet.Ref, extend bool) {
	ed := g.edit
	ref = g.clampRef(ref)
	if ed.point == nil {
		ed.point = &pointRef{start: ed.caret(), end: ed.caret(), anchor: ref, table: g.table}
		extend = false
	}
	if !extend {
		ed.point.anchor = ref
	}
	ed.point.head = ref
	g.writePoint()
}

func (g *gridView) pointMove(dCol, dRow int, extend bool) {
	ed := g.edit
	from := ed.ref
	switch {
	case ed.point != nil:
		from = ed.point.head
	case g.away():
		from = g.cur
	}
	g.pointAt(sheet.Ref{Col: from.Col + dCol, Row: from.Row + dRow}, extend && ed.point != nil)
}

var arrowDeltas = map[string][2]int{
	"left": {-1, 0}, "right": {1, 0}, "up": {0, -1}, "down": {0, 1},
}

func (g *gridView) editArrow(key string) bool {
	ed := g.edit
	extend := strings.HasPrefix(key, "shift+")
	delta, ok := arrowDeltas[strings.TrimPrefix(key, "shift+")]
	if !ok {
		return false
	}
	vertical := delta[1] != 0
	switch {
	case ed.point != nil, g.canPoint() && (ed.typed || vertical):
		g.pointMove(delta[0], delta[1], extend)
	case ed.typed && !extend:
		g.tabStart = -1
		g.commitAndMove(delta[0], delta[1])
	case vertical:
	default:
		return false
	}
	return true
}

func (g *gridView) namesKey(e plugin.KeyEvent) bool {
	ed := g.edit
	if !ed.namesShown() {
		return false
	}
	switch e.Key {
	case "up":
		ed.names.Move(-1)
	case "down":
		ed.names.Move(1)
	case "tab":
		if item, ok := ed.names.Selected(); ok {
			g.acceptName(item.Label)
		}
	case "esc":
		_, ed.dismissed, _ = functionPrefix(ed.value(), ed.caret())
		ed.namesAt = -1
	default:
		return false
	}
	return true
}

func (g *gridView) editKey(e plugin.KeyEvent) bool {
	ed := g.edit
	key := keys.Normalize(e.Key)
	if g.namesKey(e) {
		return true
	}
	switch key {
	case "ctrl+w":
		return false
	case "enter":
		g.commitAndReturn()
		return true
	case "shift+enter":
		g.tabStart = -1
		g.commitAndMove(0, -1)
		return true
	case "tab":
		if g.tabStart < 0 {
			g.tabStart = ed.ref.Col
		}
		if ed.ref.Col == g.sh.Columns()-1 && strings.TrimSpace(ed.value()) != "" && ed.value() != ed.original {
			start := g.tabStart
			if g.commitEdit() {
				g.insertColumn(true)
				g.tabStart = start
			}
			g.reveal = true
			return true
		}
		last := ed.ref.Col == g.sh.Columns()-1
		g.commitAndMove(1, 0)
		if last {
			g.hintLastColumn()
		}
		return true
	case "shift+tab":
		g.commitAndMove(-1, 0)
		return true
	case "esc":
		g.cancelEdit()
		return true
	case "f2":
		ed.typed = !ed.typed
		ed.point = nil
		return true
	case "f4":
		if value, caret, ok := cycleReference(ed.value(), ed.caret(), g.sh.Rows()); ok {
			ed.input.SetValue(value)
			ed.input.SetCursor(caret)
			ed.point = nil
			ed.namesAt = -1
		}
		return true
	case "ctrl+s":
		g.commitEdit()
		return false
	}
	if g.editArrow(key) {
		return true
	}
	if g.p.gridKey(g, key, true) {
		return true
	}
	ed.point = nil
	handled := ed.input.HandleKey(e)
	g.refreshNames()
	g.reveal = true
	return handled || e.Text != ""
}

func enclosingFunction(text string, caret int) string {
	begin := formulaStart(text)
	if begin < 0 || caret > len(text) {
		return ""
	}
	depth := 0
	for i := caret - 1; i > begin; i-- {
		switch text[i] {
		case ')':
			depth++
		case '(':
			if depth > 0 {
				depth--
				continue
			}
			end := i
			start := end
			for start > begin+1 && isWordByte(text[start-1]) {
				start--
			}
			return strings.ToUpper(text[start:end])
		}
	}
	return ""
}

func (g *gridView) signatureHint() string {
	ed := g.edit
	if ed == nil || ed.namesShown() {
		return ""
	}
	name := enclosingFunction(ed.value(), ed.caret())
	if hint, ok := functionHints[name]; ok {
		return hint.signature
	}
	return ""
}

func (g *gridView) setCaretFromCell(cell int) {
	ed := g.edit
	ed.point = nil
	ed.input.SetCursor(buffer.CellToCol(ed.value(), max(0, cell), 1))
	g.refreshNames()
}

func (g *gridView) focusNameBox() {
	g.commitEdit()
	g.nameBox = widget.NewInput()
	g.nameBox.SetValue(g.selectionLabel())
	g.nameBox.SelectAll()
}

func (g *gridView) nameBoxKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "esc":
		g.nameBox = nil
	case "enter":
		g.jumpTo(g.nameBox.Value())
	case "tab", "up", "down":
	default:
		if !g.nameBox.HandleKey(e) {
			return e.Text != ""
		}
	}
	return true
}

func (g *gridView) namedSheet(name string) int {
	for _, i := range g.set.indexes() {
		if strings.EqualFold(g.set.label(i), strings.TrimSpace(name)) {
			return i
		}
	}
	return -1
}

func (g *gridView) jumpTo(address string) bool {
	g.nameBox = nil
	name, cells, qualified := strings.Cut(strings.TrimSpace(address), "!")
	table := g.table
	if !qualified {
		cells = name
	} else if table = g.namedSheet(name); table < 0 {
		g.notice = "No sheet is named " + strings.TrimSpace(name)
		return false
	}
	target, ok := parseArea(strings.ToUpper(cells))
	sh := g.set.book.Sheet(table)
	if ok && target.single() && g.justPastTheEdge(sh, target.first()) {
		g.switchTo(table)
		g.offerGrowth(target.first())
		return false
	}
	if !ok || !sh.Contains(target.first()) {
		g.notice = "No such cell: " + strings.TrimSpace(address)
		return false
	}
	g.switchTo(table)
	g.selectArea(target)
	return true
}

func (g *gridView) justPastTheEdge(sh *sheet.Sheet, ref sheet.Ref) bool {
	return !sh.Contains(ref) && ref.Col >= 0 && ref.Row >= 1 && ref.Col <= sh.Columns() && ref.Row <= sh.Rows()
}

func (g *gridView) offerGrowth(ref sheet.Ref) {
	g.moveTo(g.clampRef(ref), false)
	prefix := ref.String() + " is past the edge"
	if ref.Col >= g.sh.Columns() {
		g.hintGrowth(prefix, "insert-column-right", "column "+sheet.ColumnName(ref.Col))
		return
	}
	g.hintGrowth(prefix, "insert-row-below", "row "+strconv.Itoa(ref.Row+1))
}

func (g *gridView) hintLastColumn() {
	g.hintGrowth("Last column · Tab after typing adds one", "insert-column-right", "a column")
}

func (g *gridView) hintGrowth(prefix, command, what string) {
	g.notice = prefix
	if keys := g.p.h.CommandKeys(gridID(command)); keys != "" {
		g.notice += " · " + keys + " adds " + what
	}
}

var tableLabelRef = regexp.MustCompile(`(?i)'?\b(table\s*\d+)'?\s*!`)

func squeeze(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), "")) }

func (g *gridView) unnamedSheetIn(ref sheet.Ref) int {
	if _, _, failed := cellError(g.sh, ref); !failed {
		return -1
	}
	for _, match := range tableLabelRef.FindAllStringSubmatch(g.sh.Text(ref), -1) {
		for _, i := range g.set.indexes() {
			if g.set.book.Sheet(i).Name() == "" && squeeze(g.set.label(i)) == squeeze(match[1]) {
				return i
			}
		}
	}
	return -1
}

func (g *gridView) unnamedSheetHint(table int) string {
	return g.set.label(table) + " has no name yet · Name This Sheet (" + g.p.h.CommandKeys(gridID("name-sheet")) + "), then use name!B2"
}

func (g *gridView) offerNaming(ref sheet.Ref) {
	table := g.unnamedSheetIn(ref)
	if table < 0 {
		return
	}
	g.p.h.ToastWithAction(plugin.ToastWarn, g.unnamedSheetHint(table), plugin.ToastAction{
		Label: "Name " + g.set.label(table),
		Run: func() {
			if g.p.activeGrid() != g || table >= g.set.book.Tables() {
				return
			}
			g.switchTo(table)
			g.promptName()
		},
	})
}
