package export

import (
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/plugin"
)

const (
	maxEmbedDepth  = 8
	compileTitle   = "Compile Folder"
	compileCommand = "export.compile"
)

type source struct {
	name      string
	path      string
	dir       string
	lines     []string
	title     string
	folder    string
	expanded  bool
	members   map[string]bool
	toc       bool
	titlePage bool
	author    string
	subtitle  string
	date      string
	titles    map[string]string
	lang      string
}

func (p *Plugin) documentSource(doc plugin.Document) source {
	buf := doc.Buffer()
	lines := make([]string, buf.LineCount())
	for i := range lines {
		lines[i] = buf.Line(i)
	}
	src := source{name: strings.TrimSuffix(doc.Name(), filepath.Ext(doc.Name())), path: doc.Path(), lines: lines}
	src.dir = filepath.ToSlash(p.h.VaultRoot())
	if src.path != "" {
		src.dir = path.Dir(filepath.ToSlash(src.path))
	}
	return src
}

func embedTarget(line string) (target, heading string, ok bool) {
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
	if target == "" || strings.Contains(heading, "^") || isPictureFile(target) {
		return "", "", false
	}
	return target, heading, true
}

var inlineDestination = regexp.MustCompile(`\]\((<[^>\n]*>|[^)\s]+)`)

type expansion struct {
	p        *Plugin
	base     string
	chain    map[string]bool
	breaks   bool
	chapters int
	notes    []string
}

func (p *Plugin) expansion(from, base string) *expansion {
	e := &expansion{p: p, base: base, chain: map[string]bool{}}
	if from != "" {
		e.chain[filepath.ToSlash(filepath.Clean(from))] = true
	}
	return e
}

func (p *Plugin) expandEmbeds(from, base string, lines []string) []string {
	e := p.expansion(from, base)
	e.breaks = true
	return e.expand(from, "", lines, 0)
}

func (e *expansion) expand(from, self string, lines []string, depth int) []string {
	prefix := "."
	if from != "" {
		if rel, err := filepath.Rel(e.base, path.Dir(filepath.ToSlash(from))); err == nil {
			prefix = filepath.ToSlash(rel)
		}
	}
	out := make([]string, 0, len(lines))
	level := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if n := atxLevel(line); n > 0 {
			level = n
		}
		if f, ok := openFence(line); ok {
			end, _ := fenceEnd(lines, i, f)
			end = min(end, len(lines)-1)
			out = append(out, lines[i:end+1]...)
			i = end
			continue
		}
		note, key, body, ok := e.embedded(from, line, depth)
		if !ok {
			out = append(out, rebaseDestinations(line, prefix))
			continue
		}
		whole := key == note
		if whole && depth == 0 && e.breaks && e.chapters > 0 {
			out = append(out, "", pageBreak)
		}
		if whole && depth == 0 {
			e.chapters++
		}
		if whole {
			e.notes = append(e.notes, note)
		}
		e.chain[key] = true
		out = append(out, "", sourceLine(note), "")
		out = append(out, demoteUnder(level, e.expand(note, note, body, depth+1))...)
		out = append(out, "", sourceLine(self), "")
		delete(e.chain, key)
	}
	return out
}

func atxLevel(line string) int {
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

func demoteUnder(level int, lines []string) []string {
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
		if f, ok := openFence(lines[i]); ok {
			i, _ = fenceEnd(lines, i, f)
			continue
		}
		if n := atxLevel(lines[i]); n > 0 {
			visit(i, n)
		}
	}
}

func rebaseDestinations(line, prefix string) string {
	if prefix == "." || !strings.Contains(line, "](") {
		return line
	}
	return inlineDestination.ReplaceAllStringFunc(line, func(match string) string {
		dest := match[2:]
		angled := strings.HasPrefix(dest, "<")
		inner := strings.TrimSuffix(strings.TrimPrefix(dest, "<"), ">")
		if inner == "" || urlScheme(inner) != "" || strings.HasPrefix(inner, "#") || strings.HasPrefix(inner, "/") {
			return match
		}
		joined := path.Join(prefix, inner)
		if angled || strings.Contains(joined, " ") {
			return "](<" + joined + ">"
		}
		return "](" + joined
	})
}

func (e *expansion) embedded(from, line string, depth int) (note, key string, body []string, ok bool) {
	target, heading, ok := embedTarget(line)
	v := e.p.h.Vault()
	if !ok || depth >= maxEmbedDepth || v == nil {
		return "", "", nil, false
	}
	found := v.ResolveLink(from, mdlink.Link{Kind: mdlink.Wiki, Target: target, Heading: heading})
	if !found.Resolved || found.Path == "" || !vault.IsNote(found.Path) || found.AnchorMissing {
		return "", "", nil, false
	}
	note = found.Path
	if !path.IsAbs(filepath.ToSlash(note)) {
		note = filepath.Join(e.p.h.VaultRoot(), note)
	}
	note = filepath.ToSlash(filepath.Clean(note))
	key = note
	if heading != "" {
		key += "#" + heading
	}
	if e.chain[key] || e.chain[note] {
		return "", "", nil, false
	}
	var err error
	if heading == "" {
		body, err = e.p.noteBody(note)
	} else {
		body, err = e.p.noteSection(note, found.Line)
	}
	return note, key, body, err == nil
}

func (p *Plugin) noteSection(file string, line int) ([]string, error) {
	text, err := p.noteText(file)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	headings := mdlink.Parse(text).Headings
	level, end := 0, len(lines)
	for _, h := range headings {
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
		if (i < line || i >= end) && notePattern.MatchString(l) {
			section = append(section, "", l)
		}
	}
	return section, nil
}

func (p *Plugin) noteText(file string) (string, error) {
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\ufeff"), nil
}

func (p *Plugin) noteBody(file string) ([]string, error) {
	text, err := p.noteText(file)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	if fm, ok := mdlink.ParseFrontMatter(text); ok && fm.Present {
		lines = lines[min(len(lines), fm.EndLine+1):]
	}
	return lines, nil
}
