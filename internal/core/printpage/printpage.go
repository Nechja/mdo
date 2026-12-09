package printpage

import (
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

func WithBase(page, dir string) string {
	if dir == "" {
		return page
	}
	base := (&url.URL{Scheme: "file", Path: filepath.ToSlash(dir) + "/"}).String()
	tag := `<base href="` + strings.ReplaceAll(base, `"`, "%22") + `">`
	if at := strings.Index(page, "<head>"); at >= 0 {
		return page[:at+len("<head>")] + "\n" + tag + page[at+len("<head>"):]
	}
	return tag + page
}

var remoteSource = regexp.MustCompile(`(?i)(<img\b[^>]*?\bsrc\s*=\s*)("(?:https?:)?//[^"]*"|'(?:https?:)?//[^']*')`)

const blockedPicture = `"data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHdpZHRoPSIzMjAiIGhlaWdodD0iNDgiPjxyZWN0IHg9IjIiIHk9IjIiIHdpZHRoPSIzMTYiIGhlaWdodD0iNDQiIHJ4PSI2IiBmaWxsPSJub25lIiBzdHJva2U9IiM4ODgiIHN0cm9rZS1kYXNoYXJyYXk9IjYgNSIvPjx0ZXh0IHg9IjE2MCIgeT0iMzAiIGZvbnQtZmFtaWx5PSJzYW5zLXNlcmlmIiBmb250LXNpemU9IjE0IiBmaWxsPSIjODg4IiB0ZXh0LWFuY2hvcj0ibWlkZGxlIj53ZWIgcGljdHVyZSBub3QgbG9hZGVkPC90ZXh0Pjwvc3ZnPg==" data-remote="blocked"`

func Offline(page string) string {
	return remoteSource.ReplaceAllString(page, "${1}"+blockedPicture)
}
