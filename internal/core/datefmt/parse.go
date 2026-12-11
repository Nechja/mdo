package datefmt

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func ParseIn(text, format, language string, loc *time.Location) (time.Time, bool) {
	if !IsMoment(format) {
		t, err := time.ParseInLocation(format, text, loc)
		return t, err == nil
	}
	p := parser{rest: text, year: -1, month: -1, day: -1, weekday: -1, languages: nameSets(language)}
	eachToken(format, func(literal, layout string) {
		if p.failed {
			return
		}
		if layout == "" {
			p.literal(literal)
			return
		}
		p.field(layout)
	})
	if p.failed || p.rest != "" || p.year < 0 || p.month < 1 || p.day < 1 {
		return time.Time{}, false
	}
	t := time.Date(p.year, time.Month(p.month), p.day, 0, 0, 0, 0, loc)
	if t.Month() != time.Month(p.month) || p.weekday >= 0 && int(t.Weekday()) != p.weekday {
		return time.Time{}, false
	}
	return t, true
}

func NameStyle(t time.Time, text, format, language string) (Style, string, bool) {
	for _, lang := range []string{language, "en"} {
		for _, capital := range []bool{false, true} {
			if s := (Style{Format: format, Capital: capital}); s.Render(t, lang) == text {
				return s, lang, true
			}
		}
	}
	return Style{Format: format}, language, false
}

type parser struct {
	rest                      string
	year, month, day, weekday int
	failed                    bool
	languages                 []names
}

func nameSets(language string) []names {
	var sets []names
	if n, ok := languages[language]; ok {
		sets = append(sets, n)
	}
	return append(sets, english())
}

func english() names {
	var n names
	for i := range 12 {
		n.months[i] = time.Month(i + 1).String()
		n.shortMonths[i] = n.months[i][:3]
	}
	for i := range 7 {
		n.days[i] = time.Weekday(i).String()
		n.shortDays[i] = n.days[i][:3]
	}
	return n
}

func (p *parser) literal(text string) {
	if len(p.rest) < len(text) || !strings.EqualFold(p.rest[:len(text)], text) {
		p.failed = true
		return
	}
	p.rest = p.rest[len(text):]
}

func (p *parser) field(layout string) {
	switch layout {
	case "2006":
		p.year = p.digits(4, 4, true)
	case "06":
		if y := p.digits(2, 2, true); y >= 0 {
			p.year = 2000 + y
		}
	case "01":
		p.month = p.digits(2, 2, true)
	case "1":
		p.month = p.digits(1, 2, false)
	case "02":
		p.day = p.digits(2, 2, true)
	case "2":
		p.day = p.digits(1, 2, false)
	case "January":
		p.month = p.name(func(n names) []string { return n.months[:] })
	case "Jan":
		p.month = p.name(func(n names) []string { return n.shortMonths[:] })
	case "Monday":
		p.weekday = p.name(func(n names) []string { return n.days[:] }) - 1
	case "Mon":
		p.weekday = p.name(func(n names) []string { return n.shortDays[:] }) - 1
	case "PM", "pm":
		p.ampm()
	case "03", "04", "05":
		p.digits(2, 2, true)
	default:
		p.digits(1, 2, true)
	}
}

func (p *parser) digits(least, most int, zero bool) int {
	n := 0
	for n < most && n < len(p.rest) && p.rest[n] >= '0' && p.rest[n] <= '9' {
		n++
	}
	if n < least || !zero && n > 1 && p.rest[0] == '0' {
		p.failed = true
		return -1
	}
	value := 0
	for _, c := range p.rest[:n] {
		value = value*10 + int(c-'0')
	}
	p.rest = p.rest[n:]
	return value
}

func (p *parser) name(list func(names) []string) int {
	best, length := -1, 0
	for _, set := range p.languages {
		for i, name := range list(set) {
			for _, form := range []string{name, strings.TrimSuffix(name, ".")} {
				if form == "" || len(form) <= length || len(p.rest) < len(form) || !strings.EqualFold(p.rest[:len(form)], form) {
					continue
				}
				if next, _ := utf8.DecodeRuneInString(p.rest[len(form):]); isLetter(next) {
					continue
				}
				best, length = i+1, len(form)
			}
		}
	}
	if best < 0 {
		p.failed = true
		return -1
	}
	p.rest = p.rest[length:]
	return best
}

func isLetter(r rune) bool { return r != utf8.RuneError && unicode.IsLetter(r) }

func (p *parser) ampm() {
	if len(p.rest) >= 2 && (strings.EqualFold(p.rest[:2], "am") || strings.EqualFold(p.rest[:2], "pm")) {
		p.rest = p.rest[2:]
		return
	}
	p.failed = true
}
