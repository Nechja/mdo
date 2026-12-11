package daily

import (
	"errors"

	"mdoffice/internal/plugin"
)

type TodayNote struct {
	Note
	Content string
	p       *Plugin
	carried carried
}

func Today(h plugin.Host) (TodayNote, error) {
	p := headless(h)
	day := p.today()
	n := p.noteFor(day)
	if n.Exists || n.Elsewhere {
		return TodayNote{Note: n}, nil
	}
	if err := p.checkWrite(n.File); err != nil {
		return TodayNote{}, err
	}
	content, _, cs, _ := p.render(day, n.File)
	return TodayNote{Note: n, Content: content, p: p, carried: cs}, nil
}

func (t TodayNote) MarkCarried() error {
	var errs []error
	for _, c := range t.carried {
		if _, err := t.p.markMoved(c); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
