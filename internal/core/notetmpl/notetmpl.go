package notetmpl

import (
	"strings"
	"time"

	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/settings"
)

type Values struct {
	Title      string
	Now        time.Time
	Clock      time.Time
	DateFormat string
	Capital    bool
	Language   string
	Extra      map[string]string
}

const cursorToken = "cursor"

func Fill(text string, v Values) (string, int) {
	var b strings.Builder
	cursor := -1
	for {
		open := strings.Index(text, "{{")
		if open < 0 {
			break
		}
		end := strings.Index(text[open+2:], "}}")
		if end < 0 {
			break
		}
		b.WriteString(text[:open])
		key := strings.TrimSpace(text[open+2 : open+2+end])
		if value, ok := v.value(key); ok {
			b.WriteString(value)
		} else if key == cursorToken && cursor < 0 {
			cursor = b.Len()
		} else {
			b.WriteString(text[open : open+4+end])
		}
		text = text[open+4+end:]
	}
	b.WriteString(text)
	return b.String(), cursor
}

func (v Values) value(key string) (string, bool) {
	name, format, custom := strings.Cut(key, ":")
	switch {
	case key == "title":
		return v.Title, true
	case key == "date":
		return datefmt.Style{Format: v.DateFormat, Capital: v.Capital}.Render(v.Now, v.Language), true
	case key == "time":
		return v.clock().Format("15:04"), true
	case custom && name == "date" && strings.TrimSpace(format) != "":
		return datefmt.FormatIn(v.Now, strings.TrimSpace(format), v.Language), true
	case custom && name == "time" && strings.TrimSpace(format) != "":
		return datefmt.FormatIn(v.clock(), strings.TrimSpace(format), v.Language), true
	}
	value, ok := v.Extra[key]
	return value, ok
}

func Uses(text, key string) bool {
	for {
		open := strings.Index(text, "{{")
		if open < 0 {
			return false
		}
		end := strings.Index(text[open+2:], "}}")
		if end < 0 {
			return false
		}
		if strings.TrimSpace(text[open+2:open+2+end]) == key {
			return true
		}
		text = text[open+4+end:]
	}
}

func (v Values) clock() time.Time {
	if v.Clock.IsZero() {
		return v.Now
	}
	return v.Clock
}

var automatic = map[string]bool{"date": true, "time": true, cursorToken: true, "open_tasks": true}

func Fields(text string) []string {
	var fields []string
	seen := map[string]bool{}
	for {
		open := strings.Index(text, "{{")
		if open < 0 {
			break
		}
		end := strings.Index(text[open+2:], "}}")
		if end < 0 {
			break
		}
		key := strings.TrimSpace(text[open+2 : open+2+end])
		text = text[open+4+end:]
		name, _, _ := strings.Cut(key, ":")
		if key == "" || seen[key] || automatic[strings.TrimSpace(name)] {
			continue
		}
		seen[key] = true
		if key == "title" {
			fields = append([]string{key}, fields...)
		} else {
			fields = append(fields, key)
		}
	}
	return fields
}

func DateFormat(s settings.Settings) string {
	daily, _ := s.Plugins["daily"].Options["format"].(string)
	if daily = strings.TrimSpace(daily); daily != "" && datefmt.Valid(daily) {
		return daily
	}
	return s.DateFormat
}
