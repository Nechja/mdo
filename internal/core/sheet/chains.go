package sheet

const patternAnchor = maxRowIndex / 2

type formulaRun struct {
	col, first, last int
	text             string
}

func (s *Sheet) pattern(ref Ref) string {
	formula := s.formulas[s.index(ref)]
	if formula == nil || formula.root == nil {
		return ""
	}
	return s.rewrite(s.cells[ref.Row][ref.Col], formula, shiftTransform(0, patternAnchor-ref.Row))
}

func (s *Sheet) formulaRuns() []formulaRun {
	var runs []formulaRun
	for col := 0; col < s.columns; col++ {
		previous := ""
		for row := 1; row < len(s.cells); row++ {
			current := s.pattern(Ref{Col: col, Row: row})
			switch {
			case current == "" || current != previous:
			case len(runs) > 0 && runs[len(runs)-1].col == col && runs[len(runs)-1].last == row-1:
				runs[len(runs)-1].last = row
			default:
				runs = append(runs, formulaRun{col: col, first: row - 1, last: row, text: s.cells[row-1][col]})
			}
			previous = current
		}
	}
	return runs
}

func (s *Sheet) fillPattern(col, baseRow int, base string, first, last int) {
	formula := compileLocal(base, s.decimalComma)
	for row := first; row <= last; row++ {
		s.cells[row][col] = s.rewrite(base, formula, shiftTransform(0, row-baseRow))
	}
}

func (s *Sheet) relinkAfterInsert(runs []formulaRun, at int) {
	for _, run := range runs {
		if run.first < at && at <= run.last {
			s.fillPattern(run.col, run.first, s.cells[run.first][run.col], run.first+1, run.last+1)
		}
	}
}

func (s *Sheet) relinkAfterDelete(runs []formulaRun, at int) {
	for _, run := range runs {
		switch {
		case at < run.first || at > run.last:
		case at > run.first:
			s.fillPattern(run.col, run.first, s.cells[run.first][run.col], run.first+1, run.last-1)
		default:
			s.fillPattern(run.col, run.first, run.text, run.first, run.last-1)
		}
	}
}
