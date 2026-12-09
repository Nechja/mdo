package app

import (
	"context"
	"testing"
	"time"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
)

type steppingClock struct{ now time.Time }

func (c *steppingClock) Now() time.Time { return c.now }

type fixture struct {
	t      *testing.T
	fs     *memfs.FS
	w      *Workspace
	clock  *steppingClock
	events []Event
	prefs  settings.Settings
}

func newFixture(t *testing.T, files map[string]string) *fixture {
	t.Helper()
	f := &fixture{
		t:     t,
		fs:    memfs.FromMap(files),
		clock: &steppingClock{now: time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)},
		prefs: settings.Default(),
	}
	if err := f.fs.MkdirAll("/vault"); err != nil {
		t.Fatal(err)
	}
	f.w = NewWorkspace(Options{
		FS:       f.fs,
		Clock:    f.clock,
		Root:     "/vault",
		Settings: func() settings.Settings { return f.prefs },
		StateDir: "/state",
	})
	if err := f.w.ScanVault(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.w.OnEvent(func(e Event) { f.events = append(f.events, e) })
	return f
}

func (f *fixture) open(p string) *Document {
	f.t.Helper()
	d, err := f.w.Open(p)
	if err != nil {
		f.t.Fatalf("open %s: %v", p, err)
	}
	return d
}

func (f *fixture) disk(p string) string {
	f.t.Helper()
	data, err := f.fs.ReadFile(p)
	if err != nil {
		f.t.Fatalf("read %s: %v", p, err)
	}
	return string(data)
}

func (f *fixture) write(p, content string) {
	f.t.Helper()
	if err := f.fs.WriteFile(p, []byte(content)); err != nil {
		f.t.Fatalf("write %s: %v", p, err)
	}
}

func (f *fixture) kinds(d *Document) []EventKind {
	var out []EventKind
	for _, e := range f.events {
		if e.Doc == d {
			out = append(out, e.Kind)
		}
	}
	return out
}

func (f *fixture) count(d *Document, kind EventKind) int {
	n := 0
	for _, k := range f.kinds(d) {
		if k == kind {
			n++
		}
	}
	return n
}

func insertAt(t *testing.T, d *Document, line, col int, text string) {
	t.Helper()
	p := buffer.Pos{Line: line, Col: col}
	if err := d.Apply([]buffer.Edit{{Range: buffer.Range{Start: p, End: p}, Text: text}}); err != nil {
		t.Fatal(err)
	}
}

func wantText(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got %q\nwant %q", what, got, want)
	}
}
