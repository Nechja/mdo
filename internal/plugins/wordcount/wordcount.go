package wordcount

import (
	"fmt"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

const (
	ID                 = "wordcount"
	smallDocument      = 2000
	smallDocumentBytes = 64 << 10
)

type Plugin struct {
	h        plugin.Host
	stats    markdown.Stats
	counted  bool
	docID    int
	counting bool
	recount  func()
	saveSoon func()
	known    map[int]markdown.Stats
	tally    tally
}

func New() *Plugin { return &Plugin{known: map[int]markdown.Stats{}, tally: newTally()} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Word Count", Description: "Words, characters and reading time in the status bar"}
}

type bufferSource struct{ b *buffer.Buffer }

func (s bufferSource) Len() int          { return s.b.LineCount() }
func (s bufferSource) Line(i int) string { return s.b.Line(i) }

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.recount = h.Debounce(250*time.Millisecond, p.count)
	p.saveSoon = h.Debounce(2*time.Second, p.saveTally)
	p.declareOptions()
	h.AddDocumentListener(func(e plugin.DocumentEvent) {
		switch e.Kind {
		case plugin.DocumentActivated, plugin.DocumentOpened:
			p.count()
		case plugin.DocumentChanged:
			p.recount()
		case plugin.DocumentClosed:
			delete(p.known, e.Doc.ID())
			p.tally.closed(e.Doc.ID())
			if e.Doc.ID() == p.docID {
				p.counted = false
			}
		}
	})
	h.AddCommand(plugin.Command{
		ID: "wordcount.show", Title: "Document Statistics", Category: "Tools",
		Keywords: []string{"word count", "words", "goal", "characters", "reading time"},
		Enabled:  func() bool { return h.ActiveDocument() != nil },
		Run:      p.show,
	})
	h.AddMenuItems(plugin.MenuTools, 50, plugin.CommandItem("wordcount.show"))
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "wordcount.words", Side: plugin.SideRight, Priority: plugin.StatusPriorityWordCount,
		Text: func() string {
			d := h.ActiveDocument()
			switch {
			case d == nil || h.ActiveViewID(d) != "":
				return ""
			case !d.Markdown().IsMarkdown() && d.Markdown().Language() != markdown.LanguageText:
				return ""
			case !p.counted || d.ID() != p.docID:
				return "… words"
			}
			return plural(p.stats.Words, "word")
		},
		OnClick: p.show,
		Zen:     true,
	})
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "wordcount.goal", Side: plugin.SideRight, Priority: plugin.StatusPriorityWordCount - 1,
		Text: p.goalText, Compact: p.goalCompact, OnClick: p.show, Zen: true,
	})
	h.AddQuitHook(func(done func()) {
		p.saveTally()
		done()
	})
}

func (p *Plugin) count() {
	d := p.h.ActiveDocument()
	if d == nil {
		p.counted = false
		return
	}
	b := d.Buffer()
	if d.ID() != p.docID {
		p.docID = d.ID()
		p.stats, p.counted = p.known[d.ID()]
	}
	if small(b) {
		p.countNow(d)
		return
	}
	if p.counting {
		return
	}
	p.counting = true
	id, version := d.ID(), b.Version()
	lines := make(markdown.Lines, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	plugin.Async(p.h, func() (markdown.Stats, error) { return markdown.Count(lines), nil }, func(stats markdown.Stats, _ error) {
		p.counting = false
		active := p.h.ActiveDocument()
		if active == nil || active.ID() != id || active.Buffer().Version() != version {
			p.recount()
			return
		}
		p.stats, p.counted = stats, true
		p.known[id] = stats
		p.recordCount(id, stats.Words)
		p.h.Redraw()
	})
}

func (p *Plugin) countNow(d plugin.Document) {
	p.stats = markdown.Count(bufferSource{d.Buffer()})
	p.docID, p.counted = d.ID(), true
	p.known[d.ID()] = p.stats
	p.recordCount(d.ID(), p.stats.Words)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func readingTime(d time.Duration) string {
	minutes := int(d.Round(time.Minute) / time.Minute)
	if minutes < 1 {
		return "under a minute"
	}
	return plural(minutes, "minute")
}

func (p *Plugin) show() {
	d := p.h.ActiveDocument()
	if d == nil {
		return
	}
	p.countNow(d)
	s := p.stats
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Statistics: " + d.Name(),
		Message: fmt.Sprintf("Words: %d\nCharacters: %d\nCharacters without spaces: %d\nLines: %d\nReading time: %s",
			s.Words, s.Chars, s.CharsNoSpaces, d.Buffer().LineCount(), readingTime(s.ReadingTime)),
	})
}

func small(b interface {
	LineCount() int
	Line(i int) string
}) bool {
	if b.LineCount() > smallDocument {
		return false
	}
	size := 0
	for i := range b.LineCount() {
		if size += len(b.Line(i)); size > smallDocumentBytes {
			return false
		}
	}
	return true
}
