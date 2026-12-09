package buffer

type Pos struct {
	Line, Col int
}

func (p Pos) Compare(q Pos) int {
	switch {
	case p.Line != q.Line:
		if p.Line < q.Line {
			return -1
		}
		return 1
	case p.Col != q.Col:
		if p.Col < q.Col {
			return -1
		}
		return 1
	}
	return 0
}

func (p Pos) Before(q Pos) bool { return p.Compare(q) < 0 }

type Range struct {
	Start, End Pos
}

func (r Range) Empty() bool { return r.Start == r.End }

func (r Range) Contains(p Pos) bool {
	return !p.Before(r.Start) && p.Before(r.End)
}

type Selection struct {
	Anchor, Head Pos
}

func (s Selection) Empty() bool { return s.Anchor == s.Head }

func (s Selection) Range() Range {
	if s.Head.Before(s.Anchor) {
		return Range{s.Head, s.Anchor}
	}
	return Range{s.Anchor, s.Head}
}

func advance(start Pos, text string) Pos {
	last := -1
	n := 0
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			n++
			last = i
		}
	}
	if n == 0 {
		return Pos{start.Line, start.Col + len(text)}
	}
	return Pos{start.Line + n, len(text) - last - 1}
}

func adjust(p, start, oldEnd, newEnd Pos, pushAtStart bool) Pos {
	if p.Before(start) || (p == start && !(pushAtStart && start == oldEnd)) {
		return p
	}
	if p.Before(oldEnd) {
		return newEnd
	}
	if p.Line == oldEnd.Line {
		return Pos{newEnd.Line, newEnd.Col + p.Col - oldEnd.Col}
	}
	return Pos{p.Line + newEnd.Line - oldEnd.Line, p.Col}
}
