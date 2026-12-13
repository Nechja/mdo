package sheet

import (
	"sort"
	"strings"
)

type Function func(env Environment, args []Argument) Value

const Variadic = -1

type registered struct {
	minArgs  int
	maxArgs  int
	function Function
}

type Registry struct {
	functions map[string]registered
}

func NewRegistry() *Registry {
	r := &Registry{functions: make(map[string]registered, len(builtinFunctions))}
	for name, entry := range builtinFunctions {
		r.functions[name] = entry
	}
	return r
}

func (r *Registry) Register(name string, minArgs, maxArgs int, function Function) {
	r.functions[strings.ToUpper(name)] = registered{minArgs, maxArgs, function}
}

type FunctionInfo struct {
	Name      string
	Signature string
	Summary   string
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.functions))
	for name := range r.functions {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (r *Registry) Describe(name string) (FunctionInfo, bool) {
	upper := strings.ToUpper(name)
	entry, ok := r.functions[upper]
	if !ok {
		return FunctionInfo{}, false
	}
	if info, found := builtinCatalog[upper]; found {
		return info, true
	}
	sig := upper + "(...)"
	if entry.maxArgs == 0 {
		sig = upper + "()"
	}
	return FunctionInfo{Name: upper, Signature: sig}, true
}

func (r *Registry) Catalog() []FunctionInfo {
	names := r.Names()
	out := make([]FunctionInfo, 0, len(names))
	for _, name := range names {
		if info, ok := r.Describe(name); ok {
			out = append(out, info)
		}
	}
	return out
}

func (r *Registry) lookup(name string) (registered, bool) {
	entry, ok := r.functions[strings.ToUpper(name)]
	return entry, ok
}

type argumentReader struct {
	args    []Argument
	failure Value
	failed  bool
}

func (r *argumentReader) fail(v Value) {
	if !r.failed {
		r.failed = true
		r.failure = v
	}
}

func (r *argumentReader) has(i int) bool {
	return i < len(r.args) && !(r.args[i].grid == nil && r.args[i].value.Kind == KindEmpty)
}

func (r *argumentReader) scalar(i int) Value {
	if i >= len(r.args) {
		return Empty()
	}
	v := r.args[i].Scalar()
	if v.IsError() {
		r.fail(v)
	}
	return v
}

func (r *argumentReader) number(i int, fallback float64) float64 {
	if !r.has(i) {
		return fallback
	}
	v := r.scalar(i)
	if v.IsError() {
		return 0
	}
	number, ok := v.ToNumber()
	if !ok {
		r.fail(Failure(ErrorValue))
	}
	return number
}

func (r *argumentReader) integer(i int, fallback int) int {
	number := r.number(i, float64(fallback))
	if number > 1e9 {
		return 1e9
	}
	if number < -1e9 {
		return -1e9
	}
	return int(number)
}

func (r *argumentReader) text(i int) string {
	return r.scalar(i).ToText()
}

func (r *argumentReader) boolean(i int) bool {
	v := r.scalar(i)
	if v.IsError() {
		return false
	}
	b, ok := v.ToBool()
	if !ok {
		r.fail(Failure(ErrorValue))
	}
	return b
}

type numberSeries struct {
	numbers  []float64
	allDates bool
	money    moneyUnit
}

type moneyUnit struct {
	unit    string
	places  int
	mixed   bool
	grouped bool
}

func (m *moneyUnit) add(v Value) {
	if v.Kind == KindNumber && v.Layout == LayoutGrouped {
		m.grouped = true
		m.places = max(m.places, v.Places)
		return
	}
	if !v.Money() || m.mixed {
		return
	}
	if m.unit != "" && m.unit != v.Unit {
		m.mixed = true
		return
	}
	m.unit, m.places = v.Unit, max(m.places, v.Places)
}

func (m moneyUnit) dress(v Value) Value {
	if m.mixed || v.Kind != KindNumber || v.Layout != LayoutGeneral {
		return v
	}
	if m.unit == "" {
		if m.grouped {
			return Grouped(v.Num, m.places)
		}
		return v
	}
	return Currency(v.Num, m.unit, m.places)
}

func (series numberSeries) dress(v Value) Value { return series.money.dress(v) }

func (series *numberSeries) add(v Value, number float64) {
	series.numbers = append(series.numbers, number)
	series.allDates = series.allDates && v.Layout == LayoutDate
	series.money.add(v)
}

func (series *numberSeries) addGrid(grid [][]Value) (Value, bool) {
	for _, row := range grid {
		for _, v := range row {
			switch v.Kind {
			case KindError:
				return v, false
			case KindNumber:
				series.add(v, v.Num)
			}
		}
	}
	return Value{}, true
}

func collectNumbers(args []Argument) (numberSeries, Value, bool) {
	series := numberSeries{allDates: true}
	for _, arg := range args {
		if arg.IsRange() {
			if failure, ok := series.addGrid(arg.grid); !ok {
				return series, failure, false
			}
			continue
		}
		v := arg.value
		if v.IsError() {
			return series, v, false
		}
		number, ok := v.ToNumber()
		if !ok {
			return series, Failure(ErrorValue), false
		}
		series.add(v, number)
	}
	series.allDates = series.allDates && len(series.numbers) > 0
	return series, Value{}, true
}

func aggregate(reduce func(series numberSeries) Value) Function {
	return func(_ Environment, args []Argument) Value {
		series, failure, ok := collectNumbers(args)
		if !ok {
			return failure
		}
		return reduce(series)
	}
}

func equalValues(a, b Value) bool {
	if a.Kind == KindError || b.Kind == KindError {
		return false
	}
	if a.Kind == KindEmpty || b.Kind == KindEmpty {
		return a.Kind == b.Kind
	}
	return typeRank(a) == typeRank(b) && compareValues(a, b) == 0
}

func wildcardMatch(pattern, text string) bool {
	p, t := []rune(strings.ToLower(pattern)), []rune(strings.ToLower(text))
	pi, ti := 0, 0
	star, mark := -1, 0
	for ti < len(t) {
		switch {
		case pi < len(p) && p[pi] == '~' && pi+1 < len(p) && p[pi+1] == t[ti]:
			pi += 2
			ti++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
		case pi < len(p) && p[pi] != '~' && (p[pi] == '?' || p[pi] == t[ti]):
			pi++
			ti++
		case star >= 0:
			pi = star + 1
			mark++
			ti = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

func splitCriterion(text string) (string, string) {
	for _, op := range []string{"<>", "<=", ">=", "<", ">", "="} {
		if strings.HasPrefix(text, op) {
			return op, text[len(op):]
		}
	}
	return "", text
}

func compileCriterion(criterion Value) func(Value) bool {
	op, operand := "=", criterion
	if criterion.Kind == KindString {
		var rest string
		op, rest = splitCriterion(criterion.Str)
		if op == "" {
			op = "="
		}
		operand = ParseLiteral(rest)
	}
	matches := func(v Value) bool {
		switch operand.Kind {
		case KindEmpty:
			return v.Kind == KindEmpty
		case KindString:
			return v.Kind == KindString && wildcardMatch(operand.Str, v.Str)
		}
		return equalValues(v, operand)
	}
	switch op {
	case "=":
		return matches
	case "<>":
		return func(v Value) bool { return !v.IsError() && !matches(v) }
	}
	return func(v Value) bool {
		if v.Kind != operand.Kind || v.Kind == KindEmpty || v.Kind == KindError {
			return false
		}
		order := compareValues(v, operand)
		switch op {
		case "<":
			return order < 0
		case "<=":
			return order <= 0
		case ">":
			return order > 0
		}
		return order >= 0
	}
}
