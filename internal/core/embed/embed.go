package embed

import (
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"mdoffice/internal/core/fence"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/safeurl"
	"mdoffice/internal/core/vault"
)

const MaxDepth = 8

type Embed struct {
	Note  string
	Self  string
	Whole bool
	Depth int
}

type Expander struct {
	Base    string
	Vault   *vault.Vault
	Root    string
	Read    func(note string) (string, error)
	Enter   func(at Embed) []string
	Leave   func(at Embed) []string
	Chain   map[string]bool
	Flatten bool
}

var (
	inlineDestination = regexp.MustCompile(`\]\((<[^>\n]*>|[^)\s]+)`)
	footnoteLine      = regexp.MustCompile(`^\[\^([^\]\s]+)\]:[ \t]*(.*)$`)
)

func Contains(lines []string) bool {
	for _, line := range lines {
		if _, _, ok := Target(line); ok {
			return true
		}
	}
	return false
}

func Target(line string) (target, heading string, ok bool) {
	if indentOf(line) > 3 {
		return "", "", false
	}
	body, ok := strings.CutPrefix(strings.TrimSpace(line), "![[")
	if !ok {
		return "", "", false
	}
	body, ok = strings.CutSuffix(body, "]]")
	if !ok || strings.Contains(body, "]]") || strings.Contains(body, "[[") {
		return "", "", false
	}
	target, _, _ = strings.Cut(body, "|")
	target, heading, _ = strings.Cut(target, "#")
	target, heading = strings.TrimSpace(target), strings.TrimSpace(heading)
	if target == "" || strings.Contains(heading, "^") || isPicture(target) {
		return "", "", false
	}
	return target, heading, true
}

func isPicture(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	}
	return false
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

func (e *Expander) Expand(from, self string, lines []string, depth int) []string {
	if e.Chain == nil {
		e.Chain = map[string]bool{}
	}
	if depth == 0 && from != "" {
		e.Chain[filepath.ToSlash(filepath.Clean(from))] = true
	}
	prefix := "."
	if from != "" {
		if rel, err := filepath.Rel(e.Base, path.Dir(filepath.ToSlash(from))); err == nil {
			prefix = filepath.ToSlash(rel)
		}
	}
	out := make([]string, 0, len(lines))
	level := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if n := HeadingLevel(line); n > 0 {
			level = n
		}
		if f, ok := fence.Parse(line); ok {
			end := min(fenceEnd(lines, i, f), len(lines)-1)
			out = append(out, lines[i:end+1]...)
			i = end
			continue
		}
		note, key, body, ok := e.embedded(from, line, depth)
		if !ok {
			out = append(out, RebaseDestinations(line, prefix))
			continue
		}
		at := Embed{Note: note, Self: self, Whole: key == note, Depth: depth}
		if e.Enter != nil {
			out = append(out, e.Enter(at)...)
		}
		e.Chain[key] = true
		inner := e.Expand(note, note, body, depth+1)
		if e.Flatten {
			inner = flattened(inner)
		}
		out = append(out, DemoteUnder(level, inner)...)
		if e.Leave != nil {
			out = append(out, e.Leave(at)...)
		}
		delete(e.Chain, key)
	}
	return out
}

func flattened(lines []string) []string {
	out := make([]string, 0, len(lines))
	for i := 0; i < len(lines); i++ {
		if f, ok := fence.Parse(lines[i]); ok {
			end := min(fenceEnd(lines, i, f), len(lines)-1)
			out = append(out, lines[i:end+1]...)
			i = end
			continue
		}
		if thematicBreak(lines[i]) {
			out = append(out, "* * *")
			continue
		}
		out = append(out, lines[i])
	}
	return out
}

func thematicBreak(line string) bool {
	t := strings.TrimSpace(line)
	if indentOf(line) > 3 || len(t) < 3 || t[0] != '-' {
		return false
	}
	return strings.Trim(t, "- \t") == ""
}

