package safeurl

import (
	"strings"
	"unicode"
)

func Scheme(href string) string {
	compact := strings.Map(func(r rune) rune {
		if r <= ' ' || r == 0x7f {
			return -1
		}
		return unicode.ToLower(r)
	}, href)
	colon := strings.IndexByte(compact, ':')
	if colon < 0 || strings.ContainsAny(compact[:colon], "/?#") {
		return ""
	}
	return compact[:colon]
}

func hasControl(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f }) >= 0
}

func Link(href string) string {
	href = strings.TrimSpace(href)
	switch Scheme(href) {
	case "":
		if hasControl(href) {
			return "#"
		}
		return href
	case "http", "https", "mailto":
		return href
	}
	return "#"
}

var pictureData = []string{"data:image/png", "data:image/jpeg", "data:image/gif", "data:image/webp"}

func Image(src string) (string, bool) {
	src = strings.TrimSpace(src)
	switch Scheme(src) {
	case "":
		return src, src != "" && !hasControl(src)
	case "http", "https":
		return src, true
	case "data":
		compact := strings.ToLower(strings.Join(strings.Fields(src), ""))
		for _, prefix := range pictureData {
			if strings.HasPrefix(compact, prefix+";") || strings.HasPrefix(compact, prefix+",") {
				return src, true
			}
		}
	}
	return "", false
}

func Remote(src string) bool {
	switch Scheme(src) {
	case "http", "https":
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(src), "//")
}
