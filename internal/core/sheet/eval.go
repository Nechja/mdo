package sheet

import (
	"math"
	"strings"
	"time"
)

type Environment struct {
	Now      time.Time
	HasClock bool
}

type Argument struct {
	value Value
	grid  [][]Value
}

func ScalarArgument(v Value) Argument { return Argument{value: v} }

func RangeArgument(grid [][]Value) Argument {
	if grid == nil {
		grid = [][]Value{}
	}
	return Argument{grid: grid}
}

func (a Argument) IsRange() bool { return a.grid != nil }

func (a Argument) Rows() int {
	if a.grid == nil {
		return 1
	}
	return len(a.grid)
}

func (a Argument) Columns() int {
	if a.grid == nil {
		return 1
	}
	if len(a.grid) == 0 {
		return 0
	}
	return len(a.grid[0])
}

func (a Argument) At(row, col int) Value {
	if a.grid == nil {
		if row == 0 && col == 0 {
			return a.value
		}
		return Failure(ErrorReference)
	}
	if row < 0 || row >= len(a.grid) || col < 0 || col >= len(a.grid[row]) {
		return Failure(ErrorReference)
	}
	return a.grid[row][col]
}

func (a Argument) Scalar() Value {
	if a.grid == nil {
		return a.value
	}
	if len(a.grid) == 1 && len(a.grid[0]) == 1 {
		return a.grid[0][0]
	}
	return Failure(ErrorValue)
}

func (a Argument) Values() []Value {
	if a.grid == nil {
		return []Value{a.value}
	}
	var flat []Value
	for _, row := range a.grid {
		flat = append(flat, row...)
	}
	return flat
}

type rectangle struct {
	firstCol, firstRow int
	lastCol, lastRow   int
}

func (s *Sheet) isOwnName(name string) bool {
	return name == "" || s.name != "" && strings.EqualFold(name, s.name)
}

func (s *Sheet) clip(ref refNode) (rectangle, bool) {
	area := rectangle{
		firstCol: min(ref.from.col, ref.to.col),
		lastCol:  max(ref.from.col, ref.to.col),
		firstRow: min(ref.from.row, ref.to.row),
		lastRow:  max(ref.from.row, ref.to.row),
	}
	switch ref.kind {
	case areaColumns:
		area.firstRow, area.lastRow = 0, s.Rows()-1
	case areaRows:
		area.firstCol, area.lastCol = 0, s.columns-1
	}
	if area.firstCol < 0 || area.firstRow < 0 || area.firstCol >= s.columns || area.firstRow >= s.Rows() {
		return area, false
	}
	area.lastCol = min(area.lastCol, s.columns-1)
	area.lastRow = min(area.lastRow, s.Rows()-1)
	return area, true
}

type evaluator struct {
	sheet *Sheet
	env   Environment
}

func (e *evaluator) target(ref refNode) (*Sheet, Value) {
	if e.sheet.isOwnName(ref.sheet) {
		return e.sheet, Value{}
	}
	if e.sheet.external == nil {
		return nil, Failure(ErrorReference)
	}
	other, code := e.sheet.external(ref.sheet)
	if other == nil {
		if code == "" {
			code = ErrorReference
		}
		return nil, Failure(code)
	}
	return other, Value{}
}

func (e *evaluator) area(ref refNode) Argument {
	target, failure := e.target(ref)
	if target == nil {
		return ScalarArgument(failure)
	}
	area, ok := target.clip(ref)
	if !ok {
		return ScalarArgument(Failure(ErrorReference))
	}
	grid := make([][]Value, 0, area.lastRow-area.firstRow+1)
	for row := area.firstRow; row <= area.lastRow; row++ {
		first := row*target.columns + area.firstCol
		grid = append(grid, target.values[first:first+area.lastCol-area.firstCol+1])
	}
	return RangeArgument(grid)
}

func (e *evaluator) argument(n node) Argument {
	if ref, ok := n.(refNode); ok {
		return e.area(ref)
	}
	return ScalarArgument(e.scalar(n))
}

