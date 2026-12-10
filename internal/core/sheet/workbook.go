package sheet

import (
	"sort"
	"strings"

	"mdoffice/internal/core/markdown"
)

type TableSpan struct {
	Name  string
	First int
	End   int
}

func sheetNameComment(line string) (string, bool) {
	trimmed := strings.TrimSpace(tableBody(line))
	if !strings.HasPrefix(trimmed, "<!--") || !strings.HasSuffix(trimmed, "-->") || len(trimmed) < 7 {
		return "", false
	}
	key, name, found := strings.Cut(strings.TrimSpace(trimmed[4:len(trimmed)-3]), ":")
	if !found || !strings.EqualFold(strings.TrimSpace(key), "sheet") {
		return "", false
	}
	name = strings.TrimSpace(name)
	return name, name != ""
}

func FindTables(lines []string) []TableSpan {
	var spans []TableSpan
	fenced := markdown.FenceMask(lines)
	pendingName := ""
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if fenced[i] {
			pendingName = ""
			continue
		}
		if name, ok := sheetNameComment(line); ok {
			pendingName = name
			continue
		}
		if blankBody(line) {
			continue
		}
		if i+1 >= len(lines) || !startsTable(line, lines[i+1]) {
			pendingName = ""
			continue
		}
		end := i + 2
		marker := headerPrefix(line, lines[i+1])
		for end < len(lines) && continuesTable(line, marker, lines[end]) && strings.Contains(lines[end], "|") && !markdown.InterruptsTable(lines[end]) {
			end++
		}
		spans = append(spans, TableSpan{Name: pendingName, First: i, End: end})
		pendingName = ""
		i = end - 1
	}
	return spans
}

type QualifiedRef struct {
	Table int
	Ref   Ref
}

type Workbook struct {
	spans    []TableSpan
	sheets   []*Sheet
	order    []int
	cyclic   [][]bool
	settling bool
}

func ParseDocument(lines []string, options ...Option) *Workbook {
	w := &Workbook{}
	options = append([]Option{WithDecimalComma(DocumentDecimalComma(lines))}, options...)
	for _, span := range FindTables(lines) {
		named := append(append([]Option{}, options...), WithName(span.Name))
		parsed, err := ParseTable(lines[span.First:span.End], named...)
		if err != nil {
			continue
		}
		w.spans = append(w.spans, span)
		w.sheets = append(w.sheets, parsed)
	}
	for i, s := range w.sheets {
		s.external = w.resolver(i)
	}
	w.Recalculate()
	return w
}

func (w *Workbook) Tables() int { return len(w.sheets) }

func (w *Workbook) Span(table int) TableSpan { return w.spans[table] }

func (w *Workbook) Sheet(table int) *Sheet { return w.sheets[table] }

func (w *Workbook) find(name string) int {
	for i, s := range w.sheets {
		if s.name != "" && strings.EqualFold(s.name, name) {
			return i
		}
	}
	return -1
}

func (w *Workbook) SheetNamed(name string) (*Sheet, bool) {
	if i := w.find(name); i >= 0 {
		return w.sheets[i], true
	}
	return nil, false
}

func (w *Workbook) resolver(from int) func(name string) (*Sheet, ErrorCode) {
	return func(name string) (*Sheet, ErrorCode) {
		target := w.find(name)
		if target < 0 {
			return nil, ErrorReference
		}
		if from < len(w.cyclic) && w.cyclic[from][target] && !w.settling {
			return nil, ErrorCycle
		}
		return w.sheets[target], ""
	}
}

func (w *Workbook) plan() {
	count := len(w.sheets)
	reaches := make([][]bool, count)
	for i, s := range w.sheets {
		reaches[i] = make([]bool, count)
		for _, name := range s.externalSheets() {
			if target := w.find(name); target >= 0 {
				reaches[i][target] = true
			}
		}
	}
	for k := 0; k < count; k++ {
		for i := 0; i < count; i++ {
			for j := 0; j < count; j++ {
				reaches[i][j] = reaches[i][j] || reaches[i][k] && reaches[k][j]
			}
		}
	}
	w.cyclic = make([][]bool, count)
	depth := make([]int, count)
	for i := range reaches {
		w.cyclic[i] = make([]bool, count)
		for j := range reaches[i] {
			w.cyclic[i][j] = reaches[i][j] && reaches[j][i]
			if reaches[i][j] && !w.cyclic[i][j] {
				depth[i]++
			}
		}
	}
	w.order = make([]int, count)
	for i := range w.order {
		w.order[i] = i
	}
	sort.SliceStable(w.order, func(a, b int) bool { return depth[w.order[a]] < depth[w.order[b]] })
}

func (w *Workbook) linked() bool {
	for _, s := range w.sheets {
		if len(s.externalSheets()) > 0 {
			return true
		}
	}
	return false
}

func (w *Workbook) recompute() {
	w.plan()
	done := make([]bool, len(w.sheets))
	for _, table := range w.order {
		if done[table] {
			continue
		}
		group := []int{table}
		for other := range w.sheets {
			if other != table && w.cyclic[table][other] {
				group = append(group, other)
			}
		}
		for _, member := range group {
			done[member] = true
		}
		if len(group) == 1 {
			w.sheets[table].recompute()
			continue
		}
		w.settle(group)
	}
}

const maxSettlePasses = 256

