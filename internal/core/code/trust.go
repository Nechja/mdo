package code

import (
	"path"
	"slices"
	"strings"
)

type TrustList struct {
	roots []string
}

func ParseTrust(data string) TrustList {
	var t TrustList
	for _, line := range strings.Split(data, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			t.Add(line)
		}
	}
	return t
}

func (t TrustList) String() string {
	if len(t.roots) == 0 {
		return ""
	}
	return strings.Join(t.roots, "\n") + "\n"
}

func (t TrustList) Roots() []string { return slices.Clone(t.roots) }

func cleanRoot(root string) string {
	return path.Clean(strings.ReplaceAll(root, "\\", "/"))
}

func within(dir, root string) bool {
	return dir == root || root == "/" || strings.HasPrefix(dir, root+"/")
}

func (t TrustList) Trusted(dir string) bool {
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

func (t *TrustList) Add(root string) {
	root = cleanRoot(root)
	if root == "." || t.Trusted(root) {
		return
	}
	t.roots = slices.DeleteFunc(t.roots, func(r string) bool { return within(r, root) })
	t.roots = append(t.roots, root)
	slices.Sort(t.roots)
}

func (t *TrustList) Revoke(dir string) bool {
	dir = cleanRoot(dir)
	before := len(t.roots)
	t.roots = slices.DeleteFunc(t.roots, func(r string) bool { return within(dir, r) || within(r, dir) })
	return len(t.roots) != before
}
