package sheet

import (
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var builtinFunctions = map[string]registered{}

func builtin(minArgs, maxArgs int, function Function, names ...string) {
	for _, name := range names {
		builtinFunctions[name] = registered{minArgs, maxArgs, function}
	}
}

func init() {
	builtin(1, Variadic, aggregate(dressed(sum)), "SUM")
	builtin(1, Variadic, aggregate(dressed(average)), "AVERAGE", "AVG")
	builtin(1, Variadic, aggregate(dressed(minimum)), "MIN")
	builtin(1, Variadic, aggregate(dressed(maximum)), "MAX")
	builtin(1, Variadic, aggregate(product), "PRODUCT")
	builtin(1, Variadic, aggregate(dressed(median)), "MEDIAN")
	builtin(1, Variadic, aggregate(deviation(1, math.Sqrt)), "STDEV", "STDEV.S")
	builtin(1, Variadic, aggregate(deviation(0, math.Sqrt)), "STDEVP", "STDEV.P")
	builtin(1, Variadic, aggregate(deviation(1, nil)), "VAR", "VAR.S")
	builtin(1, Variadic, aggregate(deviation(0, nil)), "VARP", "VAR.P")
	builtin(1, Variadic, whole(count), "COUNT")
	builtin(1, Variadic, whole(countNonEmpty), "COUNTA")
	builtin(2, 2, whole(countIf), "COUNTIF")
	builtin(2, 3, sumIf, "SUMIF")
	builtin(3, Variadic, sumIfs, "SUMIFS")
	builtin(2, Variadic, whole(countIfs), "COUNTIFS")
	builtin(2, 3, averageIf, "AVERAGEIF")
	builtin(1, 2, rounding(math.Round), "ROUND")
	builtin(1, 2, rounding(awayFromZero), "ROUNDUP")
	builtin(1, 2, rounding(math.Trunc), "ROUNDDOWN")
	builtin(1, 2, keepingFormat(toMultiple(math.Floor, true)), "FLOOR")
	builtin(1, 2, keepingFormat(toMultiple(math.Ceil, false)), "CEILING")
	builtin(1, 1, keepingFormat(numeric(func(x float64) Value { return Number(math.Floor(x)) })), "INT")
	builtin(1, 1, keepingFormat(numeric(func(x float64) Value { return Number(math.Abs(x)) })), "ABS")
	builtin(1, 1, numeric(squareRoot), "SQRT")
	builtin(2, 2, power, "POWER")
	builtin(2, 2, modulo, "MOD")
	builtin(2, 3, choose, "IF")
	builtin(2, 2, ifError, "IFERROR")
	builtin(1, Variadic, logical(true), "AND")
	builtin(1, Variadic, logical(false), "OR")
	builtin(1, 1, negation, "NOT")
	builtin(1, Variadic, concatenate, "CONCAT", "CONCATENATE")
	builtin(1, 1, textual(func(s string) Value { return Number(float64(utf8.RuneCountInString(s))) }), "LEN")
	builtin(1, 1, textual(func(s string) Value { return String(strings.ToUpper(s)) }), "UPPER")
	builtin(1, 1, textual(func(s string) Value { return String(strings.ToLower(s)) }), "LOWER")
	builtin(1, 1, textual(func(s string) Value { return String(strings.Join(strings.Fields(s), " ")) }), "TRIM")
	builtin(1, 2, leftText, "LEFT")
	builtin(1, 2, rightText, "RIGHT")
	builtin(3, 3, middleText, "MID")
	builtin(2, 2, formatText, "TEXT")
	builtin(1, 1, parseValue, "VALUE")
	builtin(0, 0, today, "TODAY")
	builtin(0, 0, now, "NOW")
	builtin(3, 3, dateFromParts, "DATE")
	builtin(1, 1, datePart(func(t time.Time) int { return t.Year() }), "YEAR")
	builtin(1, 1, datePart(func(t time.Time) int { return int(t.Month()) }), "MONTH")
	builtin(1, 1, datePart(func(t time.Time) int { return t.Day() }), "DAY")
	builtin(3, 4, verticalLookup, "VLOOKUP")
	builtin(3, 4, crossLookup, "XLOOKUP")
	builtin(2, 3, indexInto, "INDEX")
	builtin(2, 3, matchPosition, "MATCH")
}

func dressed(reduce func(series numberSeries) Value) func(series numberSeries) Value {
	return func(series numberSeries) Value { return series.dress(reduce(series)) }
}

func total(numbers []float64) float64 {
	sum := 0.0
	for _, n := range numbers {
		sum += n
	}
	return roundSignificant(sum)
}

func sum(series numberSeries) Value { return Number(total(series.numbers)) }

func average(series numberSeries) Value {
	if len(series.numbers) == 0 {
		return Failure(ErrorDivisionByZero)
	}
	return Number(roundSignificant(total(series.numbers) / float64(len(series.numbers))))
}

func extreme(series numberSeries, better func(a, b float64) bool) Value {
	if len(series.numbers) == 0 {
		return Number(0)
	}
	best := series.numbers[0]
	for _, n := range series.numbers[1:] {
		if better(n, best) {
			best = n
		}
	}
	if series.allDates {
		return Date(best)
	}
	return Number(best)
}

func minimum(series numberSeries) Value {
	return extreme(series, func(a, b float64) bool { return a < b })
}

func maximum(series numberSeries) Value {
	return extreme(series, func(a, b float64) bool { return a > b })
}

func product(series numberSeries) Value {
	if len(series.numbers) == 0 {
		return Number(0)
	}
	result := 1.0
	for _, n := range series.numbers {
		result *= n
	}
	return Number(roundSignificant(result))
}

func median(series numberSeries) Value {
	count := len(series.numbers)
	if count == 0 {
		return Failure(ErrorNumber)
	}
	sorted := append([]float64(nil), series.numbers...)
	sort.Float64s(sorted)
	if count%2 == 1 {
		return Number(sorted[count/2])
	}
	return Number(roundSignificant((sorted[count/2-1] + sorted[count/2]) / 2))
}

func deviation(lost int, finish func(float64) float64) func(series numberSeries) Value {
	return func(series numberSeries) Value {
		count := float64(len(series.numbers))
		if count <= float64(lost) || count == 0 {
			return Failure(ErrorDivisionByZero)
		}
		mean := 0.0
		for _, n := range series.numbers {
			mean += n / count
		}
		squares := 0.0
		for _, n := range series.numbers {
			squares += (n - mean) * (n - mean)
		}
		result := squares / (count - float64(lost))
		if finish != nil {
			result = finish(result)
		}
		return Number(roundSignificant(result))
	}
}

func count(_ Environment, args []Argument) Value {
	total := 0
	for _, arg := range args {
		if !arg.IsRange() {
			if _, ok := arg.value.ToNumber(); ok && arg.value.Kind != KindEmpty {
				total++
			}
			continue
		}
		for _, v := range arg.Values() {
			if v.Kind == KindNumber {
				total++
			}
		}
	}
	return Number(float64(total))
}

func countNonEmpty(_ Environment, args []Argument) Value {
	total := 0
	for _, arg := range args {
		for _, v := range arg.Values() {
			if v.Kind != KindEmpty {
				total++
			}
		}
	}
	return Number(float64(total))
}

func countIf(_ Environment, args []Argument) Value {
	criterion := args[1].Scalar()
	if criterion.IsError() {
		return criterion
	}
	matches := compileCriterion(criterion)
	total := 0
	for _, v := range args[0].Values() {
		if matches(v) {
			total++
		}
	}
	return Number(float64(total))
}

func sumIf(_ Environment, args []Argument) Value {
	criterion := args[1].Scalar()
	if criterion.IsError() {
		return criterion
	}
	matches := compileCriterion(criterion)
	tested, summed := args[0], args[0]
	if len(args) == 3 {
		summed = args[2]
	}
	var numbers []float64
	var money moneyUnit
	for row := 0; row < tested.Rows(); row++ {
		for col := 0; col < tested.Columns(); col++ {
			if !matches(tested.At(row, col)) || row >= summed.Rows() || col >= summed.Columns() {
				continue
			}
			v := summed.At(row, col)
			if v.IsError() {
				return v
			}
			if v.Kind == KindNumber {
				numbers = append(numbers, v.Num)
				money.add(v)
			}
		}
	}
	return money.dress(Number(total(numbers)))
}

type conditions struct {
	ranges  []Argument
	matches []func(Value) bool
}

func conditionsOf(args []Argument, rows, columns int) (conditions, Value, bool) {
	var c conditions
	if len(args)%2 != 0 {
		return c, Failure(ErrorValue), false
	}
	for i := 0; i < len(args); i += 2 {
		criterion := args[i+1].Scalar()
		if criterion.IsError() {
			return c, criterion, false
		}
		if args[i].Rows() != rows || args[i].Columns() != columns {
			return c, Failure(ErrorValue), false
		}
		c.ranges = append(c.ranges, args[i])
		c.matches = append(c.matches, compileCriterion(criterion))
	}
	return c, Value{}, true
}

func (c conditions) hold(row, col int) bool {
	for i, r := range c.ranges {
		if !c.matches[i](r.At(row, col)) {
			return false
		}
	}
	return true
}

func sumIfs(_ Environment, args []Argument) Value {
	summed := args[0]
	c, failure, ok := conditionsOf(args[1:], summed.Rows(), summed.Columns())
	if !ok {
		return failure
	}
	var numbers []float64
	var money moneyUnit
	for row := 0; row < summed.Rows(); row++ {
		for col := 0; col < summed.Columns(); col++ {
			if !c.hold(row, col) {
				continue
			}
			v := summed.At(row, col)
			if v.IsError() {
				return v
			}
			if v.Kind == KindNumber {
				numbers = append(numbers, v.Num)
				money.add(v)
			}
		}
	}
	return money.dress(Number(total(numbers)))
}

func countIfs(_ Environment, args []Argument) Value {
	rows, columns := args[0].Rows(), args[0].Columns()
	c, failure, ok := conditionsOf(args, rows, columns)
	if !ok {
		return failure
	}
	matched := 0
	for row := 0; row < rows; row++ {
		for col := 0; col < columns; col++ {
			if c.hold(row, col) {
				matched++
			}
		}
	}
	return Number(float64(matched))
}

func averageIf(_ Environment, args []Argument) Value {
	criterion := args[1].Scalar()
	if criterion.IsError() {
		return criterion
	}
	matches := compileCriterion(criterion)
	tested, averaged := args[0], args[0]
	if len(args) == 3 {
		averaged = args[2]
	}
	series := numberSeries{}
	for row := 0; row < tested.Rows() && row < averaged.Rows(); row++ {
		for col := 0; col < tested.Columns() && col < averaged.Columns(); col++ {
			if !matches(tested.At(row, col)) {
				continue
			}
			v := averaged.At(row, col)
			if v.IsError() {
				return v
			}
			if v.Kind == KindNumber {
				series.numbers = append(series.numbers, v.Num)
				series.money.add(v)
			}
		}
	}
	return series.dress(average(series))
}

func crossLookup(_ Environment, args []Argument) Value {
	key := args[0].Scalar()
	if key.IsError() {
		return key
	}
	lookup, results := args[1], args[2]
	vertical := lookup.Columns() == 1
	if !vertical && lookup.Rows() != 1 {
		return Failure(ErrorValue)
	}
	count := lookup.Rows()
	if !vertical {
		count = lookup.Columns()
	}
	for i := 0; i < count; i++ {
		candidate := lookup.At(0, i)
		if vertical {
			candidate = lookup.At(i, 0)
		}
		if !equalValues(candidate, key) {
			continue
		}
		if vertical {
			if i >= results.Rows() {
				return Failure(ErrorValue)
			}
			return results.At(i, 0)
		}
		if i >= results.Columns() {
			return Failure(ErrorValue)
		}
		return results.At(0, i)
	}
	if len(args) == 4 {
		return args[3].Scalar()
	}
	return Failure(ErrorNotAvailable)
}

func awayFromZero(x float64) float64 {
	if x < 0 {
		return math.Floor(x)
	}
	return math.Ceil(x)
}

func rounding(round func(float64) float64) Function {
	return func(_ Environment, args []Argument) Value {
		reader := argumentReader{args: args}
		x := reader.number(0, 0)
		places := reader.integer(1, 0)
		if reader.failed {
			return reader.failure
		}
		result := Number(x)
		if places <= significantDigits {
			scale := math.Pow(10, float64(max(places, -300)))
			scaled := roundSignificant(x * scale)
			if !math.IsInf(scaled, 0) {
				result = Number(roundSignificant(round(scaled) / scale))
			}
		}
		if result.Kind == KindNumber {
			result.Layout = LayoutPlaces
			result.Places = min(max(places, 0), significantDigits)
		}
		return formatOf(reader.scalar(0), result)
	}
}

func formatOf(source, result Value) Value {
	if result.Kind != KindNumber || source.Kind != KindNumber {
		return result
	}
	places := source.Places
	if result.Layout == LayoutPlaces {
		places = result.Places
	}
	switch source.Layout {
	case LayoutCurrency:
		return Currency(result.Num, source.Unit, places)
	case LayoutGrouped:
		return Grouped(result.Num, places)
	}
	return result
}

func keepingFormat(function Function) Function {
	return func(env Environment, args []Argument) Value {
		result := function(env, args)
		if len(args) == 0 || result.Layout != LayoutGeneral {
			return result
		}
		return formatOf(args[0].Scalar(), result)
	}
}

func whole(function Function) Function {
	return func(env Environment, args []Argument) Value {
		result := function(env, args)
		if result.Kind == KindNumber && result.Layout == LayoutGeneral {
			result.Layout, result.Places = LayoutPlaces, 0
		}
		return result
	}
}

func toMultiple(round func(float64) float64, zeroDivides bool) Function {
	return func(_ Environment, args []Argument) Value {
		reader := argumentReader{args: args}
		x := reader.number(0, 0)
		significance := reader.number(1, 1)
		if reader.failed {
			return reader.failure
		}
		if significance == 0 {
			if zeroDivides {
				return Failure(ErrorDivisionByZero)
			}
			return Number(0)
		}
		return Number(roundSignificant(round(roundSignificant(x/significance)) * significance))
	}
}

func numeric(apply func(x float64) Value) Function {
	return func(_ Environment, args []Argument) Value {
		reader := argumentReader{args: args}
		x := reader.number(0, 0)
		if reader.failed {
			return reader.failure
		}
		return apply(x)
	}
}

func squareRoot(x float64) Value {
	if x < 0 {
		return Failure(ErrorNumber)
	}
	return Number(roundSignificant(math.Sqrt(x)))
}

func power(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	base, exponent := reader.number(0, 0), reader.number(1, 0)
	if reader.failed {
		return reader.failure
	}
	if base == 0 && exponent < 0 {
		return Failure(ErrorDivisionByZero)
	}
	return Number(roundSignificant(math.Pow(base, exponent)))
}

func modulo(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	dividend, divisor := reader.number(0, 0), reader.number(1, 0)
	if reader.failed {
		return reader.failure
	}
	if divisor == 0 {
		return Failure(ErrorDivisionByZero)
	}
	remainder := math.Mod(dividend, divisor)
	if remainder != 0 && (remainder < 0) != (divisor < 0) {
		remainder += divisor
	}
	return Number(roundSignificant(remainder))
}

func choose(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	condition := reader.boolean(0)
	if reader.failed {
		return reader.failure
	}
	if condition {
		return args[1].Scalar()
	}
	if len(args) < 3 {
		return Boolean(false)
	}
	return args[2].Scalar()
}

func ifError(_ Environment, args []Argument) Value {
	if v := args[0].Scalar(); !v.IsError() {
		return v
	}
	return args[1].Scalar()
}

func logical(all bool) Function {
	return func(_ Environment, args []Argument) Value {
		result := all
		seen := false
		for _, arg := range args {
			for _, v := range arg.Values() {
				if v.IsError() {
					return v
				}
				if arg.IsRange() && (v.Kind == KindString || v.Kind == KindEmpty) {
					continue
				}
				b, ok := v.ToBool()
				if !ok {
					return Failure(ErrorValue)
				}
				seen = true
				if all {
					result = result && b
				} else {
					result = result || b
				}
			}
		}
		if !seen {
			return Failure(ErrorValue)
		}
		return Boolean(result)
	}
}

func negation(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	b := reader.boolean(0)
	if reader.failed {
		return reader.failure
	}
	return Boolean(!b)
}

func concatenate(_ Environment, args []Argument) Value {
	var b strings.Builder
	for _, arg := range args {
		for _, v := range arg.Values() {
			if v.IsError() {
				return v
			}
			b.WriteString(v.ToText())
		}
	}
	return String(b.String())
}

func textual(apply func(s string) Value) Function {
	return func(_ Environment, args []Argument) Value {
		reader := argumentReader{args: args}
		s := reader.text(0)
		if reader.failed {
			return reader.failure
		}
		return apply(s)
	}
}

func slice(args []Argument, defaultCount int, cut func(runes []rune, count int) []rune) Value {
	reader := argumentReader{args: args}
	runes := []rune(reader.text(0))
	count := reader.integer(1, defaultCount)
	if reader.failed {
		return reader.failure
	}
	if count < 0 {
		return Failure(ErrorValue)
	}
	return String(string(cut(runes, min(count, len(runes)))))
}

func leftText(_ Environment, args []Argument) Value {
	return slice(args, 1, func(runes []rune, count int) []rune { return runes[:count] })
}

func rightText(_ Environment, args []Argument) Value {
	return slice(args, 1, func(runes []rune, count int) []rune { return runes[len(runes)-count:] })
}

func middleText(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	runes := []rune(reader.text(0))
	start, count := reader.integer(1, 1), reader.integer(2, 0)
	if reader.failed {
		return reader.failure
	}
	if start < 1 || count < 0 {
		return Failure(ErrorValue)
	}
	first := min(start-1, len(runes))
	return String(string(runes[first:min(first+count, len(runes))]))
}

func formatText(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	v, pattern := reader.scalar(0), reader.text(1)
	if reader.failed {
		return reader.failure
	}
	return String(FormatPattern(v, pattern))
}

func parseValue(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	v := reader.scalar(0)
	if reader.failed {
		return reader.failure
	}
	number, ok := v.ToNumber()
	if !ok || v.Kind == KindBool {
		return Failure(ErrorValue)
	}
	return Number(number)
}

func today(env Environment, _ []Argument) Value {
	if !env.HasClock {
		return Failure(ErrorNotAvailable)
	}
	return Date(math.Floor(timeToSerial(env.Now)))
}

func now(env Environment, _ []Argument) Value {
	if !env.HasClock {
		return Failure(ErrorNotAvailable)
	}
	return Date(timeToSerial(env.Now.Truncate(time.Second)))
}

func dateFromParts(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	year, month, day := reader.integer(0, 0), reader.integer(1, 0), reader.integer(2, 0)
	if reader.failed {
		return reader.failure
	}
	if year < 0 || year > 9999 || month < -120000 || month > 120000 || day < -4000000 || day > 4000000 {
		return Failure(ErrorNumber)
	}
	serial := timeToSerial(time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC))
	if serial < minDateSerial || serial > maxDateSerial {
		return Failure(ErrorNumber)
	}
	return Date(serial)
}

