package app

import (
	"path"
	"strings"

	"mdoffice/internal/ports"
)

type gitignoreRule struct {
	pattern []string
	negate  bool
	dirOnly bool
}

func parseGitignore(text string) []gitignoreRule {
	var rules []gitignoreRule
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var r gitignoreRule
		if rest, ok := strings.CutPrefix(line, "!"); ok {
			r.negate, line = true, rest
		}
		line = strings.TrimPrefix(line, `\`)
		if rest, ok := strings.CutSuffix(line, "/"); ok {
			r.dirOnly, line = true, rest
		}
		anchored := strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		if line == "" {
			continue
		}
		r.pattern = collapseDoubleStars(strings.Split(line, "/"))
		if !anchored {
			r.pattern = []string{"**", line}
		}
		rules = append(rules, r)
	}
	return rules
}

func collapseDoubleStars(segments []string) []string {
	out := segments[:0]
	for i, s := range segments {
		if s == "**" && i > 0 && segments[i-1] == "**" {
			continue
		}
		out = append(out, s)
	}
	return out
}

type gitignores struct {
	fs    ports.FS
	root  string
	rules map[string][]gitignoreRule
	cache map[string]bool
}

func newGitignores(fsys ports.FS, root string) *gitignores {
	return &gitignores{fs: fsys, root: root, rules: map[string][]gitignoreRule{}, cache: map[string]bool{}}
}

func (g *gitignores) in(dir string) []gitignoreRule {
	if rules, ok := g.rules[dir]; ok {
		return rules
	}
	var rules []gitignoreRule
	if data, err := g.fs.ReadFile(path.Join(dir, ".gitignore")); err == nil {
		rules = parseGitignore(string(data))
	}
	g.rules[dir] = rules
	return rules
}

func (g *gitignores) match(p string, isDir bool) bool {
	if p == g.root || !strings.HasPrefix(p, childPrefix(g.root)) {
		return false
	}
	if isDir {
		if ignored, ok := g.cache[p]; ok {
			return ignored
		}
	}
	parent := path.Dir(p)
	if parent != g.root && g.match(parent, true) {
		if isDir {
			g.cache[p] = true
		}
		return true
	}
	ignored := false
	for dir := g.root; ; {
		rel := strings.TrimPrefix(p, childPrefix(dir))
		segments := strings.Split(rel, "/")
		for _, r := range g.in(dir) {
			if (!r.dirOnly || isDir) && globMatch(r.pattern, segments) {
				ignored = !r.negate
			}
		}
		if dir == parent {
			break
		}
		next, _, _ := strings.Cut(strings.TrimPrefix(parent, childPrefix(dir)), "/")
		dir = path.Join(dir, next)
	}
	if isDir {
		g.cache[p] = ignored
	}
	return ignored
}
