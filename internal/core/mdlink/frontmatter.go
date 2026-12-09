package mdlink

import "strings"

type FrontMatter struct {
	Present bool

	EndLine int
	Title   string

	Aliases []string

	Tags []string

	Fields map[string][]string
}

func ParseFrontMatter(text string) (FrontMatter, bool) {
	fm, _, ok := parseFrontMatter(text)
	return fm, ok
}

func cutLine(s string) (line, rest string, more bool) {
	nl := strings.IndexByte(s, '\n')
	if nl < 0 {
		return strings.TrimSuffix(s, "\r"), "", false
	}
	return strings.TrimSuffix(s[:nl], "\r"), s[nl+1:], true
}

func parseFrontMatter(text string) (fm FrontMatter, bodyOff int, ok bool) {
	if !strings.HasPrefix(strings.TrimPrefix(text, byteOrderMark), "---") {
		return fm, 0, false
	}
	first, rest, more := cutLine(text)
	first = strings.TrimPrefix(first, byteOrderMark)
	if strings.TrimRight(first, " \t") != "---" || !more {
		return fm, 0, false
	}
	fm.Fields = map[string][]string{}
	scalar := map[string]bool{}
	key := ""
	for ln := 1; ; ln++ {
		if !more {

			return FrontMatter{}, 0, false
		}
		var line string
		line, rest, more = cutLine(rest)
		if d := strings.TrimRight(line, " \t"); d == "---" || d == "..." {
			fm.Present = true
			fm.EndLine = ln
			bodyOff = len(text) - len(rest)
			if !more {
				bodyOff = len(text) + 1
			}
			break
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed[0] == '#' {
			continue
		}
		if trimmed[0] == '-' && (len(trimmed) == 1 || trimmed[1] == ' ') {
			if key != "" {
				if v := yamlScalar(trimmed[1:]); v != "" {
					fm.Fields[key] = append(fm.Fields[key], v)
				}
			}
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			key = ""
			continue
		}
		k := strings.ToLower(strings.TrimSpace(line[:colon]))
		val := strings.TrimSpace(line[colon+1:])
		key = ""
		switch {
		case val == "" || val[0] == '#':
			key = k
			if _, have := fm.Fields[k]; !have {
				fm.Fields[k] = nil
			}
		case val[0] == '|' || val[0] == '>':
		case val[0] == '[':
			fm.Fields[k] = yamlFlowList(val)
		default:
			fm.Fields[k] = []string{yamlScalar(val)}
			scalar[k] = true
		}
	}

	if t := fm.Fields["title"]; len(t) > 0 {
		fm.Title = t[0]
	}

	collect := func(keys []string, sep string, strip string) []string {
		var out []string
		for _, k := range keys {
			for _, v := range fm.Fields[k] {
				parts := []string{v}
				if scalar[k] {
					parts = strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune(sep, r) })
				}
				for _, part := range parts {
					part = strings.TrimPrefix(strings.TrimSpace(part), strip)
					if part != "" {
						out = append(out, part)
					}
				}
			}
		}
		return out
	}
	fm.Aliases = collect([]string{"aliases", "alias"}, ",", "\x00")
	fm.Tags = collect([]string{"tags", "tag"}, ", \t", "#")
	return fm, bodyOff, true
}

func yamlScalar(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') {
		q := s[0]
		if end := strings.LastIndexByte(s, q); end > 0 {
			inner := s[1:end]
			if q == '"' {
				inner = strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(inner)
			} else {
				inner = strings.ReplaceAll(inner, "''", "'")
			}
			return inner
		}
	}

	if c := strings.Index(s, " #"); c >= 0 {
		s = strings.TrimSpace(s[:c])
	}
	return s
}

func yamlFlowList(s string) []string {
	s = strings.TrimSpace(s)
	if end := strings.LastIndexByte(s, ']'); end > 0 {
		s = s[1:end]
	} else {
		s = s[1:]
	}
	var out []string
	start := 0
	var quote byte
	flush := func(end int) {
		if v := yamlScalar(s[start:end]); v != "" {
			out = append(out, v)
		}
		start = end + 1
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ',':
			flush(i)
		}
	}
	flush(len(s))
	return out
}
