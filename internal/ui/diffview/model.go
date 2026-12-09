package diffview

import (
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
)

type kind uint8

const (
	context kind = iota
	deleted
	inserted
	filler
	fold
)

type cell struct {
	kind     kind
	no       int
	text     string
	spans    []gitstate.Span
	from, to int
}

type row struct {
	kind         kind
	oldNo, newNo int
	text         string
	spans        []gitstate.Span
	left, right  cell
	hunk         int
	fold         int
	folded       int
	from, to     int
	cont         bool
}

type block struct {
	change           bool
	oldStart, oldEnd int
	newStart, newEnd int
	hunk             int
}

const (
	foldThreshold = 12
	foldContext   = 3
	tabWidth      = 4
)

type model struct {
	old, cur  []string
	plain     bool
	hunks     []gitstate.Hunk
	blocks    []block
	expanded  map[int]bool
	oldSpans  map[int][]gitstate.Span
	curSpans  map[int][]gitstate.Span
	spaceOnly []bool
}

func squeeze(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

func squeezeAll(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = squeeze(l)
	}
	return out
}

func sameIgnoringSpace(old, cur []string) bool {
	a, b := strings.Join(squeezeAll(old), ""), strings.Join(squeezeAll(cur), "")
	return a == b
}

func newModel(old, cur []string, plain, ignoreSpace bool) *model {
	m := &model{old: old, cur: cur, plain: plain, expanded: map[int]bool{}, oldSpans: map[int][]gitstate.Span{}, curSpans: map[int][]gitstate.Span{}}
	if plain {
		m.blocks = []block{{oldStart: 0, oldEnd: 0, newStart: 0, newEnd: len(cur), hunk: -1}}
		return m
	}
	if ignoreSpace {
		m.hunks = gitstate.DiffLines(squeezeAll(old), squeezeAll(cur))
	} else {
		m.hunks = gitstate.DiffLines(old, cur)
	}
	for _, h := range m.hunks {
		m.spaceOnly = append(m.spaceOnly, sameIgnoringSpace(old[h.OldStart:h.OldStart+h.OldCount], cur[h.NewStart:h.NewStart+h.NewCount]))
	}
	oi, ni := 0, 0
	for i, h := range m.hunks {
		if h.OldStart > oi {
			m.blocks = append(m.blocks, block{oldStart: oi, oldEnd: h.OldStart, newStart: ni, newEnd: h.NewStart, hunk: -1})
		}
		m.blocks = append(m.blocks, block{change: true, oldStart: h.OldStart, oldEnd: h.OldStart + h.OldCount, newStart: h.NewStart, newEnd: h.NewStart + h.NewCount, hunk: i})
		for k := 0; k < min(h.OldCount, h.NewCount); k++ {
			o, n := h.OldStart+k, h.NewStart+k
			if len(old[o])+len(cur[n]) > 4000 {
				continue
			}
			os, ns := gitstate.WordDiff(old[o], cur[n])
			m.oldSpans[o], m.curSpans[n] = os, ns
		}
		oi, ni = h.OldStart+h.OldCount, h.NewStart+h.NewCount
	}
	if oi < len(old) || ni < len(cur) {
		m.blocks = append(m.blocks, block{oldStart: oi, oldEnd: len(old), newStart: ni, newEnd: len(cur), hunk: -1})
	}
	return m
}

func (m *model) foldRange(bi int) (skipFrom, skipTo int, ok bool) {
	b := m.blocks[bi]
	if m.plain || b.change || m.expanded[bi] || len(m.hunks) == 0 {
		return 0, 0, false
	}
	lead, trail := foldContext, foldContext
	if bi == 0 {
		lead = 0
	}
	if bi == len(m.blocks)-1 {
		trail = 0
	}
	n := b.newEnd - b.newStart
	if n-lead-trail <= foldThreshold {
		return 0, 0, false
	}
	return lead, n - trail, true
}

func (m *model) rows(side bool) []row {
	var out []row
	for bi, b := range m.blocks {
		if !b.change {
			from, to, folded := m.foldRange(bi)
			for k := 0; k < b.newEnd-b.newStart; k++ {
				if folded && k == from {
					out = append(out, row{kind: fold, hunk: -1, fold: bi, folded: to - from})
				}
				if folded && k >= from && k < to {
					continue
				}
				o, n := b.oldStart+k, b.newStart+k
				r := row{kind: context, newNo: n + 1, text: m.cur[n], hunk: -1}
				if !m.plain {
					r.oldNo = o + 1
				}
				r.left = cell{kind: context, no: r.oldNo, text: r.text}
				r.right = cell{kind: context, no: r.newNo, text: r.text}
				out = append(out, r)
			}
			continue
		}
		oc, nc := b.oldEnd-b.oldStart, b.newEnd-b.newStart
		if side {
			for k := 0; k < max(oc, nc); k++ {
				r := row{kind: inserted, hunk: b.hunk, left: cell{kind: filler}, right: cell{kind: filler}}
				if k < oc {
					o := b.oldStart + k
					r.left = cell{kind: deleted, no: o + 1, text: m.old[o], spans: m.oldSpans[o]}
					r.kind, r.oldNo = deleted, o+1
				}
				if k < nc {
					n := b.newStart + k
					r.right = cell{kind: inserted, no: n + 1, text: m.cur[n], spans: m.curSpans[n]}
					r.newNo = n + 1
				}
				out = append(out, r)
			}
			continue
		}
		for k := 0; k < oc; k++ {
			o := b.oldStart + k
			out = append(out, row{kind: deleted, oldNo: o + 1, text: m.old[o], spans: m.oldSpans[o], hunk: b.hunk})
		}
		for k := 0; k < nc; k++ {
			n := b.newStart + k
			out = append(out, row{kind: inserted, newNo: n + 1, text: m.cur[n], spans: m.curSpans[n], hunk: b.hunk})
		}
	}
	return out
}

