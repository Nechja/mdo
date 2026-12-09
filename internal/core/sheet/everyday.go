package sheet

import (
	"math"
	"strings"
	"time"
)

func init() {
	builtin(1, 1, numeric(logarithm(math.Log)), "LN")
	builtin(1, 1, numeric(logarithm(math.Log10)), "LOG10")
	builtin(1, 2, logBase, "LOG")
	builtin(1, 1, numeric(exponential), "EXP")
	builtin(2, 2, daysBetween, "DAYS")
	builtin(2, 2, monthShift(false), "EDATE")
	builtin(2, 2, monthShift(true), "EOMONTH")
	builtin(1, 2, weekday, "WEEKDAY")
	builtin(1, 2, weekNumber, "WEEKNUM")
	builtin(3, 3, dateDifference, "DATEDIF")
	builtin(2, 3, networkDays, "NETWORKDAYS")
	builtin(1, Variadic, countBlank, "COUNTBLANK")
	builtin(3, Variadic, textJoin, "TEXTJOIN")
	builtin(2, Variadic, firstTrue, "IFS")
	builtin(3, Variadic, switchValue, "SWITCH")
}

func finite(x float64) Value {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return Failure(ErrorNumber)
	}
	return Number(roundSignificant(x))
}

func logarithm(log func(float64) float64) func(float64) Value {
	return func(x float64) Value {
		if x <= 0 {
			return Failure(ErrorNumber)
		}
		return finite(log(x))
	}
}

func logBase(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	x, base := reader.number(0, 0), reader.number(1, 10)
	if reader.failed {
		return reader.failure
	}
	if x <= 0 || base <= 0 {
		return Failure(ErrorNumber)
	}
	if base == 1 {
		return Failure(ErrorDivisionByZero)
	}
	return finite(math.Log(x) / math.Log(base))
}

func exponential(x float64) Value { return finite(math.Exp(x)) }

func dateArgument(reader *argumentReader, i int) (time.Time, bool) {
	serial := reader.number(i, 0)
	if reader.failed {
		return time.Time{}, false
	}
	t, ok := serialToTime(math.Floor(serial))
	if !ok {
		reader.fail(Failure(ErrorNumber))
	}
	return t, ok
}

func dateValue(t time.Time) Value {
	serial := timeToSerial(t)
	if serial < minDateSerial || serial > maxDateSerial {
		return Failure(ErrorNumber)
	}
	return Date(serial)
}

func daysBetween(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	end, start := reader.number(0, 0), reader.number(1, 0)
	if reader.failed {
		return reader.failure
	}
	return Number(math.Floor(end) - math.Floor(start))
}

