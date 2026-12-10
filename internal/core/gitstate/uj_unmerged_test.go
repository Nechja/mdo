package gitstate

import "testing"

type shared map[string]any

func (s shared) Shared(key string, create func() any) any {
	if v, ok := s[key]; ok {
		return v
	}
	s[key] = create()
	return s[key]
}

func TestUJUnmergedPathsAreSharedPerRepo(t *testing.T) {
	h := shared{}
	UnmergedFrom(h).Set("/r", []string{"/r/a.md", "/r/sub/../b.md"})
	UnmergedFrom(h).Set("/other", []string{"/other/c.md"})
	u := UnmergedFrom(h)
	if !u.Has("/r/a.md") || !u.Has("/r/b.md") || !u.Has("/other/c.md") || u.Has("/r/c.md") {
		t.Fatal("lookups")
	}
	u.Set("/r", nil)
	if u.Has("/r/a.md") || !u.Has("/other/c.md") {
		t.Fatal("clearing one repo")
	}
}
