package sheet

import (
	"sort"
	"strings"
)

type axisEdit interface {
	point(i int) (int, bool)
	span(low, high int) (int, int, bool)
}

type insertion struct{ at, count int }

func (e insertion) point(i int) (int, bool) {
	if i >= e.at {
		return i + e.count, true
	}
	return i, true
}

func (e insertion) span(low, high int) (int, int, bool) {
	low, _ = e.point(low)
	high, _ = e.point(high)
	return low, high, true
}

type extension struct{ at int }

func (e extension) point(i int) (int, bool) { return insertion{e.at, 1}.point(i) }

func (e extension) span(low, high int) (int, int, bool) {
	grows := high == e.at-1
	low, high, _ = insertion{e.at, 1}.span(low, high)
	if grows {
		high = e.at
	}
	return low, high, true
}

type deletion struct{ at int }

func (e deletion) point(i int) (int, bool) {
	switch {
	case i == e.at:
		return 0, false
	case i > e.at:
		return i - 1, true
	}
	return i, true
}

func (e deletion) span(low, high int) (int, int, bool) {
	if low == e.at && high == e.at {
		return 0, 0, false
	}
	if low > e.at {
		low--
	}
	if high >= e.at {
		high--
	}
	return low, high, true
}

type relocation struct{ from, to int }

func (e relocation) point(i int) (int, bool) {
	switch {
	case i == e.from:
		return e.to, true
	case e.from < e.to && i > e.from && i <= e.to:
		return i - 1, true
	case e.from > e.to && i >= e.to && i < e.from:
		return i + 1, true
	}
	return i, true
}

func (e relocation) span(low, high int) (int, int, bool) {
	if e.from >= low && e.from <= high && e.to >= low && e.to <= high {
		return low, high, true
	}
	low, high, ok := deletion{e.from}.span(low, high)
	if !ok {
		return e.to, e.to, true
	}
	return insertion{e.to, 1}.span(low, high)
}

type refTransform func(ref refNode) (refNode, bool)

func mapPoint(edit axisEdit, i int) (int, bool) {
	if edit == nil {
		return i, true
	}
	return edit.point(i)
}

func mapSpan(edit axisEdit, a, b int) (int, int, bool) {
	if edit == nil {
		return a, b, true
	}
	low, high, ok := edit.span(min(a, b), max(a, b))
	if a <= b {
		return low, high, ok
	}
	return high, low, ok
}

func growingOnlyIf(edit axisEdit, grows bool) axisEdit {
	if e, ok := edit.(extension); ok && !grows {
		return insertion{e.at, 1}
	}
	return edit
}

var nowhere = Ref{Col: -1, Row: -1}

func structuralTransform(columns, rows axisEdit) refTransform {
	return placedTransform(columns, rows, nowhere)
}

func placedTransform(columns, rows axisEdit, home Ref) refTransform {
	return func(ref refNode) (refNode, bool) {
		okCol, okRow := true, true
		switch ref.kind {
		case areaCell:
			ref.from.col, okCol = mapPoint(columns, ref.from.col)
			ref.from.row, okRow = mapPoint(rows, ref.from.row)
			ref.to = ref.from
		case areaCells:
			wide, tall := ref.from.col != ref.to.col, ref.from.row != ref.to.row
			single := !wide && !tall
			beside := home.Row == ref.from.row
			ref.from.col, ref.to.col, okCol = mapSpan(growingOnlyIf(columns, wide || single && beside), ref.from.col, ref.to.col)
			ref.from.row, ref.to.row, okRow = mapSpan(growingOnlyIf(rows, tall || single && !beside), ref.from.row, ref.to.row)
		case areaColumns:
			ref.from.col, ref.to.col, okCol = mapSpan(growingOnlyIf(columns, ref.from.col != ref.to.col), ref.from.col, ref.to.col)
		case areaRows:
			ref.from.row, ref.to.row, okRow = mapSpan(growingOnlyIf(rows, ref.from.row != ref.to.row), ref.from.row, ref.to.row)
		}
		return ref, okCol && okRow
	}
}

