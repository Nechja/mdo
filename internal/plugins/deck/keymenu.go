package deck

import "mdoffice/internal/plugin"

func (s *slidesPanel) KeyMenu() (x, y int, items []plugin.MenuItem) {
	d, st := s.document()
	if d == nil || st.count() == 0 {
		return 0, 0, nil
	}
	index := min(max(s.selected, 0), st.count()-1)
	s.selected = index
	s.reveal()
	return 1, index*s.entry - s.top, s.contextMenu(d, index)
}

func (s *slidesPanel) FocusChanged(focused bool) {
	d := s.p.h.ActiveDocument()
	if !focused || d == nil {
		return
	}
	s.selected = s.p.fresh(d).slideAt(d.Buffer().Cursor().Line)
}
