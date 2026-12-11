package plugin

import (
	"path/filepath"
	"strings"
)

func HomeDir(h Host) string {
	if home := h.Getenv("HOME"); home != "" {
		return home
	}
	return h.Getenv("USERPROFILE")
}

func ExpandHome(h Host, dir string) string {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home := HomeDir(h); home != "" {
			return filepath.Join(home, strings.TrimPrefix(dir, "~"))
		}
	}
	return dir
}

func ShortPath(h Host, dir string) string {
	home := HomeDir(h)
	if home == "" {
		return dir
	}
	rel, err := filepath.Rel(filepath.Clean(home), filepath.Clean(dir))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return dir
	}
	if rel == "." {
		return "~"
	}
	return "~/" + filepath.ToSlash(rel)
}

func CompleteFolder(h Host, typed string) []string {
	full := ExpandHome(h, typed)
	if !filepath.IsAbs(full) {
		return nil
	}
	dir, prefix := full, ""
	if !strings.HasSuffix(typed, "/") {
		dir, prefix = filepath.Dir(full), filepath.Base(full)
	}
	entries, err := h.FS().ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || !strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
			continue
		}
		out = append(out, ShortPath(h, filepath.Join(dir, name))+"/")
	}
	return out
}
