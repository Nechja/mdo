package app

import (
	"errors"
	"slices"
	"testing"
	"time"

	"mdoffice/internal/adapters/history"
	corehistory "mdoffice/internal/core/history"
	"mdoffice/internal/ports"
)

type stuckMoves struct {
	*history.Store
	stuck *bool
}

var errLocked = errors.New("input/output error")

func (s stuckMoves) Move(from, to string) error {
	if *s.stuck {
		return errLocked
	}
	return s.Store.Move(from, to)
}

type lockedKey struct {
	*history.Store
	key    string
	locked *bool
}

func (s lockedKey) refuse(key string) bool { return *s.locked && key == s.key }

func (s lockedKey) Move(from, to string) error {
	if s.refuse(from) || s.refuse(to) {
		return errLocked
	}
	return s.Store.Move(from, to)
}

func (s lockedKey) Write(key, name string, data []byte) error {
	if s.refuse(key) {
		return errLocked
	}
	return s.Store.Write(key, name, data)
}

func (s lockedKey) Label(key, origin string) error {
	if s.refuse(key) {
		return errLocked
	}
	return s.Store.Label(key, origin)
}

func (s lockedKey) SetStrays(key string, origins []string) error {
	if s.refuse(key) {
		return errLocked
	}
	return s.Store.SetStrays(key, origins)
}

func (s lockedKey) Remove(key, name string) error {
	if s.refuse(key) {
		return errLocked
	}
	return s.Store.Remove(key, name)
}

