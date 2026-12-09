package sheet

import (
	"strconv"
	"strings"
)

const (
	maxColumnIndex = 18277
	maxRowIndex    = 9999998
)

type Ref struct {
	Col int
	Row int
}

func (r Ref) String() string {
	return ColumnName(r.Col) + strconv.Itoa(r.Row+1)
}

func ColumnName(index int) string {
	if index < 0 {
		return "?"
	}
	var letters []byte
	for n := index + 1; n > 0; n = (n - 1) / 26 {
		letters = append(letters, byte('A'+(n-1)%26))
	}
	for i, j := 0, len(letters)-1; i < j; i, j = i+1, j-1 {
		letters[i], letters[j] = letters[j], letters[i]
	}
	return string(letters)
}

func ColumnIndex(name string) (int, bool) {
	if name == "" || len(name) > 3 {
		return 0, false
	}
	index := 0
	for i := 0; i < len(name); i++ {
		c := name[i] | 0x20
		if c < 'a' || c > 'z' {
			return 0, false
		}
		index = index*26 + int(c-'a') + 1
	}
	return index - 1, true
}

func ParseRef(text string) (Ref, bool) {
	parsed, ok := parseAddress(strings.TrimSpace(text))
	if !ok || !parsed.hasCol || !parsed.hasRow {
		return Ref{}, false
	}
	return Ref{Col: parsed.col, Row: parsed.row}, true
}

type address struct {
	col    int
	row    int
	absCol bool
	absRow bool
}

type parsedAddress struct {
	address
	hasCol bool
	hasRow bool
}

func parseAddress(word string) (parsedAddress, bool) {
	var out parsedAddress
	i := 0
	dollar := false
	if i < len(word) && word[i] == '$' {
		dollar = true
		i++
	}
	start := i
	for i < len(word) && isASCIILetter(word[i]) {
		i++
	}
	if i > start {
		col, ok := ColumnIndex(word[start:i])
		if !ok {
			return out, false
		}
		out.col, out.absCol, out.hasCol = col, dollar, true
		dollar = false
		if i < len(word) && word[i] == '$' {
			dollar = true
			i++
		}
	}
	start = i
	for i < len(word) && isDigit(word[i]) {
		i++
	}
	if i != len(word) {
		return out, false
	}
	if i > start {
		digits := word[start:i]
		if digits[0] == '0' || len(digits) > 7 {
			return out, false
		}
		row, _ := strconv.Atoi(digits)
		out.row, out.absRow, out.hasRow = row-1, dollar, true
		dollar = false
	}
	if dollar || !out.hasCol && !out.hasRow {
		return out, false
	}
	return out, true
}

func isASCIILetter(c byte) bool {
	c |= 0x20
	return c >= 'a' && c <= 'z'
}

func (a address) columnText() string {
	if a.absCol {
		return "$" + ColumnName(a.col)
	}
	return ColumnName(a.col)
}

func (a address) rowText() string {
	if a.absRow {
		return "$" + strconv.Itoa(a.row+1)
	}
	return strconv.Itoa(a.row + 1)
}

func (a address) valid() bool {
	return a.col >= 0 && a.col <= maxColumnIndex && a.row >= 0 && a.row <= maxRowIndex
}
