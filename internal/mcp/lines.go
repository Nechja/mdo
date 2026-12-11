package mcp

import (
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/mdlink"
)

const byteOrderMark = "\ufeff"

type noteLines struct {
	bom   string
	eol   string
	lines []string
	ends  []string
}

func splitNote(text []byte) *noteLines {
	s := string(text)
	n := &noteLines{eol: "\n"}
	if rest, ok := strings.CutPrefix(s, byteOrderMark); ok {
		n.bom, s = byteOrderMark, rest
	}
	if i := strings.IndexByte(s, '\n'); i > 0 && s[i-1] == '\r' {
		n.eol = "\r\n"
	}
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			n.lines, n.ends = append(n.lines, s), append(n.ends, "")
			break
		}
		line, end := s[:i], "\n"
		if strings.HasSuffix(line, "\r") {
			line, end = line[:len(line)-1], "\r\n"
		}
		n.lines, n.ends = append(n.lines, line), append(n.ends, end)
		s = s[i+1:]
	}
	return n
}

func (n *noteLines) bytes() []byte {
	var b strings.Builder
	b.WriteString(n.bom)
	for i, line := range n.lines {
		b.WriteString(line)
		b.WriteString(n.ends[i])
	}
	return []byte(b.String())
}

func (n *noteLines) insert(at int, lines []string) {
	if at > 0 && n.ends[at-1] == "" {
		n.ends[at-1] = n.eol
	}
	ends := make([]string, len(lines))
	for i := range ends {
		ends[i] = n.eol
	}
	n.lines = append(n.lines[:at], append(lines, n.lines[at:]...)...)
	n.ends = append(n.ends[:at], append(ends, n.ends[at:]...)...)
}

func inputLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	return strings.Split(text, "\n")
}

func matchingHeadings(headings []mdlink.Heading, want string) []mdlink.Heading {
	want = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(want), "#"))
	if trimmed := strings.TrimRight(want, "#"); trimmed != want && (trimmed == "" || strings.HasSuffix(trimmed, " ")) {
		want = strings.TrimSpace(trimmed)
	}
	var byText, bySlug []mdlink.Heading
	slug := mdlink.Slug(want)
	for _, h := range headings {
		switch {
		case strings.EqualFold(strings.TrimSpace(h.Text), want):
			byText = append(byText, h)
		case h.Slug == slug || strings.EqualFold(h.Slug, want):
			bySlug = append(bySlug, h)
		}
	}
	if len(byText) > 0 {
		return byText
	}
	return bySlug
}

func sectionEnd(headings []mdlink.Heading, h mdlink.Heading, lines int) int {
	for _, o := range headings {
		if o.Line > h.Line && o.Level <= h.Level {
			return o.Line
		}
	}
	return lines
}

func (n *noteLines) sectionEnd(heading string) (int, error) {
	if strings.TrimSpace(heading) == "" {
		return len(n.lines), nil
	}
	headings := mdlink.Parse(strings.Join(n.lines, "\n")).Headings
	found := matchingHeadings(headings, heading)
	switch {
	case len(found) == 0:
		return 0, refuse("There is no heading %q in this note.", strings.TrimSpace(heading))
	case len(found) > 1:
		return 0, refuse("The heading %q appears more than once; it is not clear which section to use.", strings.TrimSpace(heading))
	}
	h := found[0]
	end := sectionEnd(headings, h, len(n.lines))
	for end > h.Line+1 && strings.TrimSpace(n.lines[end-1]) == "" {
		end--
	}
	return end, nil
}

type task struct {
	box  int
	done bool
	text string
}

func parseTask(line string) (task, bool) {
	box, ok := markdown.TaskBox(line)
	if !ok {
		return task{}, false
	}
	return task{box: box, done: markdown.TaskDone(line[box+1]), text: strings.TrimSpace(line[box+3:])}, true
}

func (t task) checked(line string, done bool) string {
	mark := " "
	if done {
		mark = "x"
	}
	return line[:t.box+1] + mark + line[t.box+2:]
}
