package plugin

import (
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
)

type cacheDoc struct {
	id   int
	path string
	buf  *buffer.Buffer
}

func (d *cacheDoc) ID() int                               { return d.id }
func (d *cacheDoc) Path() string                          { return d.path }
func (d *cacheDoc) Name() string                          { return d.path }
func (d *cacheDoc) Untitled() bool                        { return false }
func (d *cacheDoc) Modified() bool                        { return false }
func (d *cacheDoc) Buffer() *buffer.Buffer                { return d.buf }
func (d *cacheDoc) Markdown() *markdown.Cache             { return nil }
func (d *cacheDoc) Apply([]buffer.Edit) error             { return nil }
func (d *cacheDoc) ReplaceLines(int, int, []string) error { return nil }

func countingDecorator(r *Registry, owner string) *int {
	calls := 0
	r.AddDecorator(owner, func(Document, int) LineDecorations {
		calls++
		return LineDecorations{Gutter: []GutterMark{{Glyph: "x"}}}
	})
	return &calls
}

func newCacheDoc(id int) *cacheDoc {
	return &cacheDoc{id: id, path: "a.md", buf: buffer.NewFromBytes([]byte("one\ntwo\nthree\n"), buffer.Options{})}
}

func TestDecorationsAreReusedUntilSomethingCanChangeThem(t *testing.T) {
	r := NewRegistry()
	calls := countingDecorator(r, "p")
	d := newCacheDoc(1)
	expect := func(step string, want int) {
		t.Helper()
		r.Decorate(d, 0)
		r.Decorate(d, 1)
		if *calls != want {
			t.Fatalf("%s: decorator ran %d times, want %d", step, *calls, want)
		}
	}
	expect("first pass", 2)
	expect("unchanged", 2)
	d.buf.InsertText("x")
	expect("buffer edit", 4)
	expect("after edit unchanged", 4)
	d.buf.MoveTo(buffer.Pos{Line: 2}, false)
	expect("cursor move", 6)
	d.path = "b.md"
	expect("rename", 8)
	r.InvalidateDecorations()
	expect("explicit invalidation", 10)
	r.Guard("p", func() {})
	expect("plugin code ran", 12)
	r.NotifySettings(settings.Settings{})
	expect("settings without listeners", 14)
	r.NotifyCursor(d)
	expect("cursor notification", 16)
	countingDecorator(r, "q")
	expect("decorator added", 18)
	r.Disable("q")
	expect("decorator removed", 20)
}

func TestGuardDuringDrawDoesNotInvalidateButEventsStillDo(t *testing.T) {
	r := NewRegistry()
	calls := countingDecorator(r, "p")
	d := newCacheDoc(1)
	r.Decorate(d, 0)
	r.BeginDraw()
	r.Guard("p", func() {})
	r.Decorate(d, 0)
	if *calls != 1 {
		t.Fatalf("drawing guard invalidated: %d calls", *calls)
	}
	r.NotifyTheme(nil)
	r.Decorate(d, 0)
	r.EndDraw()
	if *calls != 2 {
		t.Fatalf("theme notification during draw did not invalidate: %d calls", *calls)
	}
	r.Guard("p", func() {})
	r.Decorate(d, 0)
	if *calls != 3 {
		t.Fatalf("guard after draw did not invalidate: %d calls", *calls)
	}
}

func TestDecorationsAreCachedPerDocument(t *testing.T) {
	r := NewRegistry()
	calls := countingDecorator(r, "p")
	a, b := newCacheDoc(1), newCacheDoc(2)
	for range 3 {
		r.Decorate(a, 0)
		r.Decorate(b, 0)
	}
	if *calls != 2 {
		t.Fatalf("decorator ran %d times, want 2", *calls)
	}
}

func TestDecorationsFromAPassThatChangedStateAreNotCached(t *testing.T) {
	r := NewRegistry()
	calls := 0
	r.AddDecorator("p", func(Document, int) LineDecorations {
		calls++
		r.Guard("p", func() {})
		return LineDecorations{}
	})
	d := newCacheDoc(1)
	r.Decorate(d, 0)
	r.Decorate(d, 0)
	if calls != 2 {
		t.Fatalf("decorator ran %d times, want 2", calls)
	}
}

func TestDecoratorDisabledMidPassDoesNotSkipOthers(t *testing.T) {
	r := NewRegistry()
	r.AddDecorator("a", func(Document, int) LineDecorations { panic("boom") })
	r.AddDecorator("b", func(Document, int) LineDecorations {
		return LineDecorations{Gutter: []GutterMark{{Glyph: "b"}}}
	})
	r.AddDecorator("c", func(Document, int) LineDecorations {
		return LineDecorations{Gutter: []GutterMark{{Glyph: "c"}}}
	})
	got := r.Decorate(newCacheDoc(1), 0).Gutter
	if len(got) != 2 || got[0].Glyph != "b" || got[1].Glyph != "c" {
		t.Fatalf("gutter = %+v", got)
	}
	if again := r.Decorate(newCacheDoc(1), 0).Gutter; len(again) != 2 {
		t.Fatalf("second pass gutter = %+v", again)
	}
}
