package app

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/core/settings"
)

func TestSessionRoundTripSkipsUntitledAndMissingFiles(t *testing.T) {
	previous := settings.Session{
		RecentFiles: []string{"/vault/old.md", "/vault/b.md"},
		Vaults: []settings.VaultSession{
			{Root: "/other", ActiveTab: 0, Tabs: []settings.TabState{{Path: "/other/x.md"}}},
			{Root: "/vault", Tabs: []settings.TabState{{Path: "/vault/stale.md"}}},
		},
	}
	tabs := []TabSnapshot{
		{Path: "/vault/a.md", Line: 3, Column: 2, ScrollTop: 1, Folded: []int{4}},
		{Path: ""},
		{Path: "/vault/b.md", Line: 9},
		{Path: ""},
		{Path: "/vault/c.md"},
	}
	s := SessionWithVault(previous, "/vault", tabs, 3)

	if previous.Vaults[1].Tabs[0].Path != "/vault/stale.md" {
		t.Fatal("input session was mutated")
	}
	if len(s.Vaults) != 2 || s.Vaults[0].Root != "/other" {
		t.Fatalf("other vault sessions disturbed: %+v", s.Vaults)
	}
	v, _ := s.Vault("/vault")
	if len(v.Tabs) != 3 || v.ActiveTab != 1 || !reflect.DeepEqual(v.Tabs[0], settings.TabState{Path: "/vault/a.md", Line: 3, Column: 2, ScrollTop: 1, Folded: []int{4}}) {
		t.Fatalf("saved tabs %+v active %d", v.Tabs, v.ActiveTab)
	}
	if !slices.Equal(s.RecentFiles, []string{"/vault/b.md", "/vault/c.md", "/vault/a.md", "/vault/old.md"}) {
		t.Errorf("recent files %v", s.RecentFiles)
	}
	if !slices.Equal(s.RecentVaults, []string{"/vault"}) {
		t.Errorf("recent vaults %v", s.RecentVaults)
	}

	restored, active := RestoreTabs(s, "/vault", func(p string) bool { return p != "/vault/b.md" })
	want := []TabSnapshot{{Path: "/vault/a.md", Line: 3, Column: 2, ScrollTop: 1, Folded: []int{4}}, {Path: "/vault/c.md"}}
	if !reflect.DeepEqual(restored, want) || active != 0 {
		t.Errorf("restored %+v active %d", restored, active)
	}
	if tabs, active := RestoreTabs(s, "/unknown", func(string) bool { return true }); tabs != nil || active != 0 {
		t.Errorf("unknown vault restored %v", tabs)
	}
}

func TestActiveTabFollowsNearestSurvivor(t *testing.T) {
	tabs := []TabSnapshot{{Path: ""}, {Path: "/v/a.md"}, {Path: "/v/b.md"}, {Path: "/v/c.md"}}
	cases := []struct{ active, want int }{{0, 0}, {1, 0}, {2, 1}, {3, 2}, {99, 2}, {-5, 0}}
	for _, c := range cases {
		s := SessionWithVault(settings.Session{}, "/v", tabs, c.active)
		v, _ := s.Vault("/v")
		if v.ActiveTab != c.want {
			t.Errorf("active %d: got %d, want %d", c.active, v.ActiveTab, c.want)
		}
	}
	s := SessionWithVault(settings.Session{}, "/v", tabs, 3)
	if _, active := RestoreTabs(s, "/v", func(p string) bool { return p == "/v/a.md" }); active != 0 {
		t.Errorf("active %d after the active file vanished", active)
	}
}

