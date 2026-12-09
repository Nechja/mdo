package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/history"
	corehistory "mdoffice/internal/core/history"
)

func historyFixture(t *testing.T, files map[string]string) *fixture {
	t.Helper()
	f := newFixture(t, files)
	f.w = NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: history.New(f.fs, "/state")})
	if err := f.w.ScanVault(context.Background()); err != nil {
		t.Fatal(err)
	}
	return f
}

func reasons(vs []corehistory.Version) string {
	var out []string
	for _, v := range vs {
		out = append(out, string(v.Reason))
	}
	return strings.Join(out, " ")
}

func TestUJEverySaveKeepsALocalVersionOutsideTheVault(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "river\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "wide ")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	f.clock.now = f.clock.now.Add(10 * time.Second)
	insertAt(t, d, 0, 0, "very ")
	f.w.Save(d)
	f.clock.now = f.clock.now.Add(2 * time.Minute)
	insertAt(t, d, 0, 0, "a ")
	f.w.Save(d)
	vs := f.w.Versions("/vault/a.md")
	if got := reasons(vs); got != "saved saved before-editing" {
		t.Fatalf("versions = %s", got)
	}
	middle, _ := f.w.ReadVersion("/vault/a.md", vs[1])
	wantText(t, "coalesced version", string(middle), "very wide river\n")
	first, _ := f.w.ReadVersion("/vault/a.md", vs[2])
	wantText(t, "oldest version", string(first), "river\n")
	if infos, _ := f.fs.ReadDir("/state/history"); len(infos) != 1 {
		t.Fatalf("history folders in the state dir: %d", len(infos))
	}
}

func TestUJCleanReloadIsKeptAndUndoable(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "mine\n"})
	d := f.open("/vault/a.md")
	f.clock.now = f.clock.now.Add(time.Minute)
	f.write("/vault/a.md", "theirs, longer\n")
	f.w.CheckExternalChanges()
	wantText(t, "reloaded", d.Buffer().Text(), "theirs, longer\n")
	if before, ok := d.TakeReloadedFrom(); !ok || before != "mine\n" {
		t.Fatalf("reloaded from %q %v", before, ok)
	}
	if got := reasons(f.w.Versions("/vault/a.md")); got != "reloaded before-reload" {
		t.Fatalf("versions = %s", got)
	}
	if !d.Buffer().Undo() {
		t.Fatal("reload is not undoable")
	}
	wantText(t, "undone", d.Buffer().Text(), "mine\n")
}

func TestUJRenameKeepsHistory(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/a.md": "one\n"})
	d := f.open("/vault/a.md")
	insertAt(t, d, 0, 0, "x")
	f.w.Save(d)
	if _, err := f.w.Rename("/vault/a.md", "/vault/b.md"); err != nil {
		t.Fatal(err)
	}
	if got := reasons(f.w.Versions("/vault/b.md")); got != "saved before-editing" {
		t.Fatalf("versions after rename = %q", got)
	}
}

func TestUJMergeBothKeepsATeammatesRowsAndMine(t *testing.T) {
	table := "| a | 1 |\n| b | 2 |\n| c | 3 |\n| d | 4 |\n"
	f := historyFixture(t, map[string]string{"/vault/t.md": table})
	d := f.open("/vault/t.md")
	if err := d.ReplaceLines(3, 3, []string{"| d | 40 |"}); err != nil {
		t.Fatal(err)
	}
	f.write("/vault/t.md", "| a | 10 |\n| b | 20 |\n| c | 3 |\n| d | 4 |\n")
	if got := f.w.CheckExternalChanges(); len(got) != 1 {
		t.Fatalf("conflicts = %d", len(got))
	}
	r, err := f.w.MergeWithDisk(d)
	if err != nil || r.Conflicts != 0 {
		t.Fatalf("merge: %+v %v", r, err)
	}
	wantText(t, "merged", d.Buffer().Text(), "| a | 10 |\n| b | 20 |\n| c | 3 |\n| d | 40 |\n")
	if err := f.w.Save(d); err != nil {
		t.Fatal(err)
	}
	wantText(t, "saved", f.disk("/vault/t.md"), "| a | 10 |\n| b | 20 |\n| c | 3 |\n| d | 40 |\n")
	if !d.Buffer().Undo() {
		t.Fatal("merge is not undoable")
	}
	wantText(t, "undone", d.Buffer().Text(), "| a | 1 |\n| b | 2 |\n| c | 3 |\n| d | 40 |\n")
}
