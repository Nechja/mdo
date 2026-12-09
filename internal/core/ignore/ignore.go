package ignore

import (
	"path"
	"strings"
)

type rule struct {
	negate   bool
	dirOnly  bool
	segments []string
}

type file struct {
	base  string
	rules []rule
}

type Matcher struct {
	files []file
}

func New() *Matcher { return &Matcher{} }

func Globs(globs []string) *Matcher {
	m := New()
	m.AddGlobs("", globs)
	return m
}

func (m *Matcher) Add(base, content string) {
	var rules []rule
	for _, line := range strings.Split(content, "\n") {
		if r, ok := parseLine(line); ok {
			rules = append(rules, r)
		}
	}
	m.add(base, rules)
}

func (m *Matcher) AddGlobs(base string, globs []string) {
	var rules []rule
	for _, g := range globs {
		g = strings.TrimSpace(g)
		anchored := strings.HasPrefix(g, "/")
		g = strings.Trim(g, "/")
		if g == "" {
			continue
		}
		segments := strings.Split(g, "/")
		if len(segments) == 1 && !anchored {
			segments = []string{"**", g}
		}
		rules = append(rules, rule{segments: segments})
	}
	m.add(base, rules)
}

func (m *Matcher) add(base string, rules []rule) {
	base = strings.Trim(base, "/")
	if base == "." {
		base = ""
	}
	if len(rules) > 0 {
		m.files = append(m.files, file{base: base, rules: rules})
	}
}

func (m *Matcher) Empty() bool { return m == nil || len(m.files) == 0 }

func parseLine(line string) (rule, bool) {
	line = strings.TrimSuffix(line, "\r")
	line = trimUnescapedTrailingSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return rule{}, false
	}
	var r rule
	switch {
	case strings.HasPrefix(line, "!"):
		r.negate = true
		line = line[1:]
	case strings.HasPrefix(line, `\!`), strings.HasPrefix(line, `\#`):
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		r.dirOnly = true
		line = strings.TrimRight(line, "/")
	}
	if line == "" {
		return rule{}, false
	}
	anchored := strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	segments := strings.Split(line, "/")
	for i, s := range segments {
		segments[i] = strings.ReplaceAll(s, "[!", "[^")
	}
	if !anchored {
		segments = append([]string{"**"}, segments...)
	}
	r.segments = segments
	return r, true
}

func trimUnescapedTrailingSpace(s string) string {
	for strings.HasSuffix(s, " ") && !strings.HasSuffix(s, `\ `) {
		s = s[:len(s)-1]
	}
	return strings.ReplaceAll(s, `\ `, " ")
}

func (m *Matcher) Ignored(rel string, isDir bool) bool {
	rel = strings.Trim(rel, "/")
	if rel == "" || m.Empty() {
		return false
	}
	ignored := false
	for _, f := range m.files {
		sub, ok := below(rel, f.base)
		if !ok {
			continue
		}
		segments := strings.Split(sub, "/")
		for _, r := range f.rules {
			if r.dirOnly && !isDir || r.negate != ignored {
				continue
			}
			if Match(r.segments, segments) {
				ignored = !r.negate
			}
		}
	}
	return ignored
}

func (m *Matcher) Covers(rel string, isDir bool) bool {
	rel = strings.Trim(rel, "/")
	if rel == "" || m.Empty() {
		return false
	}
	for i := 0; i < len(rel); i++ {
		if rel[i] == '/' && m.Ignored(rel[:i], true) {
			return true
		}
	}
	return m.Ignored(rel, isDir)
}

func below(rel, base string) (string, bool) {
	if base == "" {
		return rel, true
	}
	if strings.HasPrefix(rel, base+"/") {
		return rel[len(base)+1:], true
	}
	return "", false
}

func Match(pattern, segments []string) bool {
	reach := make([]bool, len(segments)+1)
	next := make([]bool, len(segments)+1)
	reach[0] = true
	for i, part := range pattern {
		if part == "**" && i > 0 && pattern[i-1] == "**" {
			continue
		}
		clear(next)
		alive := false
		if part == "**" {
			on := false
			for j := range reach {
				on = on || reach[j]
				next[j] = on
				alive = alive || on
			}
		} else {
			for j, seg := range segments {
				if !reach[j] {
					continue
				}
				if ok, err := path.Match(part, seg); err == nil && ok {
					next[j+1] = true
					alive = true
				}
			}
		}
		if !alive {
			return false
		}
		reach, next = next, reach
	}
	return reach[len(segments)]
}

type Tree struct {
	root  string
	read  func(path string) ([]byte, error)
	names []string
	rules map[string]*Matcher
	cache map[string]bool
}

func NewTree(root string, read func(path string) ([]byte, error), names ...string) *Tree {
	if len(names) == 0 {
		names = []string{".gitignore"}
	}
	if trimmed := strings.TrimRight(root, "/"); trimmed != "" {
		root = trimmed
	}
	return &Tree{root: root, read: read, names: names, rules: map[string]*Matcher{}, cache: map[string]bool{}}
}

func (t *Tree) in(dir string) *Matcher {
	if m, ok := t.rules[dir]; ok {
		return m
	}
	m := New()
	for _, name := range t.names {
		if data, err := t.read(path.Join(dir, name)); err == nil {
			m.Add("", string(data))
		}
	}
	t.rules[dir] = m
	return m
}

func (t *Tree) prefix(dir string) string {
	if dir == "/" {
		return "/"
	}
	return dir + "/"
}

func (t *Tree) Ignored(p string, isDir bool) bool {
	if p == t.root || !strings.HasPrefix(p, t.prefix(t.root)) {
		return false
	}
	if isDir {
		if ignored, ok := t.cache[p]; ok {
			return ignored
		}
	}
	parent := path.Dir(p)
	if parent != t.root && t.Ignored(parent, true) {
		if isDir {
			t.cache[p] = true
		}
		return true
	}
	ignored := false
	for dir := t.root; ; {
		rel := strings.TrimPrefix(p, t.prefix(dir))
		segments := strings.Split(rel, "/")
		for _, f := range t.in(dir).files {
			for _, r := range f.rules {
				if (!r.dirOnly || isDir) && Match(r.segments, segments) {
					ignored = !r.negate
				}
			}
		}
		if dir == parent {
			break
		}
		next, _, _ := strings.Cut(strings.TrimPrefix(parent, t.prefix(dir)), "/")
		dir = path.Join(dir, next)
	}
	if isDir {
		t.cache[p] = ignored
	}
	return ignored
}