func TestRecoveryWriteFindApplyDiscard(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/notes/My Note.md": "saved\r\n", "/vault/clean.md": "c\n"})
	note := f.open("/vault/notes/My Note.md")
	f.open("/vault/clean.md")
	insertAt(t, note, 0, 0, "unsaved ")
	f.w.New("scratch text")

	written := f.w.WriteRecovery()
	if len(written) != 2 {
		t.Fatalf("wrote %v", written)
	}
	for _, file := range written {
		if !strings.HasPrefix(file, "/state/recovery/") || !strings.HasSuffix(file, ".md") {
			t.Errorf("unexpected recovery file %q", file)
		}
	}
	if !strings.HasPrefix(written[0], "/state/recovery/My_Note-") || len(written[0]) != len("/state/recovery/My_Note-")+8+3 {
		t.Errorf("recovery name %q", written[0])
	}

	crashed := NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", StateDir: "/state", PID: 4321})
	pending := crashed.Recoveries()
	if len(pending) != 2 {
		t.Fatalf("pending %+v", pending)
	}
	r, ok := crashed.RecoveryFor("/vault/notes/My Note.md")
	if !ok || !r.SavedAt.Equal(f.clock.now) || r.OriginalPath != "/vault/notes/My Note.md" {
		t.Fatalf("recovery for note: %+v %v", r, ok)
	}
	if _, ok := crashed.RecoveryFor("/vault/clean.md"); ok {
		t.Error("recovery offered for an unmodified document")
	}

	reopened, err := crashed.Open("/vault/notes/My Note.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := crashed.ApplyRecovery(reopened, r); err != nil {
		t.Fatal(err)
	}
	wantText(t, "recovered", reopened.Buffer().Text(), "unsaved saved\r\n")
	if !reopened.Modified() {
		t.Error("recovered document must be modified")
	}
	reopened.Buffer().Undo()
	wantText(t, "recovery is one undo step", reopened.Buffer().Text(), "saved\r\n")
	if _, ok := crashed.RecoveryFor("/vault/notes/My Note.md"); ok {
		t.Error("applied recovery still pending")
	}

	rest := crashed.Recoveries()
	if len(rest) != 1 || rest[0].OriginalPath != "" || f.disk(rest[0].File) != "scratch text" {
		t.Fatalf("untitled recovery %+v", rest)
	}
	if err := crashed.DiscardRecovery(rest[0]); err != nil {
		t.Fatal(err)
	}
	if len(crashed.Recoveries()) != 0 || len(crashed.Files()) != 2 {
		t.Error("discard left recovery files behind or touched the vault")
	}
	if err := crashed.DiscardRecovery(Recovery{File: "/vault/clean.md"}); err == nil || !crashed.exists("/vault/clean.md") {
		t.Error("DiscardRecovery must only delete recovery files")
	}
}

func TestSavingOrClosingRemovesTheRecoveryCopy(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	a := f.open("/vault/a.md")
	insertAt(t, a, 0, 0, "x")
	scratch := f.w.New("scratch")
	if len(f.w.WriteRecovery()) != 2 {
		t.Fatal("precondition: two recovery files")
	}
	if err := f.w.Save(a); err != nil {
		t.Fatal(err)
	}
	f.w.Close(scratch)
	if got := f.w.Recoveries(); len(got) != 0 {
		t.Errorf("stale recoveries %+v", got)
	}
}

func TestUntitledRecoveriesFromEarlierSessionsAreNotOverwritten(t *testing.T) {
	f := newFixture(t, nil)
	f.w.New("first session")
	f.w.WriteRecovery()
	f.clock.now = f.clock.now.Add(time.Hour)
	second := NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", StateDir: "/state"})
	second.New("second session")
	second.WriteRecovery()
	if got := second.Recoveries(); len(got) != 2 {
		t.Errorf("recoveries %+v", got)
	}
}

type failingFS struct{ *osfs.FS }

func (failingFS) WriteFile(string, []byte) error { panic("disk on fire") }

func TestWriteRecoveryNeverPanics(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	w := NewWorkspace(Options{FS: failingFS{osfs.New(dir)}, Root: dir, StateDir: dir + "/state"})
	w.New("content")
	w.docs = append(w.docs, nil)
	if got := w.WriteRecovery(); len(got) != 0 {
		t.Errorf("reported %v as written", got)
	}
	disabled := NewWorkspace(Options{FS: osfs.New(dir), Root: dir})
	disabled.New("content")
	if got := disabled.WriteRecovery(); got != nil || len(disabled.Recoveries()) != 0 {
		t.Errorf("recovery disabled but wrote %v", got)
	}
}

func TestFileTreeOperationsOnRealFilesystem(t *testing.T) {
	root := filepath.ToSlash(t.TempDir())
	files := map[string]string{
		"target.md":         "# T\n",
		"index.md":          "[one](proj/one.md) [[target]]\n",
		"proj/one.md":       "[out](../target.md)\n",
		"proj/deep/two.md":  "two\n",
		"proj/deep/z/3.md":  "3\n",
		".git/HEAD":         "ref\n",
		"node_modules/m.js": "js\n",
	}
	for rel, content := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	state := filepath.ToSlash(t.TempDir())
	w := NewWorkspace(Options{FS: osfs.New(root), Root: root, StateDir: state + "/.local/state"})
	if err := w.ScanVault(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := w.CreateFolder(root + "/empty"); err != nil {
		t.Fatal(err)
	}
	listed, err := w.List(root)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, "root listing", names(listed), "empty/ proj/ index.md target.md")
	inner, _ := w.List(root + "/proj")
	wantText(t, "nested listing", names(inner), "deep/ one.md")
	wantFiles := []string{root + "/index.md", root + "/proj/deep/two.md", root + "/proj/deep/z/3.md", root + "/proj/one.md", root + "/target.md"}
	if got := w.Files(); !slices.Equal(got, wantFiles) {
		t.Errorf("files %v", got)
	}

	one, err := w.Open(root + "/proj/one.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Rename(root+"/proj", root+"/moved/far"); err != nil {
		t.Fatal(err)
	}
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	wantText(t, "outside link", read("index.md"), "[one](moved/far/one.md) [[target]]\n")
	wantText(t, "moved note", read("moved/far/one.md"), "[out](../../target.md)\n")
	if one.Path() != root+"/moved/far/one.md" || one.Modified() || len(w.CheckExternalChanges()) != 0 {
		t.Errorf("open document after folder move: %q modified=%v", one.Path(), one.Modified())
	}

	insertAt(t, one, 0, 0, "x")
	if got := w.WriteRecovery(); len(got) != 1 || len(w.Recoveries()) != 1 {
		t.Errorf("recovery under a hidden state dir: wrote %v, found %v", got, w.Recoveries())
	}

	if err := w.Delete(root + "/moved"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "moved")); !os.IsNotExist(err) {
		t.Error("folder tree not removed")
	}
	if len(w.Documents()) != 0 || w.Vault().Len() != 2 {
		t.Errorf("documents %d, indexed notes %d", len(w.Documents()), w.Vault().Len())
	}
}

