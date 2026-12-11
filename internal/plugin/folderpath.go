package plugin

import (
	"path/filepath"
	"strings"

	"mdoffice/internal/core/settings"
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

func ShortPath(h Host, dir string) string { return shortPath(HomeDir(h), dir) }

func shortPath(home, dir string) string {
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

type RecentFolder struct {
	Path, Name, Short string
}

func RecentFolderList(recent []string, current, home string, isDir func(string) bool) []RecentFolder {
	var out []RecentFolder
	seen := map[string]bool{filepath.Clean(current): true}
	for _, dir := range recent {
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		if seen[dir] || !isDir(dir) {
			continue
		}
		seen[dir] = true
		out = append(out, RecentFolder{Path: dir, Name: filepath.Base(dir), Short: shortPath(home, dir)})
	}
	return out
}

func RecentFolders(h Host) []RecentFolder {
	return RecentFolderList(h.RecentFolders(), h.VaultRoot(), HomeDir(h), func(dir string) bool {
		info, err := h.FS().Stat(dir)
		return err == nil && info.IsDir()
	})
}

func TypedFolder(h Host, typed string) (dir, problem string) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", "Type a folder."
	}
	dir = ExpandHome(h, typed)
	if !filepath.IsAbs(dir) {
		return "", "Start with ~/ or /."
	}
	dir = filepath.Clean(dir)
	info, err := h.FS().Stat(dir)
	switch {
	case settings.HomeLike(dir, h.Getenv):
		return "", "Pick a folder, not your whole home folder."
	case err != nil:
		return "", ShortPath(h, dir) + " does not exist."
	case !info.IsDir():
		return "", ShortPath(h, dir) + " is a file, not a folder."
	}
	return dir, ""
}
