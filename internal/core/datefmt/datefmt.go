package datefmt

import (
	"strings"
	"time"
)

var momentTokens = []struct{ moment, layout string }{
	{"YYYY", "2006"}, {"YY", "06"},
	{"MMMM", "January"}, {"MMM", "Jan"}, {"MM", "01"}, {"M", "1"},
	{"dddd", "Monday"}, {"ddd", "Mon"},
	{"DD", "02"}, {"D", "2"},
	{"HH", "15"}, {"H", "15"}, {"hh", "03"}, {"h", "3"},
	{"mm", "04"}, {"m", "4"}, {"ss", "05"}, {"s", "5"},
	{"A", "PM"}, {"a", "pm"},
}

func IsMoment(format string) bool {
	for _, t := range []string{"YY", "DD", "MM", "HH", "hh", "mm", "ddd"} {
		if strings.Contains(format, t) {
			return true
		}
	}
	return strings.ContainsAny(format, "YD") && probe.Format(format) == format
}

func Layout(format string) string {
	if !IsMoment(format) {
		return format
	}
	var b strings.Builder
	for i := 0; i < len(format); {
		if format[i] == '[' {
			if end := strings.IndexByte(format[i:], ']'); end > 0 {
				b.WriteString(format[i+1 : i+end])
				i += end + 1
				continue
			}
		}
		matched := false
		for _, t := range momentTokens {
			if strings.HasPrefix(format[i:], t.moment) {
				b.WriteString(t.layout)
				i += len(t.moment)
				matched = true
				break
			}
		}
		if !matched {
			b.WriteByte(format[i])
			i++
		}
	}
	return b.String()
}

func Format(t time.Time, format string) string { return t.Format(Layout(format)) }

var probe = time.Date(1999, time.November, 28, 23, 58, 59, 0, time.UTC)

func Valid(format string) bool {
	format = strings.TrimSpace(format)
	return format != "" && probe.Format(Layout(format)) != Layout(format)
}
