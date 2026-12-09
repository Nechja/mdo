package app

import (
	"errors"
	"strings"
	"testing"

	"mdoffice/internal/adapters/memfs"
)

type fullStateDir struct{ *memfs.FS }

var errDiskFull = errors.New("no space left on device")

func (f fullStateDir) WriteFile(p string, data []byte) error {
	if strings.HasPrefix(p, "/state/") {
		return errDiskFull
	}
	return f.FS.WriteFile(p, data)
}

func TestBackgroundRecoveryReportsWritesThatFailed(t *testing.T) {
	fsys := memfs.FromMap(map[string]string{"/vault/a.md": "a\n"})
	w := NewWorkspace(Options{FS: fullStateDir{fsys}, Root: "/vault", StateDir: "/state", PID: 7})
	w.RecoveryInBackground()
	d, err := w.Open("/vault/a.md")
	if err != nil {
		t.Fatal(err)
	}
	insertAt(t, d, 0, 0, "unsaved ")
	if got := w.WriteRecovery(); len(got) != 0 {
		t.Fatalf("reported %v as kept on a full disk", got)
	}
	if err := w.RecoveryError(); !errors.Is(err, errDiskFull) {
		t.Fatalf("RecoveryError = %v", err)
	}
}

func TestARecoveryFromACrashedSessionWithTheSamePIDIsOfferedAndKept(t *testing.T) {
	fsys := memfs.FromMap(map[string]string{"/vault/a.md": "a\n"})
	crashed := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 7})
	d, _ := crashed.Open("/vault/a.md")
	insertAt(t, d, 0, 0, "lost ")
	if len(crashed.WriteRecovery()) != 1 {
		t.Fatal("no recovery written")
	}
	next := NewWorkspace(Options{FS: fsys, Root: "/vault", StateDir: "/state", PID: 7, Alive: func(int) bool { return true }})
	r, ok := next.RecoveryFor("/vault/a.md")
	if !ok {
		t.Fatal("a new session that reused the PID hid the crashed session's recovery")
	}
	mine, _ := next.Open("/vault/a.md")
	insertAt(t, mine, 0, 0, "new ")
	next.WriteRecovery()
	next.DiscardAllRecovery()
	if _, err := fsys.ReadFile(r.File); err != nil {
		t.Fatalf("quitting the new session removed the old recovery: %v", err)
	}
}

func TestBackgroundSnapshotsReportWritesThatFailed(t *testing.T) {
	fsys := memfs.FromMap(map[string]string{"/vault/a.md": "a\n"})
	w := NewWorkspace(Options{FS: fullStateDir{fsys}, Root: "/vault", StateDir: "/state", PID: 7})
	w.RecoveryInBackground()
	d, _ := w.Open("/vault/a.md")
	insertAt(t, d, 0, 0, "unsaved ")
	w.docs = append(w.docs, nil)
	w.SnapshotRecovery()
	w.FlushRecovery()
	w.SnapshotRecovery()
	if err := w.RecoveryError(); !errors.Is(err, errDiskFull) {
		t.Fatalf("RecoveryError after a failed snapshot = %v", err)
	}
	w.FlushRecovery()
	if got := w.WriteRecovery(); len(got) != 0 || !errors.Is(w.RecoveryError(), errDiskFull) {
		t.Fatalf("WriteRecovery with a nil doc = %v, %v", got, w.RecoveryError())
	}
}
