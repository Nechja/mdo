package markdown

import (
	"strconv"
	"strings"
)

type lineParts struct {
	quoteEnd  int
	depth     int
	markStart int
	indentW   int
	markEnd   int
	ordered   bool
	num       int
	taskStart int
	content   int
}

func (lp lineParts) hasMarker() bool { return lp.markEnd > lp.markStart }

func splitLine(line string) lineParts {
	var lp lineParts
	lp.taskStart = -1
	n := len(line)
	pos := 0
	for {
		_, nx, ok := quoteStep(line, pos)
		if !ok {
			break
		}
		pos = nx
		lp.depth++
	}
	lp.quoteEnd = pos
	i := pos
	for i < n && isBlank(line[i]) {
		if line[i] == '\t' {
			lp.indentW += 4 - lp.indentW%4
		} else {
			lp.indentW++
		}
		i++
	}
	lp.markStart, lp.markEnd, lp.content = i, i, i
	if i == n || isRule(line[i:]) {
		return lp
	}
	switch c := line[i]; {
	case c == '-' || c == '+' || c == '*':
		if i+1 < n && !isBlank(line[i+1]) {
			return lp
		}
		lp.markEnd = i + 1
	case isDigit(c):
		j := i
		for j < n && j-i < 9 && isDigit(line[j]) {
			j++
		}
		if j+1 >= n || line[j] != '.' && line[j] != ')' || !isBlank(line[j+1]) {
			return lp
		}
		lp.ordered = true
		lp.num, _ = strconv.Atoi(line[i:j])
		lp.markEnd = j + 1
	default:
		return lp
	}
	j := skipBlanks(line, lp.markEnd)
	lp.content = j
	if j > lp.markEnd && TaskBoxAt(line, j) {
		lp.taskStart = j
		lp.content = skipBlanks(line, j+3)
	}
	return lp
}

type Continuation struct {
	Prefix string

	Empty   bool
	Replace string
}

func ContinueList(line string, col int) Continuation {
	lp := splitLine(line)
	if !lp.hasMarker() && lp.depth == 0 {
		return Continuation{}
	}
	if strings.TrimSpace(line[lp.content:]) == "" {
		c := Continuation{Empty: true}
		switch {
		case lp.hasMarker() && lp.indentW > 0:
			c.Replace = line[:lp.quoteEnd] + outdent(line[lp.quoteEnd:lp.markStart]) + line[lp.markStart:]
		case lp.hasMarker():
			c.Replace = line[:lp.quoteEnd]
		default:
			q := strings.TrimRight(line[:lp.quoteEnd], " ")
			c.Replace = line[:strings.LastIndexByte(q, '>')]
		}
		return c
	}
	if col < lp.content {
		return Continuation{}
	}
	if !lp.hasMarker() {
		return Continuation{Prefix: line[:lp.quoteEnd]}
	}
	var sb strings.Builder
	sb.WriteString(line[:lp.markStart])
	if lp.ordered {
		sb.WriteString(strconv.Itoa(lp.num + 1))
		sb.WriteByte(line[lp.markEnd-1])
	} else {
		sb.WriteString(line[lp.markStart:lp.markEnd])
	}
	if lp.taskStart >= 0 {
		sb.WriteString(line[lp.markEnd:lp.taskStart])
		sb.WriteString("[ ]")
		sb.WriteString(line[lp.taskStart+3 : lp.content])
	} else {
		sb.WriteString(line[lp.markEnd:lp.content])
	}
	return Continuation{Prefix: sb.String()}
}

func outdent(ws string) string {
	if k := strings.IndexByte(ws, '\t'); k >= 0 {
		return ws[:k] + ws[k+1:]
	}
	n := len(ws)
	switch {
	case n%4 == 0:
		return ws[4:]
	case n%2 == 0:
		return ws[2:]
	case n%3 == 0:
		return ws[3:]
	}
	return ""
}

func RenumberList(src Source, at int) (Edit, bool) {
	n := src.Len()
	if at < 0 || at >= n {
		return Edit{}, false
	}
	lp := splitLine(src.Line(at))
	if !lp.ordered {
		return Edit{}, false
	}
	const (
		item = iota
		inside
		stop
	)
	classify := func(i int) int {
		line := src.Line(i)
		q := splitLine(line)
		switch {
		case strings.TrimSpace(line[q.quoteEnd:]) == "":
			return inside
		case q.depth != lp.depth:
			return stop
		case q.indentW > lp.indentW:
			return inside
		case q.ordered && q.indentW == lp.indentW:
			return item
		}
		return stop
	}
	first, last := at, at
	for i := at - 1; i >= 0; i-- {
		cl := classify(i)
		if cl == stop {
			break
		}
		if cl == item {
			first = i
		}
	}
	for i := at + 1; i < n; i++ {
		cl := classify(i)
		if cl == stop {
			break
		}
		if cl == item {
			last = i
		}
	}
	lines := make([]string, 0, last-first+1)
	num := splitLine(src.Line(first)).num
	changed := false
	for i := first; i <= last; i++ {
		line := src.Line(i)
		if classify(i) == item {
			q := splitLine(line)
			if q.num != num {
				line = line[:q.markStart] + strconv.Itoa(num) + line[q.markEnd-1:]
				changed = true
			}
			num++
		}
		lines = append(lines, line)
	}
	return Edit{First: first, Last: last, Lines: lines}, changed
}