func datePart(part func(t time.Time) int) Function {
	return numeric(func(serial float64) Value {
		t, ok := serialToTime(serial)
		if !ok {
			return Failure(ErrorNumber)
		}
		return Number(float64(part(t)))
	})
}

func verticalLookup(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	key := reader.scalar(0)
	column := reader.integer(2, 1)
	if reader.failed {
		return reader.failure
	}
	table := args[1]
	if column < 1 {
		return Failure(ErrorValue)
	}
	if column > table.Columns() {
		return Failure(ErrorReference)
	}
	for row := 0; row < table.Rows(); row++ {
		if equalValues(table.At(row, 0), key) {
			return table.At(row, column-1)
		}
	}
	return Failure(ErrorNotAvailable)
}

func indexInto(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	row, column := reader.integer(1, 1), reader.integer(2, 1)
	if reader.failed {
		return reader.failure
	}
	table := args[0]
	if len(args) == 2 && table.Rows() == 1 && table.Columns() > 1 {
		row, column = 1, row
	}
	if row < 1 || column < 1 {
		return Failure(ErrorValue)
	}
	if row > table.Rows() || column > table.Columns() {
		return Failure(ErrorReference)
	}
	return table.At(row-1, column-1)
}

func matchPosition(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	key := reader.scalar(0)
	mode := reader.integer(2, 0)
	if reader.failed {
		return reader.failure
	}
	candidates := args[1].Values()
	if args[1].Rows() > 1 && args[1].Columns() > 1 {
		return Failure(ErrorNotAvailable)
	}
	found := 0
	for i, candidate := range candidates {
		if candidate.Kind == KindError || candidate.Kind == KindEmpty || typeRank(candidate) != typeRank(key) {
			continue
		}
		order := compareValues(candidate, key)
		switch {
		case mode == 0 && order == 0:
			return Number(float64(i + 1))
		case mode > 0 && order <= 0, mode < 0 && order >= 0:
			found = i + 1
		}
	}
	if found == 0 {
		return Failure(ErrorNotAvailable)
	}
	return Number(float64(found))
}