func (e *evaluator) scalar(n node) Value {
	switch n := n.(type) {
	case numberNode:
		return Number(n.value)
	case stringNode:
		return String(n.value)
	case boolNode:
		return Boolean(n.value)
	case errorNode:
		return Failure(n.code)
	case nameNode:
		return Failure(ErrorName)
	case refNode:
		return e.area(n).Scalar()
	case unaryNode:
		return e.unary(n)
	case percentNode:
		operand := e.scalar(n.operand)
		if operand.IsError() {
			return operand
		}
		number, ok := operand.ToNumber()
		if !ok {
			return Failure(ErrorValue)
		}
		return Percent(roundSignificant(number / 100))
	case binaryNode:
		return e.binary(n)
	case callNode:
		return e.call(n)
	}
	return Empty()
}

func (e *evaluator) unary(n unaryNode) Value {
	operand := e.scalar(n.operand)
	if operand.IsError() {
		return operand
	}
	number, ok := operand.ToNumber()
	if !ok {
		return Failure(ErrorValue)
	}
	if n.negate {
		if operand.Money() {
			return Currency(-number, operand.Unit, operand.Places)
		}
		if operand.Layout == LayoutGrouped {
			return Grouped(-number, operand.Places)
		}
		return Number(-number)
	}
	result := Number(number)
	result.Layout = operand.Layout
	return result
}

func (e *evaluator) binary(n binaryNode) Value {
	left, right := e.scalar(n.left), e.scalar(n.right)
	if left.IsError() {
		return left
	}
	if right.IsError() {
		return right
	}
	switch n.op {
	case "&":
		return String(left.ToText() + right.ToText())
	case "=":
		return Boolean(compareValues(left, right) == 0)
	case "<>":
		return Boolean(compareValues(left, right) != 0)
	case "<":
		return Boolean(compareValues(left, right) < 0)
	case "<=":
		return Boolean(compareValues(left, right) <= 0)
	case ">":
		return Boolean(compareValues(left, right) > 0)
	case ">=":
		return Boolean(compareValues(left, right) >= 0)
	}
	a, okLeft := left.ToNumber()
	b, okRight := right.ToNumber()
	if !okLeft || !okRight {
		return Failure(ErrorValue)
	}
	return moneyResult(n.op, left, right, arithmetic(n.op, left, right, a, b))
}

func moneyResult(op string, left, right, result Value) Value {
	var money moneyUnit
	switch op {
	case "+", "-":
		if left.Layout == LayoutDate || right.Layout == LayoutDate {
			return result
		}
		money.add(left)
		money.add(right)
	case "*":
		if left.Money() && right.Money() {
			return result
		}
		money.add(left)
		money.add(right)
	case "/":
		if right.Money() {
			return result
		}
		money.add(left)
	}
	return money.dress(result)
}

func isPercentOrEmpty(v Value) bool {
	return v.Kind == KindEmpty || (v.Kind == KindNumber && v.Layout == LayoutPercent)
}

func keepPercent(left, right, result Value) Value {
	if result.Kind == KindNumber && (left.Layout == LayoutPercent || right.Layout == LayoutPercent) && isPercentOrEmpty(left) && isPercentOrEmpty(right) {
		result.Layout = LayoutPercent
	}
	return result
}

func arithmetic(op string, left, right Value, a, b float64) Value {
	leftDate, rightDate := left.Layout == LayoutDate, right.Layout == LayoutDate
	switch op {
	case "+":
		result := Number(roundSignificant(a + b))
		if leftDate != rightDate {
			return asDate(result)
		}
		return keepPercent(left, right, result)
	case "-":
		result := Number(roundSignificant(a - b))
		if leftDate && !rightDate {
			return asDate(result)
		}
		return keepPercent(left, right, result)
	case "*":
		return Number(roundSignificant(a * b))
	case "/":
		if b == 0 {
			return Failure(ErrorDivisionByZero)
		}
		return Number(roundSignificant(a / b))
	case "^":
		if a == 0 && b < 0 {
			return Failure(ErrorDivisionByZero)
		}
		return Number(roundSignificant(math.Pow(a, b)))
	}
	return Failure(ErrorValue)
}

func asDate(v Value) Value {
	if v.Kind == KindNumber {
		v.Layout = LayoutDate
	}
	return v
}

func (e *evaluator) call(n callNode) Value {
	registered, ok := e.sheet.registry.lookup(n.name)
	if !ok {
		return Failure(ErrorName)
	}
	if len(n.args) < registered.minArgs || registered.maxArgs >= 0 && len(n.args) > registered.maxArgs {
		return Failure(ErrorValue)
	}
	args := make([]Argument, len(n.args))
	for i, arg := range n.args {
		args[i] = e.argument(arg)
	}
	return registered.function(e.env, args)
}
