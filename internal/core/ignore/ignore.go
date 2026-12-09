package ignore

import (
	"path"
	"path/filepath"
	"slices"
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
		for len(segments) > 1 && segments[len(segments)-1] == "**" {
			segments = segments[:len(segments)-1]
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
	for strings.HasSuffix(s, " ") {
		slashes := 0
		for i := len(s) - 2; i >= 0 && s[i] == '\\'; i-- {
			slashes++
		}
		if slashes%2 == 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s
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
	trailing := false
	for len(pattern) > 0 && pattern[len(pattern)-1] == "**" {
		pattern, trailing = pattern[:len(pattern)-1], true
	}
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
	if trailing {
		for _, ok := range reach[:len(segments)] {
			if ok {
				return true
			}
		}
		return false
	}
	return reach[len(segments)]
}

const maxFileBytes = 256 << 10

var PerDirectory = []string{".gitignore", ".ignore"}

type Reader func(path string) ([]byte, error)

func Ceilings(home, gitCeilings string) []string {
	var out []string
	for _, c := range append([]string{home}, filepath.SplitList(gitCeilings)...) {
		if c = strings.TrimRight(filepath.ToSlash(c), "/"); c != "" {
			out = append(out, c)
		}
	}
	return out
}

func RepoTop(root string, read Reader, ceilings []string) string {
	root = cleanRoot(root)
	if read == nil {
		return root
	}
	for dir := root; ; {
		if _, err := read(path.Join(dir, ".git", "HEAD")); err == nil {
			return dir
		}
		if _, err := read(path.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := path.Dir(dir)
		if parent == dir || slices.Contains(ceilings, parent) || slices.Contains(ceilings, dir) {
			return root
		}
		dir = parent
	}
}

func cleanRoot(root string) string {
	if trimmed := strings.TrimRight(root, "/"); trimmed != "" {
		return trimmed
	}
	return root
}

func prefix(dir string) string {
	if dir == "/" {
		return "/"
	}
	return dir + "/"
}

func within(p, dir string) bool { return p == dir || strings.HasPrefix(p, prefix(dir)) }

type Tree struct {
	root    string
	top     string
	read    Reader
	exclude *Matcher
	rules   map[string]*Matcher
	cache   map[string]bool
}

func NewTree(root, top string, read Reader) *Tree {
	root, top = cleanRoot(root), cleanRoot(top)
	if top == "" || !within(root, top) {
		top = root
	}
	t := &Tree{root: root, top: top, read: read, exclude: New(), rules: map[string]*Matcher{}, cache: map[string]bool{}}
	if data, ok := t.load(path.Join(top, ".git", "info", "exclude")); ok {
		t.exclude.Add("", data)
	}
	return t
}

func (t *Tree) load(p string) (string, bool) {
	if t.read == nil {
		return "", false
	}
	data, err := t.read(p)
	if err != nil || len(data) > maxFileBytes {
		return "", false
	}
	return string(data), true
}

func (t *Tree) in(dir string) *Matcher {
	if m, ok := t.rules[dir]; ok {
		return m
	}
	m := New()
	for _, name := range PerDirectory {
		if data, ok := t.load(path.Join(dir, name)); ok {
			m.Add("", data)
		}
	}
	t.rules[dir] = m
	return m
}

func (t *Tree) Ignored(p string, isDir bool) bool {
	if p == t.root || !strings.HasPrefix(p, prefix(t.root)) {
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
	ignored := apply(t.exclude, strings.Split(strings.TrimPrefix(p, prefix(t.top)), "/"), isDir, false)
	for dir := t.top; ; {
		ignored = apply(t.in(dir), strings.Split(strings.TrimPrefix(p, prefix(dir)), "/"), isDir, ignored)
		if dir == parent {
			break
		}
		next, _, _ := strings.Cut(strings.TrimPrefix(parent, prefix(dir)), "/")
		dir = path.Join(dir, next)
	}
	if isDir {
		t.cache[p] = ignored
	}
	return ignored
}

func apply(m *Matcher, segments []string, isDir, ignored bool) bool {
	for _, f := range m.files {
		for _, r := range f.rules {
			if (!r.dirOnly || isDir) && r.negate == ignored && Match(r.segments, segments) {
				ignored = !r.negate
			}
		}
	}
	return ignored
}
