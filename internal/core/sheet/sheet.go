package sheet

import (
	"errors"
	"sort"
	"strings"
	"time"
)

var ErrOutOfRange = errors.New("sheet: position outside the table")

const DefaultMaxDecimals = 2

type Option func(*Sheet)

func WithClock(clock func() time.Time) Option {
	return func(s *Sheet) { s.clock = clock }
}

func WithFunctions(registry *Registry) Option {
	return func(s *Sheet) {
		if registry != nil {
			s.registry = registry
		}
	}
}

func WithMaxDecimals(places int) Option {
	return func(s *Sheet) { s.maxDecimals = places }
}

func WithTabWidth(width int) Option {
	return func(s *Sheet) { s.tab = width }
}

func (s *Sheet) tabWidth() int {
	if s.tab > 0 {
		return s.tab
	}
	return 4
}

func WithName(name string) Option {
	return func(s *Sheet) { s.name = name }
}

type compiled struct {
	root    node
	failure *FormulaError
	prefix  string
	inner   string
	source  string
	suffix  string
}

type Sheet struct {
	name            string
	cells           [][]string
	aligns          []Alignment
	columns         int
	headerPrefix    string
	rowPrefix       string
	spacedDelimiter bool
	source          *sourceLayout

	registry     *Registry
	clock        func() time.Time
	maxDecimals  int
	decimalComma bool
	group        string
	tab          int
	external     func(name string) (*Sheet, ErrorCode)

	formulas   []*compiled
	values     []Value
	precedents [][]int
	dependents [][]int
}

func newSheet(rows [][]string, aligns []Alignment, options []Option) *Sheet {
	columns := max(len(aligns), 1)
	for _, row := range rows {
		columns = max(columns, len(row))
	}
	s := &Sheet{columns: columns, maxDecimals: DefaultMaxDecimals, spacedDelimiter: true}
	s.aligns = make([]Alignment, columns)
	copy(s.aligns, aligns)
	if len(rows) == 0 {
		rows = [][]string{nil}
	}
	s.cells = make([][]string, len(rows))
	for i, row := range rows {
		s.cells[i] = make([]string, columns)
		copy(s.cells[i], row)
	}
	for _, option := range options {
		option(s)
	}
	if s.registry == nil {
		s.registry = NewRegistry()
	}
	s.Recalculate()
	return s
}

func New(columns, rows int, options ...Option) *Sheet {
	columns, rows = min(max(columns, 1), maxColumnIndex+1), min(max(rows, 1), maxRowIndex+1)
	grid := make([][]string, rows)
	for i := range grid {
		grid[i] = make([]string, columns)
	}
	return newSheet(grid, nil, options)
}

func FromRows(rows [][]string, options ...Option) *Sheet {
	normalized := make([][]string, len(rows))
	for i, row := range rows {
		normalized[i] = make([]string, len(row))
		for j, text := range row {
			normalized[i][j] = normalizeCellText(text)
		}
	}
	return newSheet(normalized, nil, options)
}

func (s *Sheet) Name() string { return s.name }

func (s *Sheet) Columns() int { return s.columns }

func (s *Sheet) Rows() int { return len(s.cells) }

func (s *Sheet) Contains(ref Ref) bool {
	return ref.Col >= 0 && ref.Col < s.columns && ref.Row >= 0 && ref.Row < len(s.cells)
}

func (s *Sheet) index(ref Ref) int { return ref.Row*s.columns + ref.Col }

func (s *Sheet) refAt(index int) Ref {
	return Ref{Col: index % s.columns, Row: index / s.columns}
}

func (s *Sheet) Text(ref Ref) string {
	if !s.Contains(ref) {
		return ""
	}
	return s.cells[ref.Row][ref.Col]
}

func (s *Sheet) Value(ref Ref) Value {
	if !s.Contains(ref) {
		return Failure(ErrorReference)
	}
	return s.values[s.index(ref)]
}

func (s *Sheet) IsFormula(ref Ref) bool {
	return s.Contains(ref) && s.formulas[s.index(ref)] != nil
}

func (s *Sheet) Display(ref Ref) string {
	if !s.Contains(ref) {
		return ""
	}
	index := s.index(ref)
	if s.formulas[index] == nil {
		return s.cells[ref.Row][ref.Col]
	}
	return s.formatted(s.values[index])
}

func (s *Sheet) FormulaError(ref Ref) (FormulaError, bool) {
	if !s.IsFormula(ref) {
		return FormulaError{}, false
	}
	formula := s.formulas[s.index(ref)]
	if formula.failure == nil {
		return FormulaError{}, false
	}
	return FormulaError{Message: formula.failure.Message, Pos: len(formula.prefix) + escapedOffset(formula.inner, formula.failure.Pos)}, true
}

