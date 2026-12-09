package diagrams

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type queuedJob struct {
	work func() any
	done func(any)
}

type jobHost struct {
	plugin.Host
	queued  []queuedJob
	redraws int
}

func (*jobHost) Icons() icons.Set          { return icons.New(icons.KindUnicode) }
func (*jobHost) Theme() *theme.Theme       { return theme.NewRegistry().GetOrDefault(theme.DefaultID) }
func (*jobHost) CommandKeys(string) string { return "Alt+Shift+M" }
func (h *jobHost) Redraw()                 { h.redraws++ }
func (h *jobHost) Go(work func() any, done func(any)) {
	h.queued = append(h.queued, queuedJob{work, done})
}

func (h *jobHost) finish(t *testing.T) {
	t.Helper()
	if len(h.queued) == 0 {
		t.Fatalf("no layout job is running")
	}
	j := h.queued[0]
	h.queued = h.queued[1:]
	j.done(j.work())
}

func heavyBody(extra int) []string {
	body := []string{"flowchart TD"}
	for i := range 60 {
		body = append(body, fmt.Sprintf("    n%d --> n%d", i, i+1))
	}
	for i := range extra {
		body = append(body, fmt.Sprintf("    x%d --> n0", i))
	}
	return body
}

func TestTypingInALargeBlockKeepsOneLayoutRunningAndDropsSupersededResults(t *testing.T) {
	h := &jobHost{}
	p := New()
	p.h = h
	for typed := range 5 {
		p.previewFor(1, 4, heavyBody(typed), 80, previewMaxRows)
	}
	if len(h.queued) != 1 {
		t.Fatalf("%d layouts started for five keystrokes, want one running", len(h.queued))
	}
	h.finish(t)
	if _, ok := p.pictures.lookup(layoutJob{body: heavyBody(0), ascii: false, width: 80, height: previewMaxRows}.key()); ok {
		t.Fatalf("the superseded drawing was kept")
	}
	if h.redraws != 0 || len(h.queued) != 1 {
		t.Fatalf("after the first layout: %d redraws and %d jobs, want no redraw and the latest text queued", h.redraws, len(h.queued))
	}
	h.finish(t)
	latest := layoutJob{body: heavyBody(4), ascii: false, width: 80, height: previewMaxRows}.key()
	if _, ok := p.pictures.lookup(latest); !ok || h.redraws != 1 || len(h.queued) != 0 {
		t.Fatalf("the latest text was not drawn once: stored %v, %d redraws, %d jobs left", ok, h.redraws, len(h.queued))
	}
	if shown, ok := p.previewFor(1, 4, heavyBody(4), 80, previewMaxRows); !ok || shown.fitted == nil {
		t.Fatalf("the finished drawing is not shown")
	}
}

type bufferSource struct{ b *buffer.Buffer }

func (s bufferSource) Len() int          { return s.b.LineCount() }
func (s bufferSource) Line(i int) string { return s.b.Line(i) }

type fakeDoc struct {
	plugin.Document
	buf *buffer.Buffer
	md  *markdown.Cache
}

func (d *fakeDoc) ID() int                   { return 7 }
func (d *fakeDoc) Buffer() *buffer.Buffer    { return d.buf }
func (d *fakeDoc) Markdown() *markdown.Cache { return d.md }

func TestTypingOutsideADiagramReusesItsDecorations(t *testing.T) {
	source := "# Notes\n\n```mermaid\nflowchart LR\n    a --> b\n```\n\nText\n"
	buf := buffer.NewFromBytes([]byte(source), buffer.Options{})
	md := markdown.NewCache(bufferSource{buf})
	buf.OnChange(func(ch buffer.Change) { md.Invalidate(ch.FirstLine, ch.OldLastLine, ch.NewLastLine) })
	d := &fakeDoc{buf: buf, md: md}
	p := New()
	p.h = &jobHost{}
	before := p.decorate(d, 4)
	if len(before.Spans) == 0 {
		t.Fatalf("the diagram line is not highlighted")
	}
	end := strings.Count(source, "\n")
	if err := buf.ReplaceRange(buffer.Pos{Line: end - 1}, buffer.Pos{Line: end - 1}, "More "); err != nil {
		t.Fatal(err)
	}
	cache := p.decorCacheFor(d)
	after := p.decorate(d, 4)
	if len(cache.blocks) != 1 || cache.blocks[0] != cache.previous[reuseKey{2, cache.blocks[0].hash}] {
		t.Fatalf("the unchanged block was decorated again")
	}
	if &after.Spans[0] != &before.Spans[0] {
		t.Fatalf("the decorations of the unchanged block are new")
	}
	if err := buf.ReplaceRange(buffer.Pos{Line: 4, Col: 4}, buffer.Pos{Line: 4, Col: 4}, "c --> "); err != nil {
		t.Fatal(err)
	}
	if changed := p.decorate(d, 4); &changed.Spans[0] == &before.Spans[0] {
		t.Fatalf("an edited block kept its old decorations")
	}
}
