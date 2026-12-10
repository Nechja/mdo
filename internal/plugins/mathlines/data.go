package mathlines

import (
	"math"
	"strconv"
	"strings"

	"mdoffice/internal/core/sheet"
)

const (
	maxNewColumns = 52
	maxNewRows    = 2000
)

func parseSheetSize(text string) (columns, rows int, ok bool) {
	fields := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return r == 'x' || r == '×' || r == '*' || r == ',' || r == ' '
	})
	if len(fields) != 2 {
		return 0, 0, false
	}
	columns, errColumns := strconv.Atoi(fields[0])
	rows, errRows := strconv.Atoi(fields[1])
	if errColumns != nil || errRows != nil || columns < 1 || rows < 1 || columns > maxNewColumns || rows > maxNewRows {
		return 0, 0, false
	}
	return columns, rows, true
}

func blankSheetLines(columns, rows int) []string {
	grid := make([][]string, rows+1)
	for r := range grid {
		grid[r] = make([]string, columns)
	}
	return sheet.FromRows(grid).Lines()
}

type starter struct {
	name, detail string
	rows         [][]string
	right        []int
}

var starters = []starter{
	{name: "Blank", detail: "four columns with empty headings to type into"},
	{name: "Budget", detail: "household costs, planned and actual, with a total", rows: [][]string{
		{"Category", "Planned", "Actual", "Difference"},
		{"Rent", "", "", "=B2-C2"},
		{"Food", "", "", "=B3-C3"},
		{"Transport", "", "", "=B4-C4"},
		{"Fun", "", "", "=B5-C5"},
		{"Total", "=SUM(B2:B5)", "=SUM(C2:C5)", "=SUM(D2:D5)"},
	}, right: []int{1, 2, 3}},
	{name: "Team Budget", detail: "office costs against the budget with a total", rows: [][]string{
		{"Category", "Budget", "Actual", "Difference"},
		{"Travel", "", "", "=B2-C2"},
		{"Software", "", "", "=B3-C3"},
		{"Equipment", "", "", "=B4-C4"},
		{"Training", "", "", "=B5-C5"},
		{"Catering", "", "", "=B6-C6"},
		{"Other", "", "", "=B7-C7"},
		{"Total", "=SUM(B2:B7)", "=SUM(C2:C7)", "=SUM(D2:D7)"},
	}, right: []int{1, 2, 3}},
	{name: "Gradebook", detail: "scores with a per-student average", rows: [][]string{
		{"Name", "Quiz 1", "Quiz 2", "Test", "Average"},
		{"", "", "", "", "=AVERAGE(B2:D2)"},
		{"", "", "", "", "=AVERAGE(B3:D3)"},
		{"", "", "", "", "=AVERAGE(B4:D4)"},
	}, right: []int{1, 2, 3, 4}},
	{name: "Inventory", detail: "items, quantities and their value", rows: [][]string{
		{"Item", "Qty", "Price", "Value"},
		{"", "", "", "=B2*C2"},
		{"", "", "", "=B3*C3"},
		{"", "", "", "=B4*C4"},
	}, right: []int{1, 2, 3}},
}

func (s starter) firstCell() sheet.Ref {
	if len(s.rows) < 2 {
		return sheet.Ref{}
	}
	for col, text := range s.rows[1] {
		if text == "" {
			return sheet.Ref{Col: col, Row: 1}
		}
	}
	return sheet.Ref{Row: 1}
}

func (s starter) lines() []string {
	if s.rows == nil {
		return blankSheetLines(4, 4)
	}
	sh := sheet.FromRows(s.rows)
	for _, column := range s.right {
		_ = sh.SetAlignment(column, sheet.AlignRight)
	}
	return sh.Lines()
}

func delimiterOfPath(path string) rune {
	if strings.HasSuffix(strings.ToLower(path), ".tsv") || strings.HasSuffix(strings.ToLower(path), ".tab") {
		return '\t'
	}
	return ','
}

func sniffDelimiter(data string) rune {
	head, _, _ := strings.Cut(data, "\n")
	if strings.Count(head, "\t") > strings.Count(head, ",") {
		return '\t'
	}
	if strings.Count(head, ";") > strings.Count(head, ",") {
		return ';'
	}
	return ','
}

