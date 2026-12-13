package sheet

import (
	"math"
	"strings"
)

type Kind uint8

const (
	KindEmpty Kind = iota
	KindNumber
	KindString
	KindBool
	KindError
)

type Layout uint8

const (
	LayoutGeneral Layout = iota
	LayoutDate
	LayoutPlaces
	LayoutCurrency
	LayoutGrouped
	LayoutPercent
)

type ErrorCode string

const (
	ErrorDivisionByZero ErrorCode = "#DIV/0!"
	ErrorReference      ErrorCode = "#REF!"
	ErrorName           ErrorCode = "#NAME?"
	ErrorValue          ErrorCode = "#VALUE!"
	ErrorCycle          ErrorCode = "#CYCLE!"
	ErrorSyntax         ErrorCode = "#ERR!"
	ErrorNumber         ErrorCode = "#NUM!"
	ErrorNotAvailable   ErrorCode = "#N/A"
)

var errorCodes = []ErrorCode{
	ErrorDivisionByZero, ErrorReference, ErrorName, ErrorValue,
	ErrorCycle, ErrorSyntax, ErrorNumber, ErrorNotAvailable,
}

type Value struct {
	Kind   Kind
	Num    float64
	Str    string
	Bool   bool
	Layout Layout
	Places int
	Unit   string
}

func Empty() Value { return Value{} }

func Number(f float64) Value {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Failure(ErrorNumber)
	}
	if f == 0 {
		f = 0
	}
	return Value{Kind: KindNumber, Num: f}
}

func Date(serial float64) Value {
	v := Number(serial)
	if v.Kind == KindNumber {
		v.Layout = LayoutDate
	}
	return v
}

func Currency(amount float64, unit string, places int) Value {
	v := Number(amount)
	if v.Kind == KindNumber && unit != "" {
		v.Layout, v.Unit, v.Places = LayoutCurrency, unit, min(max(places, 0), significantDigits)
	}
	return v
}

func Grouped(amount float64, places int) Value {
	v := Number(amount)
	if v.Kind == KindNumber {
		v.Layout, v.Places = LayoutGrouped, min(max(places, 0), significantDigits)
	}
	return v
}

func Percent(ratio float64) Value {
	v := Number(ratio)
	if v.Kind == KindNumber {
		v.Layout = LayoutPercent
	}
	return v
}

func ExplainError(code ErrorCode) string {
	switch code {
	case ErrorDivisionByZero:
		return "Division by zero"
	case ErrorReference:
		return "Invalid cell or range reference"
	case ErrorName:
		return "Unrecognized function or name"
	case ErrorValue:
		return "Wrong value type or argument count"
	case ErrorCycle:
		return "Circular reference between cells"
	case ErrorSyntax:
		return "Formula syntax error"
	case ErrorNumber:
		return "Numeric value out of range"
	case ErrorNotAvailable:
		return "Value not found or unavailable"
	}
	return ""
}

func (v Value) Money() bool { return v.Kind == KindNumber && v.Layout == LayoutCurrency }

func String(s string) Value { return Value{Kind: KindString, Str: s} }

func Boolean(b bool) Value { return Value{Kind: KindBool, Bool: b} }

func Failure(code ErrorCode) Value { return Value{Kind: KindError, Str: string(code)} }

func (v Value) IsError() bool { return v.Kind == KindError }

func (v Value) IsEmpty() bool { return v.Kind == KindEmpty }

func (v Value) ErrorCode() ErrorCode {
	if v.Kind != KindError {
		return ""
	}
	return ErrorCode(v.Str)
}

func (v Value) ToNumber() (float64, bool) {
	switch v.Kind {
	case KindEmpty:
		return 0, true
	case KindNumber:
		return v.Num, true
	case KindBool:
		if v.Bool {
			return 1, true
		}
		return 0, true
	case KindString:
		parsed := ParseLiteral(v.Str)
		if parsed.Kind == KindNumber {
			return parsed.Num, true
		}
	}
	return 0, false
}

func (v Value) ToBool() (bool, bool) {
	switch v.Kind {
	case KindEmpty:
		return false, true
	case KindNumber:
		return v.Num != 0, true
	case KindBool:
		return v.Bool, true
	case KindString:
		switch strings.ToUpper(strings.TrimSpace(v.Str)) {
		case "TRUE":
			return true, true
		case "FALSE":
			return false, true
		}
	}
	return false, false
}

func (v Value) ToText() string {
	switch v.Kind {
	case KindNumber:
		if v.Layout == LayoutDate {
			return formatDate(v.Num)
		}
		return formatGeneral(v.Num)
	case KindString, KindError:
		return v.Str
	case KindBool:
		if v.Bool {
			return "TRUE"
		}
		return "FALSE"
	}
	return ""
}

func typeRank(v Value) int {
	switch v.Kind {
	case KindString:
		return 1
	case KindBool:
		return 2
	case KindError:
		return 3
	}
	return 0
}

func fillEmptyLike(v, other Value) Value {
	if v.Kind != KindEmpty {
		return v
	}
	switch other.Kind {
	case KindString:
		return String("")
	case KindBool:
		return Boolean(false)
	}
	return Number(0)
}

func compareValues(a, b Value) int {
	a, b = fillEmptyLike(a, b), fillEmptyLike(b, a)
	if ra, rb := typeRank(a), typeRank(b); ra != rb {
		return sign(ra - rb)
	}
	switch a.Kind {
	case KindNumber:
		switch {
		case a.Num < b.Num:
			return -1
		case a.Num > b.Num:
			return 1
		}
		return 0
	case KindBool:
		switch {
		case a.Bool == b.Bool:
			return 0
		case b.Bool:
			return -1
		}
		return 1
	}
	return strings.Compare(strings.ToLower(a.Str), strings.ToLower(b.Str))
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