func escapedOffset(escaped string, plain int) int {
	offset := 0
	for i := 0; i < len(escaped) && i-offset < plain; i++ {
		if escaped[i] == '\\' && i+1 < len(escaped) && escaped[i+1] == '|' {
			offset++
			i++
		}
	}
	return plain + offset
}

func (s *Sheet) Alignment(column int) Alignment {
	if column < 0 || column >= s.columns {
		return AlignNone
	}
	return s.aligns[column]
}

func (s *Sheet) SetAlignment(column int, alignment Alignment) error {
	if column < 0 || column >= s.columns {
		return ErrOutOfRange
	}
	s.aligns[column] = alignment
	return nil
}

func (s *Sheet) SetMaxDecimals(places int) { s.maxDecimals = places }

func (s *Sheet) refsOf(indices []int) []Ref {
	refs := make([]Ref, len(indices))
	for i, index := range indices {
		refs[i] = s.refAt(index)
	}
	return refs
}

func (s *Sheet) Precedents(ref Ref) []Ref {
	if !s.Contains(ref) {
		return nil
	}
	return s.refsOf(s.precedents[s.index(ref)])
}

func (s *Sheet) Dependents(ref Ref) []Ref {
	if !s.Contains(ref) {
		return nil
	}
	return s.refsOf(s.dependents[s.index(ref)])
}

func compile(text string) *compiled { return compileLocal(text, false) }

func compileLocal(text string, decimalComma bool) *compiled {
	prefix, inner, suffix := unwrapEmphasis(text)
	if !strings.HasPrefix(inner, "=") {
		return nil
	}
	formula := &compiled{prefix: prefix, inner: inner, source: unescapePipes(inner), suffix: suffix}
	formula.root, formula.failure = parseFormula(formula.source, 1, decimalComma)
	return formula
}

func walk(n node, visit func(refNode)) {
	switch n := n.(type) {
	case refNode:
		visit(n)
	case unaryNode:
		walk(n.operand, visit)
	case percentNode:
		walk(n.operand, visit)
	case binaryNode:
		walk(n.left, visit)
		walk(n.right, visit)
	case callNode:
		for _, arg := range n.args {
			walk(arg, visit)
		}
	}
}

