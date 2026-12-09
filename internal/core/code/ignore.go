package code

import (
	"path"
	"strings"
)

var defaultSkippedDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".jj": true,
	"node_modules": true, "vendor": true, "target": true, "dist": true,
	".venv": true, "venv": true, "__pycache__": true, ".mypy_cache": true, ".pytest_cache": true,
	".tox": true, ".next": true, ".nuxt": true, ".gradle": true, ".idea": true, ".cache": true,
	".terraform": true, "bower_components": true, ".svelte-kit": true, ".parcel-cache": true,
}

func SkippedByDefault(name string) bool { return defaultSkippedDirs[name] }

type ignoreRule struct {
	negate   bool
	dirOnly  bool
	segments []string
}

type ignoreFile struct {
	base  string
	rules []ignoreRule
}

type Ignore struct {
	files []ignoreFile
}

func NewIgnore() *Ignore { return &Ignore{} }

func (m *Ignore) Add(base, content string) {
	base = strings.Trim(base, "/")
	if base == "." {
		base = ""
	}
	var rules []ignoreRule
	for _, line := range strings.Split(content, "\n") {
		if r, ok := parseIgnoreLine(line); ok {
			rules = append(rules, r)
		}
	}
	if len(rules) > 0 {
		m.files = append(m.files, ignoreFile{base: base, rules: rules})
	}
}

func parseIgnoreLine(line string) (ignoreRule, bool) {
	line = strings.TrimSuffix(line, "\r")
	line = trimUnescapedTrailingSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return ignoreRule{}, false
	}
	var r ignoreRule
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
		return ignoreRule{}, false
	}
	anchored := strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	segments := strings.Split(line, "/")
	for i, s := range segments {
		segments[i] = gitGlob(s)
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

func gitGlob(segment string) string {
	return strings.ReplaceAll(segment, "[!", "[^")
}

func (m *Ignore) Ignored(rel string, isDir bool) bool {
	rel = strings.Trim(rel, "/")
	if rel == "" {
		return false
	}
	if isDir && SkippedByDefault(path.Base(rel)) {
		return true
	}
	ignored := false
	for _, f := range m.files {
		sub, ok := below(rel, f.base)
		if !ok {
			continue
		}
		segments := strings.Split(sub, "/")
		for _, r := range f.rules {
			if r.dirOnly && !isDir {
				continue
			}
			if r.negate == ignored && globSegments(r.segments, segments) {
				ignored = !r.negate
			}
		}
	}
	return ignored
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

func globSegments(pattern, segments []string) bool {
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
			for j := 0; j < len(segments); j++ {
				if !reach[j] {
					continue
				}
				if ok, err := path.Match(part, segments[j]); err == nil && ok {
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

var projectMarkers = []string{
	".git", "go.mod", "go.work", "package.json", "Cargo.toml", "pyproject.toml", "setup.py", "setup.cfg",
	"requirements.txt", "pom.xml", "build.gradle", "build.gradle.kts", "CMakeLists.txt", "Makefile",
	"meson.build", "composer.json", "Gemfile", "mix.exs", "deno.json", "tsconfig.json", ".hg", "pubspec.yaml",
	"Package.swift", "stack.yaml", "dune-project", "build.zig", "flake.nix",
}

func IsProjectMarker(name string) bool {
	for _, m := range projectMarkers {
		if m == name {
			return true
		}
	}
	return false
}
