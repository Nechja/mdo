package app

import (
	"errors"
	"sync"
	"testing"
	"time"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/buffer"
)

type gatedFS struct {
	*memfs.FS
	mu      sync.Mutex
	gate    chan struct{}
	writing chan struct{}
	renamed chan struct{}
}

func (g *gatedFS) WriteFile(p string, data []byte) error {
	g.mu.Lock()
	gate := g.gate
	g.mu.Unlock()
	if gate != nil {
		close(g.writing)
		<-gate
	}
	return g.FS.WriteFile(p, data)
}

func (g *gatedFS) Rename(from, to string) error {
	select {
	case g.renamed <- struct{}{}:
	default:
	}
	return g.FS.Rename(from, to)
}

func (g *gatedFS) hold() {
	g.mu.Lock()
	g.gate, g.writing = make(chan struct{}), make(chan struct{})
	g.mu.Unlock()
}

func (g *gatedFS) release() {
	g.mu.Lock()
	close(g.gate)
	g.gate = nil
	g.mu.Unlock()
}

func gatedFixture(t *testing.T) (*fixture, *gatedFS) {
	f := newFixture(t, map[string]string{"/vault/a.md": "original\n"})
	g := &gatedFS{FS: f.fs, renamed: make(chan struct{}, 1)}
	f.w.fs = g
	return f, g
}

func edited(t *testing.T, f *fixture) *Document {
	t.Helper()
	d := f.open("/vault/a.md")
	if err := d.Apply([]buffer.Edit{{Range: buffer.Range{End: d.Buffer().End()}, Text: "mine"}}); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestASaveRightAfterAConflictingAutosaveStillSeesTheExternalEdit(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "original\n"})
	d := edited(t, f)
	job, ok := f.w.BeginAutosave(d)
	if !ok {
		t.Fatal("no autosave")
	}
	f.write("/vault/a.md", "someone else's much longer edit\n")
	if !f.w.RunAutosave(job).Conflict() {
		t.Fatal("the autosave should see the conflict")
	}
	if err := f.w.Save(d); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("Save before the autosave finished = %v, disk %q", err, f.disk("/vault/a.md"))
	}
	wantText(t, "disk", f.disk("/vault/a.md"), "someone else's much longer edit\n")
}

func TestExternalChangesAreCheckedOnceAnAutosaveHasRun(t *testing.T) {
	f := newFixture(t, map[string]string{"/vault/a.md": "original\n"})
	d := edited(t, f)
	job, _ := f.w.BeginAutosave(d)
	result := f.w.RunAutosave(job)
	f.write("/vault/a.md", "a later outside edit of a different length\n")
	f.w.CheckExternalChanges()
	wantText(t, "reloaded from disk", d.Buffer().Text(), "a later outside edit of a different length\n")
	f.w.FinishAutosave(result)
	if d.Modified() || d.Buffer().Text() != "a later outside edit of a different length\n" {
		t.Fatalf("finishing the autosave late undid the reload: %q modified %v", d.Buffer().Text(), d.Modified())
	}
}

func TestRenameWaitsForAnAutosaveSoTheOldFileIsNotRecreated(t *testing.T) {
	f, g := gatedFixture(t)
	d := edited(t, f)
	job, _ := f.w.BeginAutosave(d)
	g.hold()
	go f.w.RunAutosave(job)
	<-g.writing
	renamed := make(chan error, 1)
	go func() {
		_, err := f.w.Rename("/vault/a.md", "/vault/b.md")
		renamed <- err
	}()
	select {
	case <-g.renamed:
	case <-time.After(200 * time.Millisecond):
	}
	g.release()
	if err := <-renamed; err != nil {
		t.Fatal(err)
	}
	if _, err := f.fs.ReadFile("/vault/a.md"); err == nil {
		t.Fatal("the autosave recreated the renamed file")
	}
	wantText(t, "renamed", f.disk("/vault/b.md"), "mine\n")
}

func TestSavingDuringAStalledAutosaveGivesUpInsteadOfFreezing(t *testing.T) {
	f, g := gatedFixture(t)
	d := edited(t, f)
	job, _ := f.w.BeginAutosave(d)
	g.hold()
	go f.w.RunAutosave(job)
	<-g.writing
	defer g.release()
	saved := autosaveWait
	autosaveWait = 50 * time.Millisecond
	defer func() { autosaveWait = saved }()
	if err := f.w.Save(d); !errors.Is(err, ErrStillWriting) {
		t.Fatalf("Save during a stalled autosave = %v", err)
	}
	if err := f.w.Delete("/vault/a.md"); !errors.Is(err, ErrStillWriting) {
		t.Fatalf("Delete during a stalled autosave = %v", err)
	}
}
