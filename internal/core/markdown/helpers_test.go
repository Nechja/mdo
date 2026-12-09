package markdown

import (
	"fmt"
	"strings"
)

func flagString(f Flags) string {
	var sb strings.Builder
	for i, c := range "BISHLQDTC" {
		if f&(1<<i) != 0 {
			sb.WriteRune(c)
		}
	}
	if l := f.HeadingLevel(); l > 0 {
		fmt.Fprintf(&sb, "h%d", l)
	}
	return sb.String()
}

func dump(line string, spans []Span) string {
	var parts []string
	for _, s := range spans {
		p := fmt.Sprintf("%s%q", s.Kind, line[s.Start:s.End])
		if s.Flags != 0 {
			p += "/" + flagString(s.Flags)
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " ")
}

func tokenizeDoc(lines []string) (spans [][]Span, states []State, infos []Info) {
	var st State
	for i, l := range lines {
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		sp, out, info := TokenizeLine(l, next, st)
		spans = append(spans, sp)
		states = append(states, out)
		infos = append(infos, info)
		st = out
	}
	return
}

func dumpDoc(doc string) string {
	lines := strings.Split(doc, "\n")
	spans, _, _ := tokenizeDoc(lines)
	var sb strings.Builder
	for i, l := range lines {
		sb.WriteString(dump(l, spans[i]))
		sb.WriteByte('\n')
	}
	return sb.String()
}