func TaskBoxAt(line string, j int) bool {
	n := len(line)
	return j+3 <= n && line[j] == '[' && line[j+2] == ']' && TaskMark(line[j+1]) && (j+3 == n || isBlank(line[j+3]))
}

func TaskMark(c byte) bool { return c == ' ' || c > ' ' && c < 0x7f && c != '[' && c != ']' }

func TaskDone(c byte) bool { return c == 'x' || c == 'X' || c == '>' || c == '-' }

func ToggledTaskMark(c byte) byte {
	if c == 'x' || c == 'X' {
		return ' '
	}
	return 'x'
}

func TaskBox(line string) (int, bool) {
	lp := splitLine(line)
	return lp.taskStart, lp.taskStart >= 0
}

func OpenTask(line string) bool {
	lp := splitLine(line)
	return lp.taskStart >= 0 && !TaskDone(line[lp.taskStart+1])
}

func ToggleTask(line string) string {
	lp := splitLine(line)
	switch {
	case lp.taskStart >= 0:
		return line[:lp.taskStart+1] + string(ToggledTaskMark(line[lp.taskStart+1])) + line[lp.taskStart+2:]
	case lp.hasMarker():
		return line[:lp.markEnd] + " [ ] " + line[lp.content:]
	}
	return line[:lp.markStart] + "- [ ] " + line[lp.markStart:]
}

func atxSplit(rest string) (level int, body string) {
	i := 0
	for i < len(rest) && i < 3 && rest[i] == ' ' {
		i++
	}
	h := i
	for h < len(rest) && rest[h] == '#' {
		h++
	}
	level = h - i
	if level == 0 || level > 6 || h < len(rest) && !isBlank(rest[h]) {
		return 0, rest
	}
	return level, rest[skipBlanks(rest, h):]
}

func LineHeadingLevel(line string) int {
	level, _ := atxSplit(line[splitLine(line).quoteEnd:])
	return level
}

func SetHeading(line string, level int) string {
	level = max(0, min(level, 6))
	q := splitLine(line).quoteEnd
	_, body := atxSplit(line[q:])
	if level == 0 {
		return line[:q] + body
	}
	return line[:q] + strings.Repeat("#", level) + " " + body
}

func ToggleHeading(line string, level int) string {
	if LineHeadingLevel(line) == level {
		level = 0
	}
	return SetHeading(line, level)
}

func ToggleQuote(lines []string) []string {
	all, any := true, false
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		any = true
		if _, _, ok := quoteStep(l, 0); !ok {
			all = false
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		_, nx, ok := quoteStep(l, 0)
		switch {
		case all && any:
			if ok {
				l = l[nx:]
			}
		case l == "":
			l = ">"
		default:
			l = "> " + l
		}
		out[i] = l
	}
	return out
}

type ListKind uint8

const (
	ListBullet ListKind = iota
	ListOrdered
	ListTask
)

func (lp lineParts) is(kind ListKind) bool {
	switch kind {
	case ListOrdered:
		return lp.ordered
	case ListTask:
		return lp.taskStart >= 0
	}
	return lp.hasMarker() && !lp.ordered && lp.taskStart < 0
}

func ToggleList(lines []string, kind ListKind) []string {
	all, any := true, false
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		any = true
		if !splitLine(l).is(kind) {
			all = false
		}
	}
	out := make([]string, len(lines))
	num := 1
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			out[i] = l
			continue
		}
		lp := splitLine(l)
		prefix, body := l[:lp.markStart], l[lp.content:]
		if all && any {
			out[i] = prefix + body
			continue
		}
		bullet := "-"
		if lp.hasMarker() && !lp.ordered {
			bullet = l[lp.markStart:lp.markEnd]
		}
		switch kind {
		case ListOrdered:
			out[i] = prefix + strconv.Itoa(num) + ". " + body
			num++
		case ListTask:
			box := "[ ]"
			if lp.taskStart >= 0 {
				box = l[lp.taskStart : lp.taskStart+3]
			}
			out[i] = prefix + bullet + " " + box + " " + body
		default:
			out[i] = prefix + bullet + " " + body
		}
	}
	return out
}
