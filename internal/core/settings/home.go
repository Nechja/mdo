package settings

import (
	"path/filepath"
	"strings"
)

func HomeLike(dir string, getenv func(string) string) bool {
	dir = filepath.Clean(dir)
	if filepath.Dir(dir) == dir {
		return true
	}
	candidates := withRealPath(dir)
	for _, key := range []string{"HOME", "USERPROFILE"} {
		home := getenv(key)
		if home == "" {
			continue
		}
		for _, c := range candidates {
			for _, h := range withRealPath(filepath.Clean(home)) {
				if c == h || strings.HasPrefix(h, strings.TrimSuffix(c, string(filepath.Separator))+string(filepath.Separator)) {
					return true
				}
			}
		}
	}
	return false
}

func withRealPath(dir string) []string {
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		return []string{dir, real}
	}
	return []string{dir}
}