func (w *Workbook) settle(group []int) {
	formulas := 0
	for _, table := range group {
		s := w.sheets[table]
		for index, formula := range s.formulas {
			if formula != nil {
				s.values[index] = Failure(ErrorCycle)
				formulas++
			}
		}
	}
	w.settling = true
	defer func() { w.settling = false }()
	var moving [][]bool
	for pass := 0; pass <= min(formulas, maxSettlePasses); pass++ {
		moving = make([][]bool, len(group))
		changed := false
		for i, table := range group {
			s := w.sheets[table]
			before := append([]Value(nil), s.values...)
			s.recompute()
			moving[i] = make([]bool, len(s.values))
			for index, value := range s.values {
				if value != before[index] {
					moving[i][index], changed = true, true
				}
			}
		}
		if !changed {
			return
		}
	}
	for i, table := range group {
		s := w.sheets[table]
		for index, still := range moving[i] {
			if still {
				s.values[index] = Failure(ErrorCycle)
			}
		}
	}
}

func (w *Workbook) Recalculate() {
	for _, s := range w.sheets {
		s.rebuild()
	}
	w.recompute()
}

func (w *Workbook) SetCell(table int, ref Ref, text string) ([]QualifiedRef, error) {
	if table < 0 || table >= len(w.sheets) {
		return nil, ErrOutOfRange
	}
	wasLinked := w.linked()
	before := make([][]Value, len(w.sheets))
	for i, s := range w.sheets {
		before[i] = append([]Value(nil), s.values...)
	}
	local, err := w.sheets[table].SetCell(ref, text)
	if err != nil {
		return nil, err
	}
	changed := []QualifiedRef{}
	if !wasLinked && !w.linked() {
		for _, cell := range local {
			changed = append(changed, QualifiedRef{Table: table, Ref: cell})
		}
		return changed, nil
	}
	w.recompute()
	for i, s := range w.sheets {
		for index, value := range s.values {
			cell := s.refAt(index)
			if value != before[i][index] || i == table && cell == ref && local != nil {
				changed = append(changed, QualifiedRef{Table: i, Ref: cell})
			}
		}
	}
	return changed, nil
}

func (w *Workbook) restructure(table int, apply func(s *Sheet) error, columns, rows axisEdit) error {
	if table < 0 || table >= len(w.sheets) {
		return ErrOutOfRange
	}
	target := w.sheets[table]
	if err := apply(target); err != nil {
		return err
	}
	if target.name != "" {
		transform := structuralTransform(columns, rows)
		for i, other := range w.sheets {
			if i != table {
				other.rewriteForeign(target.name, transform)
			}
		}
	}
	w.Recalculate()
	return nil
}

func (w *Workbook) InsertRow(table, at int) error {
	return w.restructure(table, func(s *Sheet) error { return s.InsertRow(at) }, nil, insertion{at, 1})
}

func (w *Workbook) ExtendRows(table, at int) error {
	return w.restructure(table, func(s *Sheet) error { return s.ExtendRows(at) }, nil, extension{at})
}

func (w *Workbook) DeleteRow(table, at int) error {
	return w.restructure(table, func(s *Sheet) error { return s.DeleteRow(at) }, nil, deletion{at})
}

func (w *Workbook) MoveRow(table, from, to int) error {
	return w.restructure(table, func(s *Sheet) error { return s.MoveRow(from, to) }, nil, relocation{from, to})
}

func (w *Workbook) InsertColumn(table, at int) error {
	return w.restructure(table, func(s *Sheet) error { return s.InsertColumn(at) }, insertion{at, 1}, nil)
}

func (w *Workbook) ExtendColumns(table, at int) error {
	return w.restructure(table, func(s *Sheet) error { return s.ExtendColumns(at) }, extension{at}, nil)
}

func (w *Workbook) DeleteColumn(table, at int) error {
	return w.restructure(table, func(s *Sheet) error { return s.DeleteColumn(at) }, deletion{at}, nil)
}

func (w *Workbook) MoveColumn(table, from, to int) error {
	return w.restructure(table, func(s *Sheet) error { return s.MoveColumn(from, to) }, relocation{from, to}, nil)
}

func (w *Workbook) RenameSheet(table int, name string) error {
	if table < 0 || table >= len(w.sheets) {
		return ErrOutOfRange
	}
	target := w.sheets[table]
	if old := target.name; old != "" && old != name {
		for i, other := range w.sheets {
			other.renameRefs(old, name, i == table)
		}
	}
	target.name = name
	w.Recalculate()
	return nil
}

func (w *Workbook) MoveRange(table int, first, last, to Ref) error {
	if table < 0 || table >= len(w.sheets) {
		return ErrOutOfRange
	}
	target := w.sheets[table]
	transform, err := target.moveBlock(first, last, to)
	if err != nil || transform == nil {
		return err
	}
	if target.name != "" {
		for i, other := range w.sheets {
			if i != table {
				other.rewriteForeign(target.name, transform)
			}
		}
	}
	w.Recalculate()
	return nil
}

func (w *Workbook) SortWithin(table, column int, descending bool, blocks []RowBlock) (map[int]int, error) {
	if table < 0 || table >= len(w.sheets) {
		return nil, ErrOutOfRange
	}
	p, err := w.sheets[table].sortPermutation(column, descending, blocks)
	if err != nil || len(p.moved) == 0 {
		return nil, err
	}
	return p.moved, w.restructure(table, func(s *Sheet) error { return s.permuteRows(p) }, nil, p)
}
