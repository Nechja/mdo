package draw

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

type Scrollbar struct {
	Total     int
	Visible   int
	Offset    int
	WheelStep int
}

const defaultWheelStep = 3

func (s Scrollbar) wheelStep() int {
	if s.WheelStep > 0 {
		return s.WheelStep
	}
	return defaultWheelStep
}

func (s Scrollbar) MaxOffset() int { return max(0, s.Total-s.Visible) }

func (s Scrollbar) Needed() bool { return s.Total > s.Visible && s.Visible > 0 }

func (s Scrollbar) Thumb(track int) (start, size int) {
	if track <= 0 {
		return 0, 0
	}
	if !s.Needed() {
		return 0, track
	}
	size = Clamp(track*s.Visible/s.Total, 1, track)
	free := track - size
	start = 0
	if maxOff := s.MaxOffset(); maxOff > 0 {
		start = (Clamp(s.Offset, 0, maxOff)*free + maxOff/2) / maxOff
	}
	return start, size
}

func (s Scrollbar) OffsetForThumb(track, thumbStart int) int {
	_, size := s.Thumb(track)
	free := track - size
	if free <= 0 {
		return 0
	}
	thumbStart = Clamp(thumbStart, 0, free)
	return (thumbStart*s.MaxOffset() + free/2) / free
}

func (s Scrollbar) Draw(c Canvas, r Rect, scrollTo func(offset int)) {
	if !s.Needed() {
		return
	}
	thumb := c.Style(theme.ScrollbarThumb).FG
	start, size := s.Thumb(r.H)
	for y := start; y < start+size; y++ {
		c.Set(r.X, r.Y+y, c.Icon(icons.ScrollThumb), 1, Style{FG: thumb, BG: c.Get(r.X, r.Y+y).Style.BG})
	}
	if scrollTo == nil {
		return
	}
	grab := -1
	c.OnMouse(r, func(e MouseEvent) {
		switch e.Action {
		case MousePress:
			if e.Button != ButtonLeft {
				return
			}
			switch {
			case e.Y < start:
				scrollTo(Clamp(s.Offset-s.Visible, 0, s.MaxOffset()))
			case e.Y >= start+size:
				scrollTo(Clamp(s.Offset+s.Visible, 0, s.MaxOffset()))
			default:
				grab = e.Y - start
			}
		case MouseDrag:
			if grab >= 0 {
				scrollTo(s.OffsetForThumb(r.H, e.Y-grab))
			}
		case MouseRelease:
			grab = -1
		case MouseWheel:
			scrollTo(Clamp(s.Offset+s.wheelStep()*e.WheelY, 0, s.MaxOffset()))
		}
	})
}
