package sheet

import (
	"strings"
)

type CellContent uint8

const (
	ExportFormulas CellContent = iota
	ExportValues
)

func ParseCSV(data string, delimiter rune) [][]string {
	data = strings.TrimPrefix(data, "\xEF\xBB\xBF")
	var records [][]string
	var record []string
	var field strings.Builder
	quoted, wasQuoted := false, false
	endField := func() {
		record = append(record, field.String())
		field.Reset()
		wasQuoted = false
	}
	endRecord := func() {
		if len(record) > 0 || field.Len() > 0 || wasQuoted {
			endField()
			records = append(records, record)
		}
		record = nil
	}
	runes := []rune(data)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case quoted && r == '"' && i+1 < len(runes) && runes[i+1] == '"':
			field.WriteRune('"')
			i++
		case quoted && r == '"':
			quoted = false
		case quoted:
			field.WriteRune(r)
		case r == '"' && field.Len() == 0 && !wasQuoted:
			quoted, wasQuoted = true, true
		case r == delimiter:
			endField()
		case r == '\r' && i+1 < len(runes) && runes[i+1] == '\n':
		case r == '\n' || r == '\r':
			endRecord()
		default:
			field.WriteRune(r)
		}
	}
	endRecord()
	return records
}

func FormatCSV(records [][]string, delimiter rune) string {
	special := "\"\r\n" + string(delimiter)
	var b strings.Builder
	for _, record := range records {
		for i, field := range record {
			if i > 0 {
				b.WriteRune(delimiter)
			}
			needsQuotes := strings.ContainsAny(field, special) || field != strings.TrimSpace(field) || field == "" && len(record) == 1
			if !needsQuotes {
				b.WriteString(field)
				continue
			}
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(field, `"`, `""`))
			b.WriteByte('"')
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func FromCSV(data string, delimiter rune, options ...Option) *Sheet {
	return FromRows(ParseCSV(data, delimiter), options...)
}

func literalText(text string) string {
	if !strings.Contains(text, "\\") {
		return text
	}
	return unescapePipes(strings.ReplaceAll(text, "\\`", "`"))
}

func plainCellText(text string) string {
	text = strings.ReplaceAll(text, "<br>", "\n")
	text = strings.ReplaceAll(text, "\\`", "`")
	return unescapePipes(text)
}

func (s *Sheet) Records(content CellContent) [][]string {
	records := make([][]string, len(s.cells))
	places := make([]int, s.columns)
	for col := range places {
		places[col] = s.ColumnPlaces(col)
	}
	for row, texts := range s.cells {
		records[row] = make([]string, s.columns)
		for col, text := range texts {
			if content == ExportValues {
				text = s.ShownWith(Ref{Col: col, Row: row}, places[col])
			}
			records[row][col] = plainCellText(text)
		}
	}
	return records
}

func (s *Sheet) CSV(delimiter rune, content CellContent) string {
	return FormatCSV(s.Records(content), delimiter)
}