func shiftTransform(deltaCol, deltaRow int) refTransform {
	shift := func(a address, useCol, useRow bool) (address, bool) {
		if useCol && !a.absCol {
			a.col += deltaCol
		}
		if useRow && !a.absRow {
			a.row += deltaRow
		}
		return a, a.valid()
	}
	return func(ref refNode) (refNode, bool) {
		useCol, useRow := ref.kind != areaRows, ref.kind != areaColumns
		var okFrom, okTo bool
		ref.from, okFrom = shift(ref.from, useCol, useRow)
		ref.to, okTo = shift(ref.to, useCol, useRow)
		return ref, okFrom && okTo
	}
}

func (r refNode) text() string {
	switch r.kind {
	case areaCells:
		return r.from.columnText() + r.from.rowText() + ":" + r.to.columnText() + r.to.rowText()
	case areaColumns:
		return r.from.columnText() + ":" + r.to.columnText()
	case areaRows:
		return r.from.rowText() + ":" + r.to.rowText()
	}
	return r.from.columnText() + r.from.rowText()
}

type refEdit struct {
	start, end int
	text       string
}

func rewriteRefs(text string, formula *compiled, edit func(ref refNode) (refEdit, bool)) string {
	if formula == nil || formula.root == nil {
		return text
	}
	var edits []refEdit
	walk(formula.root, func(ref refNode) {
		if replacement, ok := edit(ref); ok {
			edits = append(edits, replacement)
		}
	})
	if len(edits) == 0 {
		return text
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var b strings.Builder
	cursor := 0
	for _, e := range edits {
		b.WriteString(formula.source[cursor:e.start])
		b.WriteString(e.text)
		cursor = e.end
	}
	b.WriteString(formula.source[cursor:])
	return normalizeCellText(formula.prefix + b.String() + formula.suffix)
}

func transformed(ref refNode, transform refTransform) (refEdit, bool) {
	replaced, alive := transform(ref)
	if !alive {
		start := ref.start
		if ref.sheet != "" {
			start = ref.nameStart
		}
		return refEdit{start, ref.end, string(ErrorReference)}, true
	}
	if replaced.from == ref.from && replaced.to == ref.to {
		return refEdit{}, false
	}
	return refEdit{ref.start, ref.end, replaced.text()}, true
}

func (s *Sheet) rewrite(text string, formula *compiled, transform refTransform) string {
	return rewriteRefs(text, formula, func(ref refNode) (refEdit, bool) {
		if !s.isOwnName(ref.sheet) {
			return refEdit{}, false
		}
		return transformed(ref, transform)
	})
}

func (s *Sheet) rewriteEach(edit func(ref refNode) (refEdit, bool)) {
	for row, texts := range s.cells {
		for col, text := range texts {
			texts[col] = rewriteRefs(text, s.formulas[row*s.columns+col], edit)
		}
	}
}

func (s *Sheet) rewriteForeign(name string, transform refTransform) {
	s.rewriteEach(func(ref refNode) (refEdit, bool) {
		if s.isOwnName(ref.sheet) || !strings.EqualFold(ref.sheet, name) {
			return refEdit{}, false
		}
		return transformed(ref, transform)
	})
}

func (s *Sheet) renameRefs(old, name string, own bool) {
	s.rewriteEach(func(ref refNode) (refEdit, bool) {
		if ref.sheet == "" || !strings.EqualFold(ref.sheet, old) {
			return refEdit{}, false
		}
		if name == "" {
			if !own {
				return refEdit{}, false
			}
			return refEdit{ref.nameStart, ref.start, ""}, true
		}
		return refEdit{ref.nameStart, ref.nameEnd, name}, true
	})
}

func (s *Sheet) rewriteAll(transform refTransform) {
	s.rewriteAllAt(func(Ref) refTransform { return transform })
}

func (s *Sheet) rewriteAllAt(transform func(home Ref) refTransform) {
	for row, texts := range s.cells {
		for col, text := range texts {
			texts[col] = s.rewrite(text, s.formulas[row*s.columns+col], transform(Ref{Col: col, Row: row}))
		}
	}
}

func (s *Sheet) restructure(columns, rows axisEdit) {
	s.rewriteAllAt(func(home Ref) refTransform { return placedTransform(columns, rows, home) })
}

func ShiftFormula(text string, deltaCol, deltaRow int) string {
	text = normalizeCellText(text)
	return (&Sheet{}).rewrite(text, compile(text), shiftTransform(deltaCol, deltaRow))
}

func (s *Sheet) InsertRow(at int) error { return s.insertRow(at, insertion{at, 1}) }

func (s *Sheet) ExtendRows(at int) error { return s.insertRow(at, extension{at}) }

func (s *Sheet) insertRow(at int, edit axisEdit) error {
	if at < 1 || at > len(s.cells) || len(s.cells) > maxRowIndex {
		return ErrOutOfRange
	}
	template := s.rowTemplate(at)
	runs := s.formulaRuns()
	s.restructure(nil, edit)
	s.cells = append(s.cells, nil)
	copy(s.cells[at+1:], s.cells[at:])
	s.cells[at] = make([]string, s.columns)
	s.relinkAfterInsert(runs, at)
	s.insertSourceRow(at, template)
	s.Recalculate()
	return nil
}

func (s *Sheet) DeleteRow(at int) error {
	if at < 1 || at >= len(s.cells) {
		return ErrOutOfRange
	}
	runs := s.formulaRuns()
	s.rewriteAll(structuralTransform(nil, deletion{at}))
	s.cells = append(s.cells[:at], s.cells[at+1:]...)
	s.relinkAfterDelete(runs, at)
	s.deleteSourceRow(at)
	s.Recalculate()
	return nil
}

func (s *Sheet) MoveRow(from, to int) error {
	if from < 1 || from >= len(s.cells) || to < 1 || to >= len(s.cells) {
		return ErrOutOfRange
	}
	if from == to {
		return nil
	}
	s.rewriteAll(structuralTransform(nil, relocation{from, to}))
	s.cells = relocate(s.cells, from, to)
	s.reorderSourceRows(1, relocate(rowIndexes(len(s.cells))[1:], from-1, to-1))
	s.Recalculate()
	return nil
}

func rowIndexes(count int) []int {
	out := make([]int, count)
	for i := range out {
		out[i] = i
	}
	return out
}

func relocate[T any](items []T, from, to int) []T {
	moved := items[from]
	rest := append(append([]T{}, items[:from]...), items[from+1:]...)
	out := make([]T, 0, len(items))
	out = append(out, rest[:to]...)
	out = append(out, moved)
	return append(out, rest[to:]...)
}

func (s *Sheet) InsertColumn(at int) error { return s.insertColumn(at, insertion{at, 1}) }

func (s *Sheet) ExtendColumns(at int) error { return s.insertColumn(at, extension{at}) }

func (s *Sheet) insertColumn(at int, edit axisEdit) error {
	if at < 0 || at > s.columns || s.columns > maxColumnIndex {
		return ErrOutOfRange
	}
	s.restructure(edit, nil)
	for row, texts := range s.cells {
		widened := make([]string, 0, s.columns+1)
		widened = append(widened, texts[:at]...)
		widened = append(widened, "")
		s.cells[row] = append(widened, texts[at:]...)
	}
	aligns := append([]Alignment{}, s.aligns[:at]...)
	aligns = append(aligns, AlignNone)
	s.aligns = append(aligns, s.aligns[at:]...)
	s.columns++
	s.reshape()
	s.Recalculate()
	return nil
}

func (s *Sheet) DeleteColumn(at int) error {
	if at < 0 || at >= s.columns || s.columns == 1 {
		return ErrOutOfRange
	}
	s.rewriteAll(structuralTransform(deletion{at}, nil))
	for row, texts := range s.cells {
		s.cells[row] = append(texts[:at], texts[at+1:]...)
	}
	s.aligns = append(s.aligns[:at], s.aligns[at+1:]...)
	s.columns--
	s.reshape()
	s.Recalculate()
	return nil
}

func (s *Sheet) MoveColumn(from, to int) error {
	if from < 0 || from >= s.columns || to < 0 || to >= s.columns {
		return ErrOutOfRange
	}
	if from == to {
		return nil
	}
	s.rewriteAll(structuralTransform(relocation{from, to}, nil))
	for row, texts := range s.cells {
		s.cells[row] = relocate(texts, from, to)
	}
	s.aligns = relocate(s.aligns, from, to)
	s.reshape()
	s.Recalculate()
	return nil
}

func sortsBefore(a, b Value, descending bool) bool {
	if a.Kind == KindEmpty || b.Kind == KindEmpty {
		return a.Kind != KindEmpty && b.Kind == KindEmpty
	}
	order := sign(typeRank(a) - typeRank(b))
	if order == 0 && a.Kind != KindError {
		order = compareValues(a, b)
	}
	if descending {
		return order > 0
	}
	return order < 0
}

func (s *Sheet) SortRows(column int, descending bool) error {
	if len(s.cells) < 2 {
		return nil
	}
	return s.SortRowRange(column, descending, 1, len(s.cells)-1)
}

func (s *Sheet) SortRowRange(column int, descending bool, first, last int) error {
	_, err := s.SortWithin(column, descending, []RowBlock{{first, last}})
	return err
}

func (s *Sheet) SortOrder(column int, descending bool, first, last int) []int {
	order := make([]int, 0, last-first+1)
	for row := first; row <= last; row++ {
		order = append(order, row)
	}
	sort.SliceStable(order, func(i, j int) bool {
		return sortsBefore(s.values[order[i]*s.columns+column], s.values[order[j]*s.columns+column], descending)
	})
	return order
}

func (s *Sheet) AggregatesRowsAbove(row int) bool {
	for col := 0; col < s.columns; col++ {
		ref := Ref{Col: col, Row: row}
		if !s.IsFormula(ref) {
			continue
		}
		if _, ok := s.columnSummaryAt(ref); ok {
			return true
		}
		rows := map[int]struct{}{}
		for _, precedent := range s.Precedents(ref) {
			if precedent.Row != row && precedent.Row > 0 {
				rows[precedent.Row] = struct{}{}
			}
		}
		if len(rows) >= 2 {
			return true
		}
	}
	return false
}

func (s *Sheet) AggregatesColumnsLeft(col int) bool {
	for row := 1; row < len(s.cells); row++ {
		if s.summarisesColumnsLeft(Ref{Col: col, Row: row}) {
			return true
		}
	}
	return false
}

func (s *Sheet) summarisesColumnsLeft(ref Ref) bool {
	if !s.Contains(ref) || !s.IsFormula(ref) {
		return false
	}
	columns := map[int]struct{}{}
	for _, precedent := range s.Precedents(ref) {
		if precedent.Row != ref.Row || precedent.Col >= ref.Col {
			return false
		}
		columns[precedent.Col] = struct{}{}
	}
	return len(columns) >= 2
}

func (s *Sheet) InsertColumnLeftOf(at int) error {
	if at > 0 && s.AggregatesColumnsLeft(at) && !s.AggregatesColumnsLeft(at-1) {
		return s.ExtendColumns(at)
	}
	return s.InsertColumn(at)
}

func (s *Sheet) InsertRowAbove(at int) error {
	if at > 1 && s.AggregatesRowsAbove(at) && !s.AggregatesRowsAbove(at-1) {
		return s.ExtendRows(at)
	}
	return s.InsertRow(at)
}

func (s *Sheet) FillFormulasFromAbove(row int) {
	above := row - 1
	if above < 1 || row >= len(s.cells) || s.AggregatesRowsAbove(above) {
		return
	}
	for col := 0; col < s.columns; col++ {
		source, target := Ref{Col: col, Row: above}, Ref{Col: col, Row: row}
		if s.IsFormula(source) && s.Text(target) == "" {
			_, _ = s.SetCell(target, ShiftFormula(s.Text(source), 0, 1))
		}
	}
}

func (s *Sheet) summarisesRowsAbove(ref Ref) bool {
	if !s.IsFormula(ref) {
		return false
	}
	if _, failed := s.FormulaError(ref); failed {
		return false
	}
	rows := map[int]struct{}{}
	for _, precedent := range s.Precedents(ref) {
		switch {
		case precedent.Row >= ref.Row:
			return false
		case precedent.Row > 0:
			rows[precedent.Row] = struct{}{}
		}
	}
	return len(rows) >= 2
}

func (s *Sheet) CopyFormula(from, to Ref) ([]Ref, error) {
	if !s.Contains(from) || !s.Contains(to) {
		return nil, ErrOutOfRange
	}
	text := s.rewrite(s.cells[from.Row][from.Col], s.formulas[s.index(from)], shiftTransform(to.Col-from.Col, to.Row-from.Row))
	return s.SetCell(to, text)
}

func (s *Sheet) Fill(from, first, last Ref) ([]Ref, error) {
	if !s.Contains(from) || !s.Contains(first) || !s.Contains(last) {
		return nil, ErrOutOfRange
	}
	seen := map[Ref]struct{}{}
	for row := min(first.Row, last.Row); row <= max(first.Row, last.Row); row++ {
		for col := min(first.Col, last.Col); col <= max(first.Col, last.Col); col++ {
			target := Ref{Col: col, Row: row}
			if target == from {
				continue
			}
			changed, err := s.CopyFormula(from, target)
			if err != nil {
				return nil, err
			}
			for _, ref := range changed {
				seen[ref] = struct{}{}
			}
		}
	}
	return sortedRefs(seen), nil
}

func sortedRefs(set map[Ref]struct{}) []Ref {
	refs := make([]Ref, 0, len(set))
	for ref := range set {
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Row != refs[j].Row {
			return refs[i].Row < refs[j].Row
		}
		return refs[i].Col < refs[j].Col
	})
	return refs
}