func (f *fixture) restartWith(t *testing.T, store ports.History) {
	t.Helper()
	f.w = NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: store})
	if err := f.w.ScanVault(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func strandedPlan(t *testing.T) (*fixture, *history.Store, *bool) {
	t.Helper()
	f := historyFixture(t, map[string]string{"/vault/plan.md": "one\n"})
	locked := true
	store := history.New(f.fs, "/state")
	for i, text := range []string{"one\n", "two\n"} {
		f.clock.now = f.clock.now.Add(corehistory.SaveGap * time.Duration(10*(i+1)))
		if err := f.w.KeepVersion("/vault/plan.md", []byte(text), corehistory.BeforeBulk); err != nil {
			t.Fatal(err)
		}
	}
	f.restartWith(t, lockedKey{store, corehistory.Key("/vault/plan.md"), &locked})
	if _, err := f.w.Rename("/vault/plan.md", "/vault/done/plan.md"); err != nil {
		t.Fatal(err)
	}
	if f.w.HistoryMoveError() == nil {
		t.Fatal("the locked history folder moved anyway")
	}
	return f, store, &locked
}

func TestStrandedVersionsStayListedAfterARestartAndSettleLater(t *testing.T) {
	f, store, locked := strandedPlan(t)
	want := []string{"one\n", "two\n"}
	f.restartWith(t, lockedKey{store, corehistory.Key("/vault/plan.md"), locked})
	if got := versionTexts(t, f, "/vault/done/plan.md"); !slices.Equal(got, want) {
		t.Fatalf("versions listed for the renamed note after a restart: %q, want %q", got, want)
	}
	*locked = false
	f.restartWith(t, lockedKey{store, corehistory.Key("/vault/plan.md"), locked})
	if got := versionTexts(t, f, "/vault/done/plan.md"); !slices.Equal(got, want) {
		t.Fatalf("versions once the old folder unlocked: %q, want %q", got, want)
	}
	if left, _ := store.List(corehistory.Key("/vault/plan.md")); len(left) != 0 {
		t.Errorf("versions still under the old key: %v", left)
	}
	if strays := store.Strays(corehistory.Key("/vault/done/plan.md")); len(strays) != 0 {
		t.Errorf("the settled move is still recorded: %q", strays)
	}
	f.restartWith(t, store)
	if got := versionTexts(t, f, "/vault/done/plan.md"); !slices.Equal(got, want) {
		t.Errorf("versions after one more restart: %q, want %q", got, want)
	}
}

func TestANewNoteAtTheOldNameKeepsItsOwnVersions(t *testing.T) {
	f, store, locked := strandedPlan(t)
	if err := f.fs.WriteFile("/vault/plan.md", []byte("fresh\n")); err != nil {
		t.Fatal(err)
	}
	f.restartWith(t, lockedKey{store, corehistory.Key("/vault/plan.md"), locked})
	*locked = false
	f.clock.now = f.clock.now.Add(corehistory.SaveGap * 50)
	if err := f.w.KeepVersion("/vault/plan.md", []byte("fresh\n"), corehistory.BeforeBulk); err != nil {
		t.Fatal(err)
	}
	if got := versionTexts(t, f, "/vault/done/plan.md"); slices.Contains(got, "fresh\n") {
		t.Errorf("the renamed note took the new note's versions: %q", got)
	}
	if got := versionTexts(t, f, "/vault/plan.md"); !slices.Contains(got, "fresh\n") {
		t.Errorf("the new note lost its own version: %q", got)
	}
	all := append(versionTexts(t, f, "/vault/done/plan.md"), versionTexts(t, f, "/vault/plan.md")...)
	for _, text := range []string{"one\n", "two\n"} {
		if !slices.Contains(all, text) {
			t.Errorf("version %q is listed nowhere: %q", text, all)
		}
	}
}

func versionTexts(t *testing.T, f *fixture, p string) []string {
	t.Helper()
	var out []string
	for _, v := range f.w.Versions(p) {
		data, err := f.w.ReadVersion(p, v)
		if err != nil {
			t.Fatalf("read %s of %s: %v", v.ID, p, err)
		}
		out = append(out, string(data))
	}
	slices.Sort(out)
	return out
}

func TestRenameKeepsHistoryOfBothNotesWhenVersionNamesCollide(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/Kladde.md": "draft\n"})
	moment := f.clock.now
	if err := f.w.KeepVersion("/vault/Bericht.md", []byte("shared words\n"), corehistory.BeforeBulk); err != nil {
		t.Fatal(err)
	}
	f.clock.now = moment
	if err := f.w.KeepVersion("/vault/Kladde.md", []byte("shared words\n"), corehistory.BeforeBulk); err != nil {
		t.Fatal(err)
	}
	if a, b := f.w.Versions("/vault/Bericht.md"), f.w.Versions("/vault/Kladde.md"); len(a) != 1 || len(b) != 1 || a[0].ID != b[0].ID {
		t.Fatalf("setup did not collide: %v %v", a, b)
	}
	f.clock.now = moment.Add(corehistory.SaveGap * 3)
	if err := f.w.KeepVersion("/vault/Kladde.md", []byte("draft\n"), corehistory.BeforeBulk); err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.Rename("/vault/Kladde.md", "/vault/Bericht.md"); err != nil {
		t.Fatal(err)
	}
	if got, want := versionTexts(t, f, "/vault/Bericht.md"), []string{"draft\n", "shared words\n", "shared words\n"}; !slices.Equal(got, want) {
		t.Errorf("versions of the renamed note: %q, want %q", got, want)
	}
	if err := f.w.HistoryMoveError(); err != nil {
		t.Errorf("a clean merge reported %v", err)
	}
}

func TestAHistoryMoveThatFailsIsReportedAndItsVersionsStayListed(t *testing.T) {
	f := historyFixture(t, map[string]string{"/vault/plan.md": "one\n"})
	stuck := true
	store := history.New(f.fs, "/state")
	f.w = NewWorkspace(Options{FS: f.fs, Clock: f.clock, Root: "/vault", Settings: f.w.settings, StateDir: "/state", History: stuckMoves{store, &stuck}})
	if err := f.w.ScanVault(t.Context()); err != nil {
		t.Fatal(err)
	}
	for i, text := range []string{"one\n", "two\n"} {
		f.clock.now = f.clock.now.Add(corehistory.SaveGap * time.Duration(10*(i+1)))
		if err := f.w.KeepVersion("/vault/plan.md", []byte(text), corehistory.BeforeBulk); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.w.Rename("/vault/plan.md", "/vault/done/plan.md"); err != nil {
		t.Fatal(err)
	}
	var notMoved *HistoryNotMovedError
	if err := f.w.HistoryMoveError(); !errors.As(err, &notMoved) || notMoved.Note != "/vault/done/plan.md" {
		t.Fatalf("a failed history move was not reported: %v", err)
	}
	want := []string{"one\n", "two\n"}
	if got := versionTexts(t, f, "/vault/done/plan.md"); !slices.Equal(got, want) {
		t.Errorf("versions listed for the renamed note: %q, want %q", got, want)
	}
	if left, _ := store.List(corehistory.Key("/vault/plan.md")); len(left) != 2 {
		t.Errorf("versions under the old key: %v", left)
	}
	f.clock.now = f.clock.now.Add(corehistory.SaveGap * 30)
	if err := f.w.KeepVersion("/vault/done/plan.md", []byte("three\n"), corehistory.BeforeBulk); err != nil {
		t.Fatal(err)
	}
	if got := versionTexts(t, f, "/vault/done/plan.md"); !slices.Equal(got, []string{"one\n", "three\n", "two\n"}) {
		t.Errorf("versions after a keep while stuck: %q", got)
	}
	stuck = false
	if got := versionTexts(t, f, "/vault/done/plan.md"); !slices.Equal(got, []string{"one\n", "three\n", "two\n"}) {
		t.Errorf("versions once the move went through: %q", got)
	}
	if left, _ := store.List(corehistory.Key("/vault/plan.md")); len(left) != 0 {
		t.Errorf("versions still under the old key: %v", left)
	}
	if err := f.w.HistoryMoveError(); err != nil {
		t.Errorf("still reported after the move went through: %v", err)
	}
}
