package app

import (
	"errors"
	"testing"

	"mdoffice/internal/adapters/history"
)

func TestUJRewriteNoteKeepsTheOldTextFirst(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/day.md": "- [ ] call\n"})
	if err := f.w.RewriteNote("/vault/day.md", func(old []byte) []byte { return []byte("- [>] call\n") }); err != nil {
		t.Fatal(err)
	}
	wantText(t, "disk", f.disk("/vault/day.md"), "- [>] call\n")
	if !keptCopy(f, "/vault/day.md", "- [ ] call\n") {
		t.Fatalf("old text not kept: %s", reasons(f.w.Versions("/vault/day.md")))
	}
}

func TestUJRewriteNoteNeverWritesBlind(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/day.md": "- [ ] call\n"})
	err := f.w.RewriteNote("/vault/day.md", func(old []byte) []byte {
		f.write("/vault/day.md", "- [ ] call\n- [ ] typed elsewhere\n")
		return []byte("- [>] call\n")
	})
	if !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("rewrite over an outside change = %v", err)
	}
	wantText(t, "disk", f.disk("/vault/day.md"), "- [ ] call\n- [ ] typed elsewhere\n")
}

func TestUJRewriteNoteRefusesWhatItCannotKeepOrIsOpen(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/day.md": "- [ ] call\n", "/vault/open.md": "x\n"})
	f.w = NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: brokenHistory{history.New(f.fs, "/state"), false}})
	if err := f.w.RewriteNote("/vault/day.md", func([]byte) []byte { return []byte("- [>] call\n") }); !errors.Is(err, ErrNotKept) {
		t.Fatalf("rewrite without a kept copy = %v", err)
	}
	wantText(t, "disk", f.disk("/vault/day.md"), "- [ ] call\n")
	f.open("/vault/open.md")
	if err := f.w.RewriteNote("/vault/open.md", func([]byte) []byte { return []byte("y\n") }); !errors.Is(err, ErrNoteOpen) {
		t.Fatalf("rewrite of an open note = %v", err)
	}
	wantText(t, "open note", f.disk("/vault/open.md"), "x\n")
}
