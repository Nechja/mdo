package layout

import (
	"strings"

	"github.com/rivo/uniseg"
)

type Grapheme struct {
	Text  string
	Width int
}

func Width(s string) int { return uniseg.StringWidth(s) }

func Graphemes(s string) []Grapheme {
	var out []Grapheme
	state := -1
	for s != "" {
		var cluster string
		var w int
		cluster, s, w, state = uniseg.FirstGraphemeClusterInString(s, state)
		if cluster == "\t" {
			cluster, w = " ", 1
		}
		if w > 2 {
			w = 2
		}
		out = append(out, Grapheme{Text: cluster, Width: w})
	}
	return out
}

func clean(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\t", " ")
	var b strings.Builder
	for _, r := range s {
		if r < 0x20 && r != '\n' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func WrapLabel(label string, limit int) []string {
	if limit < 4 {
		limit = 4
	}
	var out []string
	for _, para := range strings.Split(clean(label), "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			if len(out) > 0 || para != "" {
				out = append(out, "")
			}
			continue
		}
		line := ""
		for _, word := range words {
			for Width(word) > limit {
				head, tail := splitAt(word, limit)
				if line != "" {
					out = append(out, line)
					line = ""
				}
				out = append(out, head)
				word = tail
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

func splitAt(word string, limit int) (string, string) {
	w := 0
	for i, g := range Graphemes(word) {
		if w+g.Width > limit {
			n := 0
			for _, h := range Graphemes(word)[:i] {
				n += len(h.Text)
			}
			return word[:n], word[n:]
		}
		w += g.Width
	}
	return word, ""
}

func widest(lines []string) int {
	w := 0
	for _, l := range lines {
		w = max(w, Width(l))
	}
	return w
}
