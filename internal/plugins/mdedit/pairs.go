package mdedit

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const autoPairOption = "auto_pair"

var wrapPairs = map[string]string{"(": ")", "[": "]", "{": "}", "`": "`", "*": "*", "_": "_", `"`: `"`}

var codeWrapPairs = map[string]string{"(": ")", "[": "]", "{": "}", `"`: `"`, "'": "'"}

var closePairs = map[string]string{"(": ")", "[": "]", "{": "}", "`": "`"}

const closers = ")]}"

type pendingCloser struct {
	docID   int
	line    int
	fromEnd int
	closer  string
}

type pairState struct {
	enabled bool
	pending []pendingCloser
}

func (s *pairState) forget(d plugin.Document) {
	s.pending = slices.DeleteFunc(s.pending, func(c pendingCloser) bool { return c.docID == d.ID() })
}

func (s *pairState) cursorMoved(d plugin.Document) {
	if len(s.pending) == 0 {
		return
	}
	cur := d.Buffer().Cursor()
	line := d.Buffer().Line(cur.Line)
	kept := s.pending[:0]
	for _, c := range s.pending {
		at := len(line) - c.fromEnd
		if c.docID == d.ID() && c.line == cur.Line && !d.Buffer().HasSelection() && at >= cur.Col && strings.HasPrefix(line[min(at, len(line)):], c.closer) {
			kept = append(kept, c)
		}
	}
	s.pending = kept
}

func (s *pairState) pendingAt(d plugin.Document, cur buffer.Pos, closer string) bool {
	line := d.Buffer().Line(cur.Line)
	for _, c := range s.pending {
		if c.docID == d.ID() && c.line == cur.Line && c.closer == closer && len(line)-c.fromEnd == cur.Col {
			return true
		}
	}
	return false
}

func optionBool(value any, ok bool, fallback bool) bool {
	if on, isBool := value.(bool); ok && isBool {
		return on
	}
	return fallback
}

func (p *Plugin) registerPairs() {
	readOption := func() {
		value, ok := p.h.Option(autoPairOption)
		p.pairs.enabled = optionBool(value, ok, true)
	}
	readOption()
	p.h.AddSettingsListener(func(settings.Settings) { readOption() })
	p.h.AddTextInputObserver(p.closePair)
	p.h.AddCommand(plugin.Command{
		ID: "mdedit.toggle-auto-pair", Title: "Auto-Pair Brackets and Quotes", Category: "Format",
		Checked: func() bool { return p.pairs.enabled },
		Run: func() {
			p.pairs.enabled = !p.pairs.enabled
			p.pairs.pending = nil
			p.report("Settings", p.h.SetOption(autoPairOption, p.pairs.enabled))
		},
	})
}

func (p *Plugin) typed(d plugin.Document, text string) bool {
	if !p.pairs.enabled {
		return false
	}
	b := d.Buffer()
	if b.HasSelection() {
		return p.wrapSelection(d, text)
	}
	cur := b.Cursor()
	line := b.Line(cur.Line)
	if strings.HasPrefix(line[cur.Col:], text) && p.pairs.pendingAt(d, cur, text) {
		b.MoveTo(buffer.Pos{Line: cur.Line, Col: cur.Col + len(text)}, false)
		p.reveal(d)
		return true
	}
	return false
}

func (p *Plugin) wrapSelection(d plugin.Document, open string) bool {
	pairs := wrapPairs
	if !prose(d) {
		pairs = codeWrapPairs
	}
	closing, ok := pairs[open]
	if !ok {
		return false
	}
	b := d.Buffer()
	sel := b.Selection()
	r := sel.Range()
	shift := func(pos buffer.Pos) buffer.Pos {
		if pos.Line == r.Start.Line {
			pos.Col += len(open)
		}
		return pos
	}
	return p.apply(d, []buffer.Edit{
		{Range: buffer.Range{Start: r.Start, End: r.Start}, Text: open},
		{Range: buffer.Range{Start: r.End, End: r.End}, Text: closing},
	}, buffer.Selection{Anchor: shift(sel.Anchor), Head: shift(sel.Head)})
}

func closeAllowed(line string, col int, open string) bool {
	after := line[col:]
	if after != "" {
		next, _ := utf8.DecodeRuneInString(after)
		if !unicode.IsSpace(next) && !strings.ContainsRune(closers, next) {
			return false
		}
	}
	if open != "`" {
		return true
	}
	before := line[:col-len(open)]
	if before == "" {
		return true
	}
	prev, _ := utf8.DecodeLastRuneInString(before)
	return prev != '`' && !unicode.IsLetter(prev) && !unicode.IsDigit(prev)
}

func (p *Plugin) closePair(d plugin.Document, text string) {
	closing, ok := closePairs[text]
	if !ok || !p.pairs.enabled {
		return
	}
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	if b.HasSelection() || cur.Col < len(text) || line[cur.Col-len(text):cur.Col] != text || !closeAllowed(line, cur.Col, text) {
		return
	}
	if text == "`" && structural(d, cur.Line) {
		return
	}
	b.Type(closing)
	b.MoveTo(cur, false)
	p.pairs.pending = append(p.pairs.pending, pendingCloser{docID: d.ID(), line: cur.Line, fromEnd: len(b.Line(cur.Line)) - cur.Col, closer: closing})
}

func (p *Plugin) backspacePair(d plugin.Document) bool {
	if !p.pairs.enabled {
		return false
	}
	b := d.Buffer()
	cur := b.Cursor()
	line := b.Line(cur.Line)
	if b.HasSelection() || cur.Col == 0 || cur.Col >= len(line) {
		return false
	}
	closing, ok := closePairs[line[cur.Col-1:cur.Col]]
	if !ok || !strings.HasPrefix(line[cur.Col:], closing) || !p.pairs.pendingAt(d, cur, closing) {
		return false
	}
	start := buffer.Pos{Line: cur.Line, Col: cur.Col - 1}
	return p.apply(d, []buffer.Edit{{Range: buffer.Range{Start: start, End: buffer.Pos{Line: cur.Line, Col: cur.Col + len(closing)}}}}, caret(start))
}