func hunkRows(rows []row, count int) []int {
	first := make([]int, count)
	for i := range first {
		first[i] = -1
	}
	for i, r := range rows {
		if r.hunk >= 0 && r.hunk < count && first[r.hunk] < 0 {
			first[r.hunk] = i
		}
	}
	return first
}

func step(current, count int, forward bool) int {
	if count == 0 {
		return -1
	}
	if current < 0 {
		if forward {
			return 0
		}
		return count - 1
	}
	if forward {
		return (current + 1) % count
	}
	return (current - 1 + count) % count
}

type piece struct {
	text  string
	col   int
	width int
	start int
	end   int
}

func wrapRanges(text string, width int) [][2]int {
	if width < 1 {
		return nil
	}
	var out [][2]int
	start, col, brk, brkCol := 0, 0, -1, 0
	buffer.EachCluster(text, func(s, e, w int) bool {
		if text[s:e] == "\t" {
			w = tabWidth - col%tabWidth
		}
		if col+w > width && s > start && text[s:e] != " " {
			cut := s
			if brk > start {
				cut, col = brk, col-brkCol
			} else {
				col = 0
			}
			out = append(out, [2]int{start, cut})
			start, brk = cut, -1
		}
		col += w
		if text[s:e] == " " {
			brk, brkCol = e, col
		}
		return true
	})
	if out == nil {
		return nil
	}
	return append(out, [2]int{start, len(text)})
}

func wrapRows(rows []row, side bool, inline, left, right int) []row {
	var out []row
	for _, r := range rows {
		if r.kind == fold {
			out = append(out, r)
			continue
		}
		if !side {
			parts := wrapRanges(r.text, inline)
			if parts == nil {
				out = append(out, r)
				continue
			}
			for i, rg := range parts {
				nr := r
				nr.from, nr.to = rg[0], rg[1]
				if i > 0 {
					nr.oldNo, nr.newNo, nr.cont = 0, 0, true
				}
				out = append(out, nr)
			}
			continue
		}
		lp, rp := wrapCell(r.left, left), wrapCell(r.right, right)
		n := max(len(lp), len(rp), 1)
		if n == 1 {
			out = append(out, r)
			continue
		}
		for i := range n {
			nr := r
			nr.left, nr.right = partOf(r.left, lp, i), partOf(r.right, rp, i)
			if i > 0 {
				nr.oldNo, nr.newNo, nr.cont = 0, 0, true
			}
			out = append(out, nr)
		}
	}
	return out
}

func wrapCell(c cell, width int) [][2]int {
	if c.kind == filler {
		return nil
	}
	return wrapRanges(c.text, width)
}

func partOf(c cell, parts [][2]int, i int) cell {
	switch {
	case c.kind == filler:
		return c
	case parts == nil && i == 0:
		return c
	case i < len(parts):
		c.from, c.to = parts[i][0], parts[i][1]
		if i > 0 {
			c.no = 0
		}
		return c
	}
	return cell{kind: c.kind}
}

func layoutText(text string, xoff, width int) []piece {
	var out []piece
	col := 0
	buffer.EachCluster(text, func(start, end, w int) bool {
		s := text[start:end]
		if s == "\t" {
			w = tabWidth - col%tabWidth
			s = ""
		}
		if col+w <= xoff {
			col += w
			return true
		}
		if col >= xoff+width {
			return false
		}
		vis := col - xoff
		switch {
		case s == "":
			for i := max(0, -vis); i < w && vis+i < width; i++ {
				out = append(out, piece{text: " ", col: vis + i, width: 1, start: start, end: end})
			}
		case vis < 0 || vis+w > width:
			for i := max(0, vis); i < min(vis+w, width); i++ {
				out = append(out, piece{text: " ", col: i, width: 1, start: start, end: end})
			}
		default:
			out = append(out, piece{text: s, col: vis, width: w, start: start, end: end})
		}
		col += w
		return true
	})
	return out
}

func inSpans(spans []gitstate.Span, start int) bool {
	for _, s := range spans {
		if start >= s.Start && start < s.End {
			return true
		}
	}
	return false
}