func rectangular(records [][]string) [][]string {
	width := 0
	for _, record := range records {
		width = max(width, len(record))
	}
	out := make([][]string, len(records))
	for i, record := range records {
		out[i] = make([]string, width)
		copy(out[i], record)
	}
	return out
}

func uniformCSV(text string) ([][]string, bool) {
	records := sheet.ParseCSV(text, ',')
	if len(records) < 2 || len(records[0]) < 2 {
		return nil, false
	}
	for _, record := range records {
		if len(record) != len(records[0]) {
			return nil, false
		}
	}
	return records, true
}

func parseClipboard(text string) [][]string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return nil
	}
	if strings.Contains(text, "\t") {
		return rectangular(sheet.ParseCSV(text, '\t'))
	}
	if records, ok := uniformCSV(text); ok {
		return records
	}
	lines := strings.Split(text, "\n")
	out := make([][]string, len(lines))
	for i, line := range lines {
		out[i] = []string{line}
	}
	return out
}

func formatTSV(grid [][]string) string {
	var b strings.Builder
	for r, row := range grid {
		if r > 0 {
			b.WriteByte('\n')
		}
		for c, cell := range row {
			if c > 0 {
				b.WriteByte('\t')
			}
			b.WriteString(tsvField(cell))
		}
	}
	return b.String()
}

func tsvField(cell string) string {
	cell = strings.ReplaceAll(cell, "<br>", "\n")
	if !strings.ContainsAny(cell, "\t\n\"") {
		return cell
	}
	return `"` + strings.ReplaceAll(cell, `"`, `""`) + `"`
}

type selectionStats struct {
	count   int
	numbers int
	sum     float64
}

func statsOf(sh *sheet.Sheet, a area) selectionStats {
	var stats selectionStats
	for row := a.row0; row <= a.row1; row++ {
		for col := a.col0; col <= a.col1; col++ {
			value := sh.Value(sheet.Ref{Col: col, Row: row})
			if value.IsEmpty() {
				continue
			}
			stats.count++
			if value.Kind == sheet.KindNumber {
				stats.numbers++
				stats.sum += value.Num
			}
		}
	}
	return stats
}

func formatNumber(f float64, decimals int) string {
	return sheet.FormatValue(sheet.Number(f), decimals)
}

type series struct {
	start, step float64
	date        bool
	ok          bool
}

func plainNumber(text string) (float64, bool) {
	if text == "" || strings.TrimLeft(text, "-0123456789.") != "" {
		return 0, false
	}
	number, err := strconv.ParseFloat(text, 64)
	return number, err == nil
}

func seriesValue(text string) (number float64, date, ok bool) {
	if number, ok := plainNumber(text); ok {
		return number, false, true
	}
	value := sheet.ParseLiteral(text)
	if value.Kind == sheet.KindNumber && value.Layout == sheet.LayoutDate && len(text) == len("2006-01-02") {
		return value.Num, true, true
	}
	return 0, false, false
}

func seriesAlong(cells []string) series {
	if len(cells) < 2 {
		return series{}
	}
	first, date, ok := seriesValue(cells[0])
	if !ok {
		return series{}
	}
	second, secondDate, ok := seriesValue(cells[1])
	if !ok || secondDate != date {
		return series{}
	}
	step := second - first
	for i := 2; i < len(cells); i++ {
		value, valueDate, ok := seriesValue(cells[i])
		if !ok || valueDate != date || math.Abs(value-(first+float64(i)*step)) > 1e-9 {
			return series{}
		}
	}
	return series{start: first, step: step, date: date, ok: true}
}

func (s series) at(index int) (string, bool) {
	if !s.ok {
		return "", false
	}
	value := s.start + float64(index)*s.step
	if s.date {
		return sheet.FormatValue(sheet.Date(value), 0), true
	}
	return strconv.FormatFloat(math.Round(value*1e9)/1e9, 'f', -1, 64), true
}

func seriesOf(raw [][]string, down bool) []series {
	if down {
		out := make([]series, len(raw[0]))
		for c := range out {
			column := make([]string, len(raw))
			for r := range raw {
				column[r] = raw[r][c]
			}
			out[c] = seriesAlong(column)
		}
		return out
	}
	out := make([]series, len(raw))
	for r := range raw {
		out[r] = seriesAlong(raw[r])
	}
	return out
}