func (s *Sheet) precedentsOf(formula *compiled) []int {
	if formula == nil || formula.root == nil {
		return nil
	}
	seen := map[int]struct{}{}
	walk(formula.root, func(ref refNode) {
		if !s.isOwnName(ref.sheet) {
			return
		}
		area, ok := s.clip(ref)
		if !ok {
			return
		}
		for row := area.firstRow; row <= area.lastRow; row++ {
			for col := area.firstCol; col <= area.lastCol; col++ {
				seen[row*s.columns+col] = struct{}{}
			}
		}
	})
	indices := make([]int, 0, len(seen))
	for index := range seen {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	return indices
}

func (s *Sheet) externalSheets() []string {
	seen := map[string]struct{}{}
	for _, formula := range s.formulas {
		if formula == nil || formula.root == nil {
			continue
		}
		walk(formula.root, func(ref refNode) {
			if !s.isOwnName(ref.sheet) {
				seen[strings.ToLower(ref.sheet)] = struct{}{}
			}
		})
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (s *Sheet) rebuild() {
	size := len(s.cells) * s.columns
	s.formulas = make([]*compiled, size)
	s.values = make([]Value, size)
	s.precedents = make([][]int, size)
	s.dependents = make([][]int, size)
	for row, texts := range s.cells {
		for col, text := range texts {
			if strings.Contains(text, "=") {
				s.formulas[row*s.columns+col] = compileLocal(text, s.decimalComma)
			}
		}
	}
	for index, formula := range s.formulas {
		s.precedents[index] = s.precedentsOf(formula)
		for _, precedent := range s.precedents[index] {
			s.dependents[precedent] = append(s.dependents[precedent], index)
		}
	}
}

func (s *Sheet) Recalculate() {
	s.rebuild()
	s.recompute()
}

func (s *Sheet) recompute() {
	all := make([]int, len(s.values))
	for i := range all {
		all[i] = i
	}
	s.evaluate(all)
}

func (s *Sheet) environment() Environment {
	if s.clock == nil {
		return Environment{}
	}
	return Environment{Now: s.clock(), HasClock: true}
}

func (s *Sheet) evaluate(indices []int) {
	if len(indices) == 0 {
		return
	}
	evaluator := &evaluator{sheet: s, env: s.environment()}
	if len(indices) == 1 {
		index := indices[0]
		if s.dependsOnItself(index) {
			s.values[index] = Failure(ErrorCycle)
		} else {
			s.values[index] = s.compute(evaluator, index)
		}
		return
	}
	for _, component := range s.components(indices) {
		if len(component) > 1 || s.dependsOnItself(component[0]) {
			for _, index := range component {
				s.values[index] = Failure(ErrorCycle)
			}
			continue
		}
		s.values[component[0]] = s.compute(evaluator, component[0])
	}
}

func (s *Sheet) dependsOnItself(index int) bool {
	position := sort.SearchInts(s.precedents[index], index)
	return position < len(s.precedents[index]) && s.precedents[index][position] == index
}

func (s *Sheet) compute(evaluator *evaluator, index int) Value {
	formula := s.formulas[index]
	if formula == nil {
		ref := s.refAt(index)
		return localLiteral(literalText(s.cells[ref.Row][ref.Col]), s.decimalComma)
	}
	if formula.failure != nil {
		return Failure(ErrorSyntax)
	}
	result := evaluator.scalar(formula.root)
	switch result.Kind {
	case KindEmpty:
		return Number(0)
	case KindNumber:
		sanitized := Number(result.Num)
		if sanitized.Kind == KindNumber {
			sanitized.Layout, sanitized.Places, sanitized.Unit = result.Layout, result.Places, result.Unit
		}
		return sanitized
	}
	return result
}

type componentFinder struct {
	precedents [][]int
	member     []bool
	order      []int
	low        []int
	onStack    []bool
	stack      []int
	counter    int
	components [][]int
}

type frame struct {
	node int
	next int
}

func (f *componentFinder) visit(root int) {
	frames := []frame{{node: root}}
	f.open(root)
	for len(frames) > 0 {
		top := &frames[len(frames)-1]
		node := top.node
		if top.next < len(f.precedents[node]) {
			neighbour := f.precedents[node][top.next]
			top.next++
			switch {
			case !f.member[neighbour]:
			case f.order[neighbour] == 0:
				f.open(neighbour)
				frames = append(frames, frame{node: neighbour})
			case f.onStack[neighbour]:
				f.low[node] = min(f.low[node], f.order[neighbour])
			}
			continue
		}
		frames = frames[:len(frames)-1]
		if len(frames) > 0 {
			parent := frames[len(frames)-1].node
			f.low[parent] = min(f.low[parent], f.low[node])
		}
		if f.low[node] == f.order[node] {
			f.close(node)
		}
	}
}

func (f *componentFinder) open(node int) {
	f.counter++
	f.order[node], f.low[node] = f.counter, f.counter
	f.stack = append(f.stack, node)
	f.onStack[node] = true
}

func (f *componentFinder) close(root int) {
	var component []int
	for {
		node := f.stack[len(f.stack)-1]
		f.stack = f.stack[:len(f.stack)-1]
		f.onStack[node] = false
		component = append(component, node)
		if node == root {
			break
		}
	}
	f.components = append(f.components, component)
}

func (s *Sheet) components(indices []int) [][]int {
	size := len(s.values)
	finder := &componentFinder{
		precedents: s.precedents,
		member:     make([]bool, size),
		order:      make([]int, size),
		low:        make([]int, size),
		onStack:    make([]bool, size),
	}
	for _, index := range indices {
		finder.member[index] = true
	}
	for _, index := range indices {
		if finder.order[index] == 0 {
			finder.visit(index)
		}
	}
	return finder.components
}

func (s *Sheet) SetCell(ref Ref, text string) ([]Ref, error) {
	if !s.Contains(ref) {
		return nil, ErrOutOfRange
	}
	text = normalizeCellText(text)
	if text == s.cells[ref.Row][ref.Col] {
		return nil, nil
	}
	index := s.index(ref)
	s.cells[ref.Row][ref.Col] = text
	for _, precedent := range s.precedents[index] {
		s.dependents[precedent] = removeInt(s.dependents[precedent], index)
	}
	s.formulas[index] = compileLocal(text, s.decimalComma)
	s.precedents[index] = s.precedentsOf(s.formulas[index])
	for _, precedent := range s.precedents[index] {
		s.dependents[precedent] = append(s.dependents[precedent], index)
	}
	affected := s.downstream(index)
	before := make([]Value, len(affected))
	for i, cell := range affected {
		before[i] = s.values[cell]
	}
	s.evaluate(affected)
	changed := []Ref{}
	for i, cell := range affected {
		if cell == index || before[i] != s.values[cell] {
			changed = append(changed, s.refAt(cell))
		}
	}
	return changed, nil
}

func removeInt(list []int, target int) []int {
	for i, item := range list {
		if item == target {
			return append(list[:i], list[i+1:]...)
		}
	}
	return list
}

func (s *Sheet) downstream(start int) []int {
	seen := map[int]struct{}{start: {}}
	queue := []int{start}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, dependent := range s.dependents[current] {
			if _, ok := seen[dependent]; !ok {
				seen[dependent] = struct{}{}
				queue = append(queue, dependent)
			}
		}
	}
	affected := make([]int, 0, len(seen))
	for index := range seen {
		affected = append(affected, index)
	}
	sort.Ints(affected)
	return affected
}