func daysIn(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func addMonths(t time.Time, months int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	day := min(t.Day(), daysIn(first.Year(), first.Month()))
	return first.AddDate(0, 0, day-1)
}

func monthShift(endOfMonth bool) Function {
	return func(_ Environment, args []Argument) Value {
		reader := argumentReader{args: args}
		start, _ := dateArgument(&reader, 0)
		months := reader.number(1, 0)
		if reader.failed {
			return reader.failure
		}
		if math.Abs(months) > 120000 {
			return Failure(ErrorNumber)
		}
		shifted := addMonths(start, int(months))
		if endOfMonth {
			shifted = time.Date(shifted.Year(), shifted.Month(), daysIn(shifted.Year(), shifted.Month()), 0, 0, 0, 0, time.UTC)
		}
		return dateValue(shifted)
	}
}

func weekStart(kind int) (time.Weekday, bool) {
	switch {
	case kind == 1 || kind == 17:
		return time.Sunday, true
	case kind == 2:
		return time.Monday, true
	case kind >= 11 && kind <= 16:
		return time.Weekday((kind - 10) % 7), true
	}
	return 0, false
}

func weekday(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	t, _ := dateArgument(&reader, 0)
	kind := reader.integer(1, 1)
	if reader.failed {
		return reader.failure
	}
	if kind == 3 {
		return Number(float64((int(t.Weekday()) + 6) % 7))
	}
	first, ok := weekStart(kind)
	if !ok {
		return Failure(ErrorNumber)
	}
	return Number(float64((int(t.Weekday())-int(first)+7)%7 + 1))
}

func weekNumber(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	t, _ := dateArgument(&reader, 0)
	kind := reader.integer(1, 1)
	if reader.failed {
		return reader.failure
	}
	if kind == 21 {
		_, week := t.ISOWeek()
		return Number(float64(week))
	}
	first, ok := weekStart(kind)
	if !ok {
		return Failure(ErrorNumber)
	}
	january := time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	lead := (int(january.Weekday()) - int(first) + 7) % 7
	return Number(float64((t.YearDay()-1+lead)/7 + 1))
}

func wholeMonths(start, end time.Time) int {
	months := (end.Year()-start.Year())*12 + int(end.Month()) - int(start.Month())
	if end.Day() < start.Day() {
		months--
	}
	return months
}

func dateDifference(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	start, _ := dateArgument(&reader, 0)
	end, _ := dateArgument(&reader, 1)
	unit := strings.ToUpper(strings.TrimSpace(reader.text(2)))
	if reader.failed {
		return reader.failure
	}
	if end.Before(start) {
		return Failure(ErrorNumber)
	}
	switch unit {
	case "D":
		return Number(math.Round(end.Sub(start).Hours() / 24))
	case "M":
		return Number(float64(wholeMonths(start, end)))
	case "Y":
		return Number(float64(wholeMonths(start, end) / 12))
	case "YM":
		return Number(float64(wholeMonths(start, end) % 12))
	case "MD":
		if end.Day() >= start.Day() {
			return Number(float64(end.Day() - start.Day()))
		}
		previous := end.AddDate(0, 0, -end.Day())
		return Number(float64(daysIn(previous.Year(), previous.Month()) - start.Day() + end.Day()))
	case "YD":
		moved := time.Date(end.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
		if moved.After(end) {
			moved = time.Date(end.Year()-1, start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
		}
		return Number(math.Round(end.Sub(moved).Hours() / 24))
	}
	return Failure(ErrorNumber)
}

func networkDays(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	start, _ := dateArgument(&reader, 0)
	end, _ := dateArgument(&reader, 1)
	if reader.failed {
		return reader.failure
	}
	holidays := map[time.Time]bool{}
	if len(args) > 2 {
		for _, v := range args[2].Values() {
			switch {
			case v.IsError():
				return v
			case v.Kind == KindNumber:
				if t, ok := serialToTime(math.Floor(v.Num)); ok {
					holidays[t] = true
				}
			case v.Kind == KindString:
				if n, ok := v.ToNumber(); ok {
					if t, ok := serialToTime(math.Floor(n)); ok {
						holidays[t] = true
					}
					continue
				}
				return Failure(ErrorValue)
			}
		}
	}
	sign := 1.0
	if end.Before(start) {
		start, end, sign = end, start, -1
	}
	if end.Year()-start.Year() > 250 {
		return Failure(ErrorNumber)
	}
	weeks := int(end.Sub(start).Hours()/24) / 7
	count := weeks * 5
	for day := start.AddDate(0, 0, weeks*7); !day.After(end); day = day.AddDate(0, 0, 1) {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			count++
		}
	}
	for day := range holidays {
		if !day.Before(start) && !day.After(end) && day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			count--
		}
	}
	return Number(sign * float64(count))
}

func countBlank(_ Environment, args []Argument) Value {
	total := 0
	for _, arg := range args {
		for _, v := range arg.Values() {
			switch {
			case v.IsError() && !arg.IsRange():
				return v
			case v.Kind == KindEmpty, v.Kind == KindString && v.Str == "":
				total++
			}
		}
	}
	return Number(float64(total))
}

func textJoin(_ Environment, args []Argument) Value {
	reader := argumentReader{args: args}
	separator := reader.text(0)
	skipEmpty := reader.boolean(1)
	if reader.failed {
		return reader.failure
	}
	var parts []string
	for _, arg := range args[2:] {
		for _, v := range arg.Values() {
			if v.IsError() {
				return v
			}
			text := v.ToText()
			if skipEmpty && text == "" {
				continue
			}
			parts = append(parts, text)
		}
	}
	return String(strings.Join(parts, separator))
}

func firstTrue(_ Environment, args []Argument) Value {
	if len(args)%2 != 0 {
		return Failure(ErrorValue)
	}
	for i := 0; i < len(args); i += 2 {
		reader := argumentReader{args: args}
		holds := reader.boolean(i)
		if reader.failed {
			return reader.failure
		}
		if holds {
			return args[i+1].Scalar()
		}
	}
	return Failure(ErrorNotAvailable)
}

func switchValue(_ Environment, args []Argument) Value {
	subject := args[0].Scalar()
	if subject.IsError() {
		return subject
	}
	rest := args[1:]
	for i := 0; i+1 < len(rest); i += 2 {
		candidate := rest[i].Scalar()
		if candidate.IsError() {
			return candidate
		}
		if equalValues(subject, candidate) {
			return rest[i+1].Scalar()
		}
	}
	if len(rest)%2 == 1 {
		return rest[len(rest)-1].Scalar()
	}
	return Failure(ErrorNotAvailable)
}
