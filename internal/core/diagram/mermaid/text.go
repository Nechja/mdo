package mermaid

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var entities = map[string]string{
	"quot": `"`, "lt": "<", "gt": ">", "amp": "&", "nbsp": " ", "apos": "'", "num": "#", "semi": ";",
}

func decodeEntities(s string) string {
	if !strings.ContainsAny(s, "#&") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c != '#' && c != '&' {
			b.WriteByte(c)
			i++
			continue
		}
		end := strings.IndexByte(s[i+1:], ';')
		if end <= 0 || end > 10 {
			b.WriteByte(c)
			i++
			continue
		}
		name := s[i+1 : i+1+end]
		if text, ok := entityText(name); ok {
			b.WriteString(text)
			i += end + 2
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

func entityText(name string) (string, bool) {
	if text, ok := entities[strings.ToLower(name)]; ok {
		return text, true
	}
	digits := strings.TrimPrefix(name, "#")
	base := 10
	if strings.HasPrefix(digits, "x") || strings.HasPrefix(digits, "X") {
		digits, base = digits[1:], 16
	}
	n, err := strconv.ParseInt(digits, base, 32)
	if err != nil || n <= 0 || n > unicode.MaxRune || !utf8.ValidRune(rune(n)) {
		return "", false
	}
	return string(rune(n)), true
}

func breakLines(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '<' {
			if n := breakTag(s[i:]); n > 0 {
				b.WriteByte('\n')
				i += n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func breakTag(s string) int {
	if len(s) < 4 || !strings.EqualFold(s[:3], "<br") {
		return 0
	}
	i := 3
	for i < len(s) && (s[i] == ' ' || s[i] == '/') {
		i++
	}
	if i < len(s) && s[i] == '>' {
		return i + 1
	}
	return 0
}

func cleanLabel(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		s = s[1 : len(s)-1]
		s = strings.ReplaceAll(s, "**", "")
	}
	s = breakLines(s)
	s = decodeEntities(s)
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, "\n")
}

const specialLabel = "[](){}<>|\"#;&:`%@="

func QuoteLabel(label string) string {
	text := strings.ReplaceAll(label, "\n", "<br>")
	if text != "" && !strings.ContainsAny(text, specialLabel) && strings.TrimSpace(text) == text && !startsWithKeyword(text) {
		return text
	}
	text = strings.ReplaceAll(text, "#", "#35;")
	text = strings.ReplaceAll(text, `"`, "#quot;")
	text = strings.ReplaceAll(text, "<br>", "\x00")
	text = strings.ReplaceAll(text, "<", "#lt;")
	text = strings.ReplaceAll(text, ">", "#gt;")
	text = strings.ReplaceAll(text, "\x00", "<br>")
	return `"` + text + `"`
}

func startsWithKeyword(text string) bool {
	word := strings.ToLower(strings.Fields(text + " ")[0])
	return word == "end"
}

func runeColumn(line string, offset int) int {
	if offset < 0 {
		return 0
	}
	if offset > len(line) {
		offset = len(line)
	}
	return utf8.RuneCountInString(line[:offset]) + 1
}

func isIDRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func leadingSpace(s string) int {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func trimRightSpace(s string, end int) int {
	for end > 0 && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r') {
		end--
	}
	return end
}

func stripInlineComment(s string) string {
	quote := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			quote = !quote
			continue
		}
		if !quote && s[i] == '%' && i+1 < len(s) && s[i+1] == '%' {
			return s[:i]
		}
	}
	return s
}

func firstWord(s string) string {
	s = strings.TrimSpace(s)
	for i, r := range s {
		if r == ' ' || r == '\t' || r == ';' {
			return s[:i]
		}
	}
	return s
}

var namedColours = map[string]string{
	"black": "#000000", "white": "#ffffff", "red": "#ff0000", "green": "#008000", "blue": "#0000ff",
	"yellow": "#ffff00", "orange": "#ffa500", "purple": "#800080", "pink": "#ffc0cb", "gray": "#808080",
	"grey": "#808080", "lightblue": "#add8e6", "lightgreen": "#90ee90", "lightgray": "#d3d3d3",
	"lightgrey": "#d3d3d3", "darkgray": "#a9a9a9", "darkgrey": "#a9a9a9", "cyan": "#00ffff",
	"magenta": "#ff00ff", "brown": "#a52a2a", "navy": "#000080", "teal": "#008080", "olive": "#808000",
	"maroon": "#800000", "silver": "#c0c0c0", "gold": "#ffd700", "lime": "#00ff00", "aqua": "#00ffff",
	"coral": "#ff7f50", "salmon": "#fa8072", "violet": "#ee82ee", "indigo": "#4b0082", "beige": "#f5f5dc",
	"lavender": "#e6e6fa", "khaki": "#f0e68c", "tomato": "#ff6347", "crimson": "#dc143c",
	"darkgreen": "#006400", "darkblue": "#00008b", "darkred": "#8b0000", "lightyellow": "#ffffe0",
	"lightpink": "#ffb6c1", "skyblue": "#87ceeb", "steelblue": "#4682b4", "transparent": "",
}

func normalizeColour(value string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	v = strings.TrimSuffix(v, "!important")
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "#") {
		hex := v[1:]
		if !isHex(hex) {
			return ""
		}
		switch len(hex) {
		case 3, 4:
			return "#" + string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
		case 6, 8:
			return "#" + hex[:6]
		}
		return ""
	}
	if strings.HasPrefix(v, "rgb") {
		return rgbColour(v)
	}
	return namedColours[v]
}

func isHex(s string) bool {
	for _, r := range s {
		if !strings.ContainsRune("0123456789abcdef", r) {
			return false
		}
	}
	return s != ""
}

func rgbColour(v string) string {
	open, close := strings.IndexByte(v, '('), strings.LastIndexByte(v, ')')
	if open < 0 || close <= open {
		return ""
	}
	parts := strings.FieldsFunc(v[open+1:close], func(r rune) bool { return r == ',' || r == ' ' || r == '/' })
	if len(parts) < 3 {
		return ""
	}
	var b strings.Builder
	b.WriteByte('#')
	for _, p := range parts[:3] {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || n > 255 {
			return ""
		}
		b.WriteString(strconv.FormatInt(int64(n)|0x100, 16)[1:])
	}
	return b.String()
}
