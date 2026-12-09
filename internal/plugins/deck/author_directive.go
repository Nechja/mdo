package deck

import (
	"slices"
	"strings"

	"mdoffice/internal/plugins/deck/slide"
)

const (
	directiveOpen  = "<!--"
	directiveClose = "-->"
)

type directiveParts struct {
	key                  string
	keyStart, keyEnd     int
	valueStart, valueEnd int
	hasValue             bool
}

func directiveNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

func directiveSkipSpaces(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func directiveTrimRight(s string, from, to int) int {
	for to > from && (s[to-1] == ' ' || s[to-1] == '\t') {
		to--
	}
	return to
}

func splitDirective(line string, from int) (directiveParts, bool) {
	keyStart := directiveSkipSpaces(line, from)
	keyEnd := keyStart
	for keyEnd < len(line) && directiveNameByte(line[keyEnd]) && !strings.HasPrefix(line[keyEnd:], directiveClose) {
		keyEnd++
	}
	if keyEnd == keyStart {
		return directiveParts{}, false
	}
	end := len(line)
	if i := strings.Index(line[keyEnd:], directiveClose); i >= 0 {
		end = keyEnd + i
	}
	parts := directiveParts{key: strings.ToLower(line[keyStart:keyEnd]), keyStart: keyStart, keyEnd: keyEnd}
	after := directiveSkipSpaces(line, keyEnd)
	if after < end && line[after] == ':' {
		parts.hasValue = true
		parts.valueStart = directiveSkipSpaces(line, after+1)
		parts.valueEnd = max(directiveTrimRight(line, parts.valueStart, end), parts.valueStart)
		return parts, true
	}
	if strings.TrimSpace(line[after:end]) != "" {
		return directiveParts{}, false
	}
	return parts, true
}

func singleLineDirective(line string) (directiveParts, bool) {
	t := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(t, directiveOpen) {
		return directiveParts{}, false
	}
	return splitDirective(line, len(line)-len(t)+len(directiveOpen))
}

func knownDirective(name string) bool {
	bare := strings.TrimPrefix(name, "_")
	for _, d := range slide.DirectiveNames() {
		if d.Name == name || d.Name == bare {
			return true
		}
	}
	switch bare {
	case "step", "build", "col", "split", "note", "speaker":
		return true
	}
	return len(slide.DirectiveValues(bare)) > 0
}

type lineFix struct {
	text     string
	from, to string
}

func valueOptions(key string) (options []string, colours bool) {
	bare := strings.TrimPrefix(key, "_")
	options = slide.DirectiveValues(bare)
	switch bare {
	case "bg", "background", "backgroundcolor", "background-color", "color", "colour", "ink", "band", "bands", "stripe", "stripes":
		colours = true
	}
	return options, colours
}

func directiveValueSeparator(c byte) bool { return c == ' ' || c == ',' || c == '+' || c == '\t' }

func fixValueWords(line string, start, end int, options []string, colours bool) (string, string, string, bool) {
	var b strings.Builder
	b.WriteString(line[:start])
	from, to := "", ""
	i := start
	for i < end {
		if directiveValueSeparator(line[i]) {
			b.WriteByte(line[i])
			i++
			continue
		}
		j := i
		for j < end && !directiveValueSeparator(line[j]) {
			j++
		}
		word := line[i:j]
		lower := strings.ToLower(word)
		switch {
		case slices.Contains(options, lower), colours && slide.ColorSyntax(word):
			b.WriteString(word)
		default:
			near, ok := slide.Nearest(word, options)
			if !ok {
				return "", "", "", false
			}
			if from == "" {
				from, to = word, near
			}
			b.WriteString(near)
		}
		i = j
	}
	if from == "" {
		return "", "", "", false
	}
	b.WriteString(line[end:])
	return b.String(), from, to, true
}

func fixSlideDirective(line string) (lineFix, bool) {
	if slide.DirectiveProblem(line) == "" {
		return lineFix{}, false
	}
	parts, ok := singleLineDirective(line)
	if !ok {
		return lineFix{}, false
	}
	var fix lineFix
	if !knownDirective(parts.key) {
		near, ok := slide.NearDirective(parts.key)
		if !ok {
			return lineFix{}, false
		}
		fix = lineFix{text: line[:parts.keyStart] + near + line[parts.keyEnd:], from: line[parts.keyStart:parts.keyEnd], to: near}
	} else {
		if !parts.hasValue {
			return lineFix{}, false
		}
		options, colours := valueOptions(parts.key)
		text, from, to, ok := fixValueWords(line, parts.valueStart, parts.valueEnd, options, colours)
		if !ok {
			return lineFix{}, false
		}
		fix = lineFix{text: text, from: from, to: to}
	}
	if slide.DirectiveProblem(fix.text) != "" {
		return lineFix{}, false
	}
	return fix, true
}

func fixMetaLine(line string, themes []string) (lineFix, bool) {
	parts, ok := splitDirective(line, 0)
	if !ok || !parts.hasValue || parts.keyStart == 0 {
		return lineFix{}, false
	}
	var options []string
	colours := false
	switch parts.key {
	case "theme":
		options = themes
	case "align":
		options = slide.DirectiveValues("align")
	default:
		options, colours = valueOptions(parts.key)
	}
	start, end := parts.valueStart, parts.valueEnd
	if end-start >= 2 && (line[start] == '"' || line[start] == '\'') && line[end-1] == line[start] {
		start, end = start+1, end-1
	}
	text, from, to, ok := fixValueWords(line, start, end, options, colours)
	if !ok {
		return lineFix{}, false
	}
	if parts.key != "theme" {
		if _, _, problem := slide.MetaProblem(text); problem != "" {
			return lineFix{}, false
		}
	}
	return lineFix{text: text, from: from, to: to}, true
}