func rectangleOf(first, last Ref) rectangle {
	return rectangle{
		firstCol: min(first.Col, last.Col), firstRow: min(first.Row, last.Row),
		lastCol: max(first.Col, last.Col), lastRow: max(first.Row, last.Row),
	}
}

func (r rectangle) covers(o rectangle) bool {
	return o.firstCol >= r.firstCol && o.lastCol <= r.lastCol && o.firstRow >= r.firstRow && o.lastRow <= r.lastRow
}

func (r rectangle) shifted(deltaCol, deltaRow int) rectangle {
	return rectangle{r.firstCol + deltaCol, r.firstRow + deltaRow, r.lastCol + deltaCol, r.lastRow + deltaRow}
}

func moveTransform(source rectangle, deltaCol, deltaRow int) refTransform {
	destination := source.shifted(deltaCol, deltaRow)
	return func(ref refNode) (refNode, bool) {
		if ref.kind != areaCell && ref.kind != areaCells {
			return ref, true
		}
		if ref.kind == areaCell {
			ref.to = ref.from
		}
		box := rectangleOf(Ref{Col: ref.from.col, Row: ref.from.row}, Ref{Col: ref.to.col, Row: ref.to.row})
		switch {
		case source.covers(box):
			ref.from.col, ref.from.row = ref.from.col+deltaCol, ref.from.row+deltaRow
			ref.to.col, ref.to.row = ref.to.col+deltaCol, ref.to.row+deltaRow
		case destination.covers(box):
			return ref, false
		}
		return ref, true
	}
}

