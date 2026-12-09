package trust

import (
	"path"
	"slices"
	"strings"
)

type List struct {
	roots []string
}

func Parse(data string) List {
	var t List
	for _, line := range strings.Split(data, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			t.Add(line)
		}
	}
	return t
}

func (t List) String() string {
	if len(t.roots) == 0 {
		return ""
	}
	return strings.Join(t.roots, "\n") + "\n"
}

func cleanRoot(root string) string {
	return path.Clean(strings.ReplaceAll(root, "\\", "/"))
}

func within(dir, root string) bool {
	return dir == root || root == "/" || strings.HasPrefix(dir, root+"/")
}

func (t List) Trusted(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	dir = cleanRoot(dir)
	for _, r := range t.roots {
		if within(dir, r) {
			return true
		}
	}
	return false
}

func (t *List) Add(root string) {
	root = cleanRoot(root)
	if root == "." || t.Trusted(root) {
		return
	}
	t.roots = slices.DeleteFunc(t.roots, func(r string) bool { return within(r, root) })
	t.roots = append(t.roots, root)
	slices.Sort(t.roots)
}

func (t *List) Revoke(dir string) bool {
	dir = cleanRoot(dir)
	before := len(t.roots)
	t.roots = slices.DeleteFunc(t.roots, func(r string) bool { return r == dir })
	return len(t.roots) != before
}

func (t List) Covering(dir string) (string, bool) {
	if strings.TrimSpace(dir) == "" {
		return "", false
	}
	dir = cleanRoot(dir)
	for _, r := range t.roots {
		if within(dir, r) {
			return r, true
		}
	}
	return "", false
}

const File = "code-trusted-projects"
