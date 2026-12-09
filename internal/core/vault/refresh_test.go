package vault

import (
	"context"
	"testing"
)

func refresh(t *testing.T, v *Vault, skip func(string) bool) bool {
	t.Helper()
	changed, err := v.Refresh(context.Background(), skip)
	if err != nil {
		t.Fatal(err)
	}
	return changed
}

func never(string) bool { return false }

func TestRefreshPicksUpNotesChangedOnDisk(t *testing.T) {
	v, fsys := build(t, map[string]string{"Home.md": "# Home\n", "Old.md": "see [[Nowhere]]\n"})
	if refresh(t, v, never) {
		t.Fatal("a refresh with nothing new on disk reported a change")
	}
	if len(v.UnresolvedLinks()) != 1 {
		t.Fatalf("unresolved = %v", v.UnresolvedLinks())
	}
	_ = fsys.WriteFile("Linker.md", []byte("back to [[Home]]\n"))
	_ = fsys.WriteFile("Nowhere.md", []byte("# Nowhere\n"))
	if !refresh(t, v, never) {
		t.Fatal("new notes on disk were not noticed")
	}
	if got := len(v.Backlinks("Home.md")); got != 1 {
		t.Fatalf("Home has %d backlinks", got)
	}
	if un := v.UnresolvedLinks(); len(un) != 0 {
		t.Fatalf("the new note did not mend the broken link: %v", un)
	}
	_ = fsys.Rename("Linker.md", "Pointer.md")
	_ = fsys.Remove("Nowhere.md")
	refresh(t, v, never)
	if bl := v.Backlinks("Home.md"); len(bl) != 1 || bl[0].Source != "Pointer.md" {
		t.Fatalf("after the rename Home's backlinks are %v", bl)
	}
	if len(v.UnresolvedLinks()) != 1 {
		t.Fatal("removing the note on disk left it in the index")
	}
}

func TestRefreshLeavesHeldNotesAlone(t *testing.T) {
	v, fsys := build(t, map[string]string{"Draft.md": "# Draft\n"})
	v.Update("Draft.md", "unsaved [[Draft]]\n")
	_ = fsys.WriteFile("Draft.md", []byte("disk text\n"))
	refresh(t, v, func(p string) bool { return p == "Draft.md" })
	if got := v.content("Draft.md"); got != "unsaved [[Draft]]\n" {
		t.Fatalf("a held note was replaced with %q", got)
	}
}
