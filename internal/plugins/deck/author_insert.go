package deck

import (
	"slices"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

type placement struct {
	body      []string
	marks     []snippetMark
	textFirst int
	textLines int
}

func fenceLine(line string) bool {
	t := strings.TrimLeft(line, " \t")
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}

func fencedLines(body []string) []bool {
	out := make([]bool, len(body))
	open := false
	for i, l := range body {
		if fenceLine(l) {
			out[i] = true
			open = !open
			continue
		}
		out[i] = open
	}
	return out
}

func directiveKeys(key string) []string {
	spot := strings.HasPrefix(key, "_")
	bare := strings.TrimPrefix(key, "_")
	var names []string
	switch bare {
	case "layout":
		return []string{"layout", "_layout"}
	case "bg", "background", "backgroundcolor", "background-color":
		names = []string{"bg", "background", "backgroundcolor", "background-color"}
	case "band", "bands", "stripe", "stripes":
		names = []string{"band", "bands", "stripe", "stripes"}
	case "color", "colour", "ink":
		names = []string{"color", "colour", "ink"}
	default:
		names = []string{bare}
	}
	if spot {
		for i, n := range names {
			names[i] = "_" + n
		}
	}
	return names
}

func leadingDirectives(body []string) int {
	i := 0
	for i < len(body) {
		parts, ok := singleLineDirective(body[i])
		if !ok || !parts.hasValue || !soleDirective(body[i], parts) {
			break
		}
		i++
	}
	return i
}

func withDirective(body []string, directive string) ([]string, int) {
	key, value, _ := strings.Cut(directive, ":")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	keys := directiveKeys(key)
	fenced := fencedLines(body)
	for i, line := range body {
		if fenced[i] {
			continue
		}
		parts, ok := singleLineDirective(line)
		if ok && parts.hasValue && slices.Contains(keys, parts.key) {
			out := slices.Clone(body)
			out[i] = line[:parts.keyStart] + key + line[parts.keyEnd:parts.valueStart] + value + line[parts.valueEnd:]
			return out, -1
		}
	}
	at := leadingDirectives(body)
	out := slices.Insert(slices.Clone(body), at, directiveOpen+" "+key+": "+value+" "+directiveClose)
	return out, at
}

func blockEnd(body []string, from int) int {
	fenced := fencedLines(body)
	i := from
	for i < len(body) && (!blank(body[i]) || fenced[i]) {
		i++
	}
	return i
}

func leadLine(body []string) int {
	i := leadingDirectives(body)
	for i < len(body) && blank(body[i]) {
		i++
	}
	return i
}

func placeElement(body []string, cursor int, followed bool, directives []string, text string, lead bool) placement {
	out := slices.Clone(body)
	if cursor < 0 || cursor > len(out) {
		cursor = len(out)
	}
	for _, dir := range directives {
		var at int
		out, at = withDirective(out, dir)
		if at >= 0 && cursor >= at {
			cursor++
		}
	}
	pl := placement{body: out}
	if text == "" {
		return pl
	}
	lines, marks := expandSnippet(text)
	var at int
	switch {
	case lead:
		at = leadLine(out)
	case cursor < len(out) && blank(out[cursor]) && !fencedLines(out)[cursor]:
		at = cursor
	default:
		at = blockEnd(out, cursor)
	}
	var block []string
	if at > 0 && !blank(out[at-1]) {
		block = append(block, "")
	}
	first := len(block)
	block = append(block, lines...)
	if at < len(out) && !blank(out[at]) || at == len(out) && followed {
		block = append(block, "")
	}
	pl.body = slices.Insert(out, at, block...)
	pl.textFirst = at + first
	pl.textLines = len(lines)
	pl.marks = marks
	return pl
}

func commonLines(a, b []string) (prefix, suffix int) {
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	return prefix, suffix
}

func (a *author) applyPlacement(d plugin.Document, sp markdown.Slide, old []string, pl placement) bool {
	p := a.p
	first := sp.First
	if len(old) == 0 {
		if first == 0 || first > d.Buffer().LineCount() {
			return false
		}
		anchor := d.Buffer().Line(first - 1)
		if err := d.ReplaceLines(first-1, first-1, append([]string{anchor}, pl.body...)); err != nil {
			p.report("Deck", err)
			return false
		}
	} else {
		pre, suf := commonLines(old, pl.body)
		if pre+suf >= len(old) {
			if pre > 0 {
				pre--
			} else {
				suf--
			}
		}
		if err := d.ReplaceLines(first+pre, first+len(old)-1-suf, pl.body[pre:len(pl.body)-suf]); err != nil {
			p.report("Deck", err)
			return false
		}
	}
	p.h.FocusEditor()
	if pl.textLines == 0 {
		return true
	}
	a.snip.begin(d, first+pl.textFirst, pl.body[pl.textFirst:pl.textFirst+pl.textLines], pl.marks)
	return true
}