func fenceEnd(lines []string, start int, f fence.Fence) int {
	for j := start + 1; j < len(lines); j++ {
		if f.ClosedBy(lines[j]) {
			return j
		}
	}
	return len(lines)
}

func HeadingLevel(line string) int {
	if indentOf(line) > 3 {
		return 0
	}
	trimmed := strings.TrimLeft(line, " ")
	n := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
	if n < 1 || n > 6 || len(trimmed) > n && trimmed[n] != ' ' && trimmed[n] != '\t' {
		return 0
	}
	return n
}

func DemoteUnder(level int, lines []string) []string {
	top := 0
	eachHeading(lines, func(_, n int) {
		if top == 0 || n < top {
			top = n
		}
	})
	shift := level + 1 - top
	if top == 0 || shift <= 0 {
		return lines
	}
	eachHeading(lines, func(i, n int) {
		trimmed := strings.TrimLeft(lines[i], " ")
		lines[i] = strings.Repeat("#", min(6, n+shift)) + trimmed[n:]
	})
	return lines
}

func eachHeading(lines []string, visit func(i, level int)) {
	for i := 0; i < len(lines); i++ {
		if f, ok := fence.Parse(lines[i]); ok {
			i = fenceEnd(lines, i, f)
			continue
		}
		if n := HeadingLevel(lines[i]); n > 0 {
			visit(i, n)
		}
	}
}

func RebaseDestinations(line, prefix string) string {
	if prefix == "." || !strings.Contains(line, "](") {
		return line
	}
	return inlineDestination.ReplaceAllStringFunc(line, func(match string) string {
		dest := match[2:]
		angled := strings.HasPrefix(dest, "<")
		inner := strings.TrimSuffix(strings.TrimPrefix(dest, "<"), ">")
		if inner == "" || safeurl.Scheme(inner) != "" || strings.HasPrefix(inner, "#") || strings.HasPrefix(inner, "/") {
			return match
		}
		joined := path.Join(prefix, inner)
		if angled || strings.Contains(joined, " ") {
			return "](<" + joined + ">"
		}
		return "](" + joined
	})
}

func (e *Expander) embedded(from, line string, depth int) (note, key string, body []string, ok bool) {
	target, heading, ok := Target(line)
	if !ok || depth >= MaxDepth || e.Vault == nil || e.Read == nil {
		return "", "", nil, false
	}
	found := e.Vault.ResolveLink(from, mdlink.Link{Kind: mdlink.Wiki, Target: target, Heading: heading})
	if !found.Resolved || found.Path == "" || !vault.IsNote(found.Path) || found.AnchorMissing {
		return "", "", nil, false
	}
	note = found.Path
	if !path.IsAbs(filepath.ToSlash(note)) {
		note = filepath.Join(e.Root, note)
	}
	note = filepath.ToSlash(filepath.Clean(note))
	key = note
	if heading != "" {
		key += "#" + heading
	}
	if e.Chain[key] || e.Chain[note] {
		return "", "", nil, false
	}
	text, err := e.Read(note)
	if err != nil {
		return "", "", nil, false
	}
	if heading == "" {
		return note, key, Body(text), true
	}
	body, err = Section(text, found.Line)
	return note, key, body, err == nil
}

func Body(text string) []string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if fm, ok := mdlink.ParseFrontMatter(text); ok && fm.Present {
		lines = lines[min(len(lines), fm.EndLine+1):]
	}
	return lines
}

func Section(text string, line int) ([]string, error) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	level, end := 0, len(lines)
	for _, h := range mdlink.Parse(text).Headings {
		switch {
		case h.Line == line:
			level = h.Level
		case level > 0 && h.Line > line && h.Level <= level:
			end = h.Line
		}
		if end < len(lines) {
			break
		}
	}
	if level == 0 || line >= len(lines) {
		return nil, fs.ErrNotExist
	}
	section := append([]string(nil), lines[line:end]...)
	for i, l := range lines {
		if (i < line || i >= end) && footnoteLine.MatchString(l) {
			section = append(section, "", l)
		}
	}
	return section, nil
}
