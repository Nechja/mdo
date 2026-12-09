package code

type LineEdit struct {
	Whole   bool
	First   int
	OldLast int
	Lines   []string
}

type DirtyLines struct {
	set           bool
	lo, oldHi, hi int
}

func (d *DirtyLines) Add(first, oldLast, newLast int) {
	if !d.set {
		*d = DirtyLines{set: true, lo: first, oldHi: oldLast, hi: newLast}
		return
	}
	delta := newLast - oldLast
	if d.hi < oldLast {
		d.oldHi += oldLast - d.hi
	}
	d.hi = max(d.hi, oldLast) + delta
	d.lo = min(d.lo, first)
}

func (d *DirtyLines) Pending() bool { return d.set }

func (d *DirtyLines) Take(count int, line func(int) string) LineEdit {
	if !d.set {
		return LineEdit{}
	}
	e := LineEdit{First: d.lo, OldLast: d.oldHi}
	for i := d.lo; i <= min(d.hi, count-1); i++ {
		e.Lines = append(e.Lines, line(i))
	}
	*d = DirtyLines{}
	return e
}

func ApplyLineEdit(lines []string, e LineEdit) []string {
	if e.Whole {
		return append([]string(nil), e.Lines...)
	}
	first, last := min(e.First, len(lines)), min(e.OldLast+1, len(lines))
	out := make([]string, 0, len(lines)-(last-first)+len(e.Lines))
	out = append(out, lines[:first]...)
	out = append(out, e.Lines...)
	return append(out, lines[last:]...)
}
