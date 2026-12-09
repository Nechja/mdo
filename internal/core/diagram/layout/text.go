package layout

import (
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"

	"github.com/clipperhouse/displaywidth"
)

type Grapheme struct {
	Text  string
	Width int
}

func Width(s string) int {
	w := 0
	for _, g := range Graphemes(s) {
		w += g.Width
	}
	return w
}

func Graphemes(s string) []Grapheme {
	var out []Grapheme
	buffer.EachCluster(s, func(start, end, w int) bool {
		cluster := s[start:end]
		if cluster != "\t" && !pictographic(cluster) {
			cluster = strings.Map(func(r rune) rune {
				if invisible(r) {
					return -1
				}
				return r
			}, cluster)
			if cluster == "" {
				return true
			}
			w = displaywidth.String(cluster)
		}
		switch {
		case cluster == "\t":
			cluster, w = " ", 1
		case !buffer.Renderable(cluster):
			cluster, w = "\uFFFD", 1
		}
		out = append(out, Grapheme{Text: cluster, Width: min(w, 2)})
		return true
	})
	return out
}

func invisible(r rune) bool {
	return unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Variation_Selector, r)
}

func pictographic(cluster string) bool {
	for _, r := range cluster {
		if r >= 0x2190 && !invisible(r) {
			return true
		}
	}
	return false
}

func clean(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", " ")
	parts := strings.Split(s, "\n")
	for i, part := range parts {
		var b strings.Builder
		for _, g := range Graphemes(part) {
			b.WriteString(g.Text)
		}
		parts[i] = b.String()
	}
	return strings.Join(parts, "\n")
}

const maxLabelWidth = 400

func WrapLabel(label string, limit int) []string {
	if limit < 4 {
		limit = 4
	}
	var out []string
	for _, para := range strings.Split(truncate(clean(label), maxLabelWidth), "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			if len(out) > 0 || para != "" {
				out = append(out, "")
			}
			continue
		}
		line := ""
		for _, word := range words {
			if Width(word) > limit {
				pieces := splitWord(word, limit)
				if line != "" {
					out = append(out, line)
					line = ""
				}
				out = append(out, pieces[:len(pieces)-1]...)
				word = pieces[len(pieces)-1]
			}
			switch {
			case line == "":
				line = word
			case Width(line)+1+Width(word) <= limit:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

func splitWord(word string, limit int) []string {
	var out []string
	start, w := 0, 0
	at := 0
	for _, g := range Graphemes(word) {
		if w+g.Width > limit && at > start {
			out = append(out, word[start:at])
			start, w = at, 0
		}
		w += g.Width
		at += len(g.Text)
	}
	return append(out, word[start:])
}

func widest(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, Width(l))
	}
	return w
}
