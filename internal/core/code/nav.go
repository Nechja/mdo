package code

import (
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
)

func IdentifierAt(line string, col int) (start, end int, ok bool) {
	col = min(max(col, 0), len(line))
	start, end = col, col
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(line[:start])
		if !IsIdentRune(r) {
			break
		}
		start -= size
	}
	for end < len(line) {
		r, size := utf8.DecodeRuneInString(line[end:])
		if !IsIdentRune(r) {
			break
		}
		end += size
	}
	if start == end {
		return 0, 0, false
	}
	first, _ := utf8.DecodeRuneInString(line[start:])
	if first >= '0' && first <= '9' {
		return 0, 0, false
	}
	return start, end, true
}

type Place struct {
	Path string
	Pos  buffer.Pos
}

const historyLimit = 100

type History struct {
	back    []Place
	forward []Place
}

func (h *History) Push(from Place) {
	if n := len(h.back); n > 0 && samePlace(h.back[n-1], from) {
		h.forward = h.forward[:0]
		return
	}
	h.back = append(h.back, from)
	if len(h.back) > historyLimit {
		h.back = h.back[len(h.back)-historyLimit:]
	}
	h.forward = h.forward[:0]
}

func samePlace(a, b Place) bool {
	return a.Path == b.Path && a.Pos.Line == b.Pos.Line
}

func (h *History) CanBack() bool    { return len(h.back) > 0 }
func (h *History) CanForward() bool { return len(h.forward) > 0 }

func (h *History) Back(current Place) (Place, bool) {
	if len(h.back) == 0 {
		return Place{}, false
	}
	to := h.back[len(h.back)-1]
	h.back = h.back[:len(h.back)-1]
	h.forward = append(h.forward, current)
	return to, true
}

func (h *History) Forward(current Place) (Place, bool) {
	if len(h.forward) == 0 {
		return Place{}, false
	}
	to := h.forward[len(h.forward)-1]
	h.forward = h.forward[:len(h.forward)-1]
	h.back = append(h.back, current)
	return to, true
}

func (h *History) Forget(path string) {
	keep := func(list []Place) []Place {
		out := list[:0]
		for _, p := range list {
			if p.Path != path {
				out = append(out, p)
			}
		}
		return out
	}
	h.back, h.forward = keep(h.back), keep(h.forward)
}

func (h *History) Rename(from, to string) {
	for _, list := range [][]Place{h.back, h.forward} {
		for i := range list {
			if list[i].Path == from {
				list[i].Path = to
			}
		}
	}
}