func (s *Sheet) moveBlock(first, last, to Ref) (refTransform, error) {
	source := rectangleOf(first, last)
	end := Ref{Col: to.Col + source.lastCol - source.firstCol, Row: to.Row + source.lastRow - source.firstRow}
	if !s.Contains(first) || !s.Contains(last) || !s.Contains(to) || !s.Contains(end) {
		return nil, ErrOutOfRange
	}
	deltaCol, deltaRow := to.Col-source.firstCol, to.Row-source.firstRow
	if deltaCol == 0 && deltaRow == 0 {
		return nil, nil
	}
	transform := moveTransform(source, deltaCol, deltaRow)
	s.rewriteAll(transform)
	block := make([][]string, source.lastRow-source.firstRow+1)
	for r := range block {
		block[r] = append([]string{}, s.cells[source.firstRow+r][source.firstCol:source.lastCol+1]...)
		for col := source.firstCol; col <= source.lastCol; col++ {
			s.cells[source.firstRow+r][col] = ""
		}
	}
	for r, texts := range block {
		copy(s.cells[to.Row+r][to.Col:], texts)
	}
	return transform, nil
}

func (s *Sheet) MoveRange(first, last, to Ref) error {
	if _, err := s.moveBlock(first, last, to); err != nil {
		return err
	}
	s.Recalculate()
	return nil
}

func (s *Sheet) FillColumnLike(at, from int) error {
	if at < 0 || at >= s.columns || from < 0 || from >= s.columns || at == from {
		return ErrOutOfRange
	}
	s.aligns[at] = s.aligns[from]
	for row := 1; row < len(s.cells); row++ {
		source, target := Ref{Col: from, Row: row}, Ref{Col: at, Row: row}
		if s.Text(target) != "" || !s.IsFormula(source) || !s.FixedRow(row) || !s.withinColumn(source) {
			continue
		}
		if _, err := s.SetCell(target, ShiftFormula(s.Text(source), at-from, 0)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Sheet) withinColumn(ref Ref) bool {
	precedents := s.Precedents(ref)
	for _, precedent := range precedents {
		if precedent.Col != ref.Col {
			return false
		}
	}
	return len(precedents) > 0
}
