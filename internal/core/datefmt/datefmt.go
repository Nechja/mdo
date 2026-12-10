package datefmt

import (
	"strings"
	"time"
	"unicode/utf8"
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
	eachToken(format, func(literal, layout string) {
		if layout != "" {
			b.WriteString(layout)
		} else {
			b.WriteString(literal)
		}
	})
	return b.String()
}

func eachToken(format string, emit func(literal, layout string)) {
	for i := 0; i < len(format); {
		if format[i] == '[' {
			if end := strings.IndexByte(format[i:], ']'); end > 0 {
				emit(format[i+1:i+end], "")
				i += end + 1
				continue
			}
		}
		matched := false
		for _, t := range momentTokens {
			if strings.HasPrefix(format[i:], t.moment) {
				emit("", t.layout)
				i += len(t.moment)
				matched = true
				break
			}
		}
		if !matched {
			_, size := utf8.DecodeRuneInString(format[i:])
			emit(format[i:i+size], "")
			i += size
		}
	}
}

func Format(t time.Time, format string) string { return FormatIn(t, format, "") }

func FormatIn(t time.Time, format, language string) string {
	if !IsMoment(format) {
		return t.Format(format)
	}
	n, named := languages[language]
	var b strings.Builder
	eachToken(format, func(literal, layout string) {
		switch {
		case layout == "":
			b.WriteString(literal)
		case named && layout == "January":
			b.WriteString(n.months[t.Month()-1])
		case named && layout == "Jan":
			b.WriteString(n.shortMonths[t.Month()-1])
		case named && layout == "Monday":
			b.WriteString(n.days[t.Weekday()])
		case named && layout == "Mon":
			b.WriteString(n.shortDays[t.Weekday()])
		default:
			b.WriteString(t.Format(layout))
		}
	})
	return b.String()
}

var probe = time.Date(1999, time.November, 28, 23, 58, 59, 0, time.UTC)

func Valid(format string) bool {
	format = strings.TrimSpace(format)
	return format != "" && probe.Format(Layout(format)) != Layout(format)
}
