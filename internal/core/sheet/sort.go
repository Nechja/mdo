package sheet

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

type RowBlock struct{ First, Last int }

func MovedRows(moved map[int]int) []RowBlock {
	var blocks []RowBlock
	for _, row := range slices.Sorted(maps.Keys(moved)) {
		if n := len(blocks); n > 0 && blocks[n-1].Last == row-1 {
			blocks[n-1].Last = row
			continue
		}
		blocks = append(blocks, RowBlock{row, row})
	}
	return blocks
}

func RowsWords(blocks []RowBlock) string {
	var parts []string
	rows := 0
	for _, b := range blocks {
		rows += b.Last - b.First + 1
		if b.First == b.Last {
			parts = append(parts, strconv.Itoa(b.First+1))
			continue
		}
		parts = append(parts, strconv.Itoa(b.First+1)+"-"+strconv.Itoa(b.Last+1))
	}
	noun := "rows "
	if rows == 1 {
		noun = "row "
	}
	if len(parts) == 1 {
		return noun + parts[0]
	}
	return noun + strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func SortedWords(moved map[int]int, column int, descending bool) string {
	order := "ascending"
	if descending {
		order = "descending"
	}
	return fmt.Sprintf("Sorted %s by column %s, %s", RowsWords(MovedRows(moved)), ColumnName(column), order)
}

type SortBreaks struct{ Cell Ref }

func (e SortBreaks) Error() string {
	return fmt.Sprintf("sorting would turn %s into an error, so nothing moved", e.Cell)
}

type permutation struct{ moved map[int]int }

func (e permutation) point(i int) (int, bool) {
	if to, ok := e.moved[i]; ok {
		return to, true
	}
	return i, true
}

func (e permutation) span(low, high int) (int, int, bool) {
	if low == high {
		to, _ := e.point(low)
		return to, to, true
	}
	return low, high, true
}

func (s *Sheet) derived(ref Ref) bool {
	return s.IsFormula(ref) && len(s.Precedents(ref)) > 0
}

func (s *Sheet) reachesOtherRows(ref Ref) bool {
	for _, precedent := range s.Precedents(ref) {
		if precedent.Row != ref.Row {
			return true
		}
	}
	return false
}

func (s *Sheet) FixedRow(row int) bool {
	summary, input := false, false
	for col := 0; col < s.columns; col++ {
		ref := Ref{Col: col, Row: row}
		switch {
		case s.Text(ref) == "":
		case s.derived(ref):
			summary = summary || s.reachesOtherRows(ref)
		case s.Value(ref).Kind != KindString:
			input = true
		}
	}
	return summary && !input || s.blankRow(row) || s.differentKind(row)
}

func (s *Sheet) differentKind(row int) bool {
	for total := row + 1; total < len(s.cells); total++ {
		for col := 0; col < s.columns; col++ {
			ref := Ref{Col: col, Row: total}
			summary, ok := s.columnSummaryAt(ref)
			if ok && summary.last < row && row >= s.sameKindUntil(ref, summary, total) {
				return true
			}
		}
	}
	return false
}

func (s *Sheet) blankRow(row int) bool {
	for col := 0; col < s.columns; col++ {
		if s.Text(Ref{Col: col, Row: row}) != "" {
			return false
		}
	}
	return true
}

func (s *Sheet) SortBlocks() []RowBlock {
	var blocks []RowBlock
	for row := 1; row < len(s.cells); row++ {
		if s.FixedRow(row) {
			continue
		}
		if n := len(blocks); n > 0 && blocks[n-1].Last == row-1 {
			blocks[n-1].Last = row
			continue
		}
		blocks = append(blocks, RowBlock{row, row})
	}
	return blocks
}

func (s *Sheet) sortPermutation(column int, descending bool, blocks []RowBlock) (permutation, error) {
	moved := map[int]int{}
	for _, block := range blocks {
		if column < 0 || column >= s.columns || block.First < 1 || block.Last >= len(s.cells) || block.First > block.Last {
			return permutation{}, ErrOutOfRange
		}
		for i, source := range s.SortOrder(column, descending, block.First, block.Last) {
			if source != block.First+i {
				moved[source] = block.First + i
			}
		}
	}
	return permutation{moved}, nil
}

func (s *Sheet) errorCells() map[Ref]bool {
	out := map[Ref]bool{}
	for i, v := range s.values {
		if v.Kind == KindError {
			out[s.refAt(i)] = true
		}
	}
	return out
}

func (s *Sheet) SortWithin(column int, descending bool, blocks []RowBlock) (map[int]int, error) {
	p, err := s.sortPermutation(column, descending, blocks)
	if err != nil || len(p.moved) == 0 {
		return nil, err
	}
	return p.moved, s.permuteRows(p)
}

func (s *Sheet) permuteRows(p permutation) error {
	before := s.errorCells()
	kept := make([][]string, len(s.cells))
	for row, texts := range s.cells {
		kept[row] = slices.Clone(texts)
	}
	s.restructure(nil, p)
	placed := make([][]string, len(s.cells))
	copy(placed, s.cells)
	order := rowIndexes(len(s.cells))
	for from, to := range p.moved {
		placed[to] = s.cells[from]
		order[to] = from
	}
	s.cells = placed
	s.Recalculate()
	for ref := range s.errorCells() {
		if !before[Ref{Col: ref.Col, Row: order[ref.Row]}] {
			s.cells = kept
			s.Recalculate()
			return SortBreaks{ref}
		}
	}
	s.reorderSourceRows(1, order[1:])
	return nil
}
