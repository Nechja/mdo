package gitstate

import "path/filepath"

const unmergedKey = "gitstate.unmerged"

type sharer interface {
	Shared(key string, create func() any) any
}

type UnmergedFiles struct {
	byRoot map[string]map[string]bool
}

func UnmergedFrom(h sharer) *UnmergedFiles {
	return h.Shared(unmergedKey, func() any { return &UnmergedFiles{byRoot: map[string]map[string]bool{}} }).(*UnmergedFiles)
}

func (u *UnmergedFiles) Set(root string, paths []string) {
	if len(paths) == 0 {
		delete(u.byRoot, root)
		return
	}
	set := make(map[string]bool, len(paths))
	for _, p := range paths {
		set[filepath.Clean(p)] = true
	}
	u.byRoot[root] = set
}

func (u *UnmergedFiles) Has(path string) bool {
	if u == nil {
		return false
	}
	path = filepath.Clean(path)
	for _, set := range u.byRoot {
		if set[path] {
			return true
		}
	}
	return false
}
