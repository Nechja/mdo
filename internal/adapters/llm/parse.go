package llm

import (
	"encoding/json"
	"regexp"
	"strings"
)

type rawIssue struct {
	original, replacement, message string
}

var reThink = regexp.MustCompile(`(?is)<think(?:ing)?>.*?</think(?:ing)?>`)

func stripThink(s string) string {
	s = reThink.ReplaceAllString(s, "")
	lower := strings.ToLower(s)
	if i := strings.LastIndex(lower, "</think>"); i >= 0 {
		s, lower = s[i+len("</think>"):], lower[i+len("</think>"):]
	}
	if i := strings.Index(lower, "<think>"); i >= 0 {
		s = s[:i]
	}
	return s
}

func parseIssues(content string) (issues []rawIssue, ok bool) {
	s := stripThink(content)
	var loose []rawIssue
	for i := 0; i < len(s); i++ {
		if s[i] != '{' && s[i] != '[' {
			continue
		}
		end := balancedEnd(s, i)
		if end < 0 {

			continue
		}
		var v any
		if json.Unmarshal([]byte(s[i:end]), &v) != nil {
			if json.Unmarshal([]byte(dropTrailingCommas(s[i:end])), &v) != nil {
				continue
			}
		}
		switch got, shape := interpret(v); shape {
		case shapeList:
			return got, true
		case shapeSingle:
			loose = append(loose, got...)
			i = end - 1
		}
	}
	return loose, len(loose) > 0
}

func balancedEnd(s string, start int) int {
	var stack []byte
	inString := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if inString {
			switch c {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			stack = append(stack, '}')
		case '[':
			stack = append(stack, ']')
		case '}', ']':
			if len(stack) == 0 || stack[len(stack)-1] != c {
				return -1
			}
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func dropTrailingCommas(s string) string {
	var b strings.Builder
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inString {
			b.WriteByte(c)
			if c == '\\' && i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
		}
		if c == ',' {
			j := i + 1
			for j < len(s) && (s[j] == ' ' || s[j] == '\n' || s[j] == '\t' || s[j] == '\r') {
				j++
			}
			if j < len(s) && (s[j] == '}' || s[j] == ']') {
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

type shape int

const (
	shapeNone shape = iota
	shapeList
	shapeSingle
)

func interpret(v any) ([]rawIssue, shape) {
	switch v := v.(type) {
	case []any:
		var out []rawIssue
		for _, el := range v {
			obj, isObj := el.(map[string]any)
			if !isObj {
				return nil, shapeNone
			}
			if is, ok := issueFrom(obj); ok {
				out = append(out, is)
			}
		}
		return out, shapeList
	case map[string]any:
		if len(v) == 0 {
			return nil, shapeList
		}
		if is, ok := issueFrom(v); ok {
			return []rawIssue{is}, shapeSingle
		}
		if inner, has := lookup(v, "issues"); has {
			if inner == nil {
				return nil, shapeList
			}
			if out, sh := interpret(inner); sh != shapeNone {
				return out, shapeList
			}
		}

		for _, inner := range v {
			switch inner.(type) {
			case []any, map[string]any:
				if out, sh := interpret(inner); sh == shapeList {
					return out, shapeList
				}
			}
		}
	}
	return nil, shapeNone
}

func lookup(obj map[string]any, keys ...string) (any, bool) {
	for _, want := range keys {
		for k, v := range obj {
			if strings.EqualFold(k, want) {
				return v, true
			}
		}
	}
	return nil, false
}

func lookupString(obj map[string]any, keys ...string) (string, bool) {
	v, ok := lookup(obj, keys...)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func issueFrom(obj map[string]any) (rawIssue, bool) {
	orig, ok := lookupString(obj, "original", "text", "incorrect")
	if !ok || orig == "" {
		return rawIssue{}, false
	}
	is := rawIssue{original: orig}
	is.replacement, _ = lookupString(obj, "replacement", "correction", "corrected", "suggestion", "fix")
	is.message, _ = lookupString(obj, "message", "explanation", "reason", "description")
	return is, true
}
