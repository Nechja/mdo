package app

import (
	"testing"
	"time"
)

func saveTwice(t *testing.T, f *fixture, path string) {
	t.Helper()
	d := f.open(path)
	insertAt(t, d, 0, 0, "one ")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	f.clock.now = f.clock.now.Add(2 * time.Minute)
	insertAt(t, d, 0, 0, "two ")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
}

func TestUJHistoryFollowsARenamedNote(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n"})
	saveTwice(t, f, "/vault/a.md")
	before := len(f.w.Versions("/vault/a.md"))
	if before == 0 {
		t.Fatal("no versions kept")
	}
	if _, err := f.w.Rename("/vault/a.md", "/vault/sub/b.md"); err != nil {
		t.Fatal(err)
	}
	if got := len(f.w.Versions("/vault/sub/b.md")); got != before {
		t.Fatalf("renamed note has %d versions, want %d", got, before)
	}
	if _, err := f.w.Rename("/vault/sub", "/vault/moved"); err != nil {
		t.Fatal(err)
	}
	if got := len(f.w.Versions("/vault/moved/b.md")); got != before {
		t.Fatalf("note in a moved folder has %d versions, want %d", got, before)
	}
}

func TestUJHistoryCanBeTurnedOff(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n"})
	f.prefs.History.Enabled = false
	saveTwice(t, f, "/vault/a.md")
	if got := f.w.Versions("/vault/a.md"); len(got) != 0 {
		t.Fatalf("kept %d versions with history off", len(got))
	}
}

func TestUJHistoryClearsOnlyThisFolder(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n", "/vault/deep/b.md": "lake\n"})
	saveTwice(t, f, "/vault/a.md")
	saveTwice(t, f, "/vault/deep/b.md")
	f.w.KeepVersion("/elsewhere/c.md", []byte("sea\n"), "saved")
	if n := f.w.ClearVersions("/vault"); n != 2 {
		t.Fatalf("cleared %d notes, want 2", n)
	}
	if len(f.w.Versions("/vault/a.md")) != 0 || len(f.w.Versions("/vault/deep/b.md")) != 0 {
		t.Fatal("versions of this folder survived")
	}
	if len(f.w.Versions("/elsewhere/c.md")) != 1 {
		t.Fatal("cleared another folder's versions")
	}
	saveTwice(t, f, "/vault/a.md")
	if len(f.w.Versions("/vault/a.md")) == 0 {
		t.Fatal("history stopped after clearing")
	}
}