func TestMergeSessionKeepsOtherInstancesVaultsAndRecents(t *testing.T) {
	disk := settings.Session{
		RecentFiles: []string{"/b/new.md", "/a/x.md"},
		Vaults: []settings.VaultSession{
			{Root: "/a", Tabs: []settings.TabState{{Path: "/a/old.md"}}},
			{Root: "/b", Tabs: []settings.TabState{{Path: "/b/new.md"}}},
		},
	}
	mine := SessionWithVault(settings.Session{
		RecentFiles: []string{"/a/x.md"},
		Vaults:      []settings.VaultSession{{Root: "/b", Tabs: []settings.TabState{{Path: "/b/stale.md"}}}},
	}, "/a", []TabSnapshot{{Path: "/a/x.md", Line: 3}}, 0)
	merged := MergeSession(disk, mine, "/a")
	a, _ := merged.Vault("/a")
	b, _ := merged.Vault("/b")
	if len(a.Tabs) != 1 || a.Tabs[0].Path != "/a/x.md" || a.Tabs[0].Line != 3 {
		t.Errorf("this instance's vault tabs were not written: %+v", a)
	}
	if len(b.Tabs) != 1 || b.Tabs[0].Path != "/b/new.md" {
		t.Errorf("another instance's vault was clobbered by a stale copy: %+v", b)
	}
	if strings.Join(merged.RecentFiles, ",") != "/a/x.md,/b/new.md" {
		t.Errorf("recent files %v", merged.RecentFiles)
	}
	second := MergeSession(merged, SessionWithVaultKey(merged, "/a#2", "/a", []TabSnapshot{{Path: "/a/y.md"}}, 0), "/a#2")
	if a, _ := second.Vault("/a"); len(a.Tabs) != 1 || a.Tabs[0].Path != "/a/x.md" {
		t.Errorf("a second window on the same vault overwrote the first one's tabs: %+v", a)
	}
	if strings.Contains(strings.Join(second.RecentVaults, ","), "#") {
		t.Errorf("the session slot leaked into recent vaults: %v", second.RecentVaults)
	}
}

func TestBackgroundSnapshotsNeverOutliveASaveOrAnUndoToClean(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	fsys := osfs.New(dir)
	if err := fsys.WriteFile(dir+"/a.md", []byte("a\n")); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{FS: fsys, Root: dir, StateDir: dir + "/state", PID: 42})
	w.RecoveryInBackground()
	a, err := w.Open(dir + "/a.md")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 50 {
		insertAt(t, a, 0, 0, "x")
		if len(w.SnapshotRecovery()) != 1 {
			t.Fatalf("round %d: no snapshot for a dirty document", i)
		}
		if len(w.SnapshotRecovery()) != 0 {
			t.Fatalf("round %d: an unchanged document was written again", i)
		}
		if err := w.Save(a); err != nil {
			t.Fatal(err)
		}
	}
	w.FlushRecovery()
	if got := w.Recoveries(); len(got) != 0 {
		t.Fatalf("a snapshot outlived the save: %+v", got)
	}
	insertAt(t, a, 0, 0, "y")
	w.SnapshotRecovery()
	a.Buffer().Undo()
	w.SnapshotRecovery()
	w.FlushRecovery()
	if got := w.Recoveries(); len(got) != 0 {
		t.Fatalf("undoing back to the saved text left a snapshot: %+v", got)
	}
	insertAt(t, a, 0, 0, "z")
	w.SnapshotRecovery()
	w.FlushRecovery()
	other := NewWorkspace(Options{FS: fsys, Root: dir, StateDir: dir + "/state", PID: 7, Alive: func(pid int) bool { return pid == 42 }})
	if got := other.Recoveries(); len(got) != 0 {
		t.Fatalf("another live window's snapshot was offered for recovery: %+v", got)
	}
	afterCrash := NewWorkspace(Options{FS: fsys, Root: dir, StateDir: dir + "/state", PID: 8, Alive: func(int) bool { return false }})
	if got := afterCrash.Recoveries(); len(got) != 1 {
		t.Fatalf("the dead window's snapshot must be offered: %+v", got)
	}
}
