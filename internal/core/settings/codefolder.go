package settings

import (
	"path"
	"path/filepath"
)

var CodeMarkers = []string{"go.mod", "package.json", "Cargo.toml", "pyproject.toml", "setup.py", "pom.xml", "build.gradle", "CMakeLists.txt", "Makefile"}

var ProjectMarkers = append([]string{".git"}, CodeMarkers...)

func CodeFolder(dir string, getenv func(string) string, exists func(string) bool) bool {
	for at := filepath.Clean(dir); !HomeLike(at, getenv); at = filepath.Dir(at) {
		for _, name := range ProjectMarkers {
			if exists(path.Join(filepath.ToSlash(at), name)) {
				return true
			}
		}
	}
	return false
}
