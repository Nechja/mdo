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
	if len(pattern) == 0 {
		return len(segments) == 0
	}
	if pattern[0] == "**" {
		for skip := 0; skip <= len(segments); skip++ {
			if globSegments(pattern[1:], segments[skip:]) {
				return true
			}
		}
		return false
	}
	if len(segments) == 0 {
		return false
	}
	if ok, err := path.Match(pattern[0], segments[0]); err != nil || !ok {
		return false
	}
	return globSegments(pattern[1:], segments[1:])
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
