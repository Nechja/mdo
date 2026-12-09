package export

import (
	"strings"

	"mdoffice/internal/core/texmath"
)

func isMathBlank(c byte) bool { return c == ' ' || c == '\t' || c == '\n' }

func (b *spanBuilder) lineEnd(s string, i int) int {
	if i >= b.nextLine {
		b.nextLine = len(s) + 1
		if n := strings.IndexByte(s[i:], '\n'); n >= 0 {
			b.nextLine = i + n + 1
		}
	}
	return b.nextLine - 1
}

func (p *parser) math(s string, i int, b *spanBuilder) int {
	end := b.lineEnd(s, i)
	line := s[i:end]
	if strings.HasPrefix(line, "$$") {
		if i < b.noDisplayBefore {
			return 0
		}
		k := strings.Index(line[2:], "$$")
		if k < 0 {
			b.noDisplayBefore = end
			return 0
		}
		if strings.TrimSpace(line[2:2+k]) == "" {
			return 0
		}
		b.add(span{kind: spanMath, text: line[2 : 2+k], display: true})
		return k + 4
	}
	if i < b.noInlineBefore || len(line) < 2 || isMathBlank(line[1]) {
		return 0
	}
	for k := 1; k < len(line); k++ {
		switch line[k] {
		case '\\':
			k++
		case '$':
			if !isMathBlank(line[k-1]) && (k+1 >= len(line) || line[k+1] < '0' || line[k+1] > '9') {
				b.add(span{kind: spanMath, text: line[1:k]})
				return k + 1
			}
		}
	}
	b.noInlineBefore = end
	return 0
}

func mathOpening(line string) bool {
	indent := indentUpTo(line, 4)
	return indent <= 3 && strings.HasPrefix(line[indent:], "$$") && !strings.Contains(line[indent+2:], "$$")
}

func (p *parser) mathBlock(lines []string, i int) ([]node, int, bool) {
	if !mathOpening(lines[i]) {
		return nil, i, false
	}
	for j := i + 1; j < len(lines); j++ {
		k := strings.Index(lines[j], "$$")
		if k < 0 {
			continue
		}
		var source []string
		if first := strings.TrimSpace(strings.TrimSpace(lines[i])[2:]); first != "" {
			source = append(source, first)
		}
		source = append(source, lines[i+1:j]...)
		if last := strings.TrimSpace(lines[j][:k]); last != "" {
			source = append(source, last)
		}
		out := []node{{kind: nodeMath, code: source}}
		if after := strings.TrimSpace(lines[j][k+2:]); after != "" {
			out = append(out, node{kind: nodeParagraph, text: p.inline(after)})
		}
		return out, j + 1, true
	}
	return nil, i, false
}

func mathSource(s span) string {
	if s.display {
		return "$$" + s.text + "$$"
	}
	return "$" + s.text + "$"
}

func (w *htmlWriter) mathBlock(n node) {
	w.b.WriteString(texmath.MathML(strings.Join(n.code, "\n"), true))
	w.b.WriteByte('\n')
}

func (w *textWriter) mathBlock(n node, first, rest string) {
	w.lines = append(w.lines, strings.TrimRight(first+"$$", " "))
	for _, line := range n.code {
		w.lines = append(w.lines, strings.TrimRight(rest+line, " "))
	}
	w.lines = append(w.lines, strings.TrimRight(rest+"$$", " "))
}
