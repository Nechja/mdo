package gitstate

import "strings"

type Conflict struct {
	Start     int
	Base      int
	Separator int
	End       int
	Current   string
	Incoming  string
}

type Resolution int

const (
	AcceptCurrent Resolution = iota
	AcceptIncoming
	AcceptBoth
	AcceptNone
)

func marker(line, prefix string) (label string, ok bool) {
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	rest := line[len(prefix):]
	if rest == "" {
		return "", true
	}
	if rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

func FindConflicts(lines []string) []Conflict {
	var out []Conflict
	open := false
	var c Conflict
	for i, l := range lines {
		l = strings.TrimSuffix(l, "\r")
		if label, ok := marker(l, "<<<<<<<"); ok {
			c, open = Conflict{Start: i, Base: -1, Separator: -1, Current: label}, true
			continue
		}
		if !open {
			continue
		}
		if _, ok := marker(l, "|||||||"); ok && c.Separator < 0 && c.Base < 0 {
			c.Base = i
			continue
		}
		if l == "=======" && c.Separator < 0 {
			c.Separator = i
			continue
		}
		if label, ok := marker(l, ">>>>>>>"); ok && c.Separator >= 0 {
			c.End, c.Incoming = i, label
			out = append(out, c)
			open = false
		}
	}
	return out
}

func (c Conflict) CurrentLines(lines []string) []string {
	end := c.Separator
	if c.Base >= 0 {
		end = c.Base
	}
	return lines[c.Start+1 : end]
}

func (c Conflict) IncomingLines(lines []string) []string {
	return lines[c.Separator+1 : c.End]
}

func (c Conflict) Resolve(lines []string, r Resolution) []string {
	switch r {
	case AcceptCurrent:
		return append([]string(nil), c.CurrentLines(lines)...)
	case AcceptIncoming:
		return append([]string(nil), c.IncomingLines(lines)...)
	case AcceptBoth:
		return append(append([]string(nil), c.CurrentLines(lines)...), c.IncomingLines(lines)...)
	}
	return nil
}

func ConflictAt(conflicts []Conflict, line int) (Conflict, bool) {
	for _, c := range conflicts {
		if line >= c.Start && line <= c.End {
			return c, true
		}
	}
	return Conflict{}, false
}

func ResolveAll(lines []string, conflicts []Conflict, r Resolution) []string {
	var out []string
	pos := 0
	for _, c := range conflicts {
		if c.Start < pos || c.End >= len(lines) {
			continue
		}
		out = append(out, lines[pos:c.Start]...)
		out = append(out, c.Resolve(lines, r)...)
		pos = c.End + 1
	}
	return append(out, lines[pos:]...)
}
