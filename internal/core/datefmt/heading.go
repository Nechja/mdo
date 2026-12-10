package datefmt

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Style struct {
	Format  string
	Capital bool
}

func (s Style) Render(t time.Time, language string) string {
	out := FormatIn(t, s.Format, language)
	if !s.Capital {
		return out
	}
	r, size := utf8.DecodeRuneInString(out)
	return string(unicode.ToUpper(r)) + out[size:]
}

func StyleOf(t time.Time, text, language string, preferred ...string) (Style, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Style{}, false
	}
	for _, format := range append(preferred, candidates()...) {
		if format == "" || !IsMoment(format) {
			continue
		}
		got := FormatIn(t, format, language)
		if got == text {
			return Style{Format: format}, true
		}
		if strings.EqualFold(got, text) {
			first, _ := utf8.DecodeRuneInString(text)
			return Style{Format: format, Capital: unicode.IsUpper(first)}, Style{Format: format, Capital: unicode.IsUpper(first)}.Render(t, language) == text
		}
	}
	return Style{}, false
}

func candidates() []string {
	var cores []string
	for _, d := range []string{"D", "DD"} {
		for _, m := range []string{"MMMM", "MMM"} {
			for _, core := range []string{d + " " + m, d + ". " + m, d + " [de] " + m} {
				cores = append(cores, core, core+" YYYY", core+" [de] YYYY")
			}
			cores = append(cores, m+" "+d, m+" "+d+", YYYY", m+" "+d+" YYYY")
		}
	}
	for _, sep := range []string{"-", "/", ".", "_"} {
		for _, order := range [][3]string{{"YYYY", "MM", "DD"}, {"DD", "MM", "YYYY"}, {"MM", "DD", "YYYY"}, {"D", "M", "YYYY"}, {"M", "D", "YYYY"}} {
			cores = append(cores, strings.Join(order[:], sep))
		}
	}
	var out []string
	for _, prefix := range []string{"", "dddd ", "dddd, ", "ddd ", "ddd, "} {
		for _, core := range cores {
			out = append(out, prefix+core)
		}
	}
	return append(out, "dddd")
}
