package draw

type MouseAction uint8

const (
	MousePress MouseAction = iota
	MouseRelease
	MouseDrag
	MouseHover
	MouseWheel
	MouseLeave
)

type MouseButton uint8

const (
	ButtonNone MouseButton = iota
	ButtonLeft
	ButtonMiddle
	ButtonRight
)

type MouseEvent struct {
	X, Y             int
	Action           MouseAction
	Button           MouseButton
	Clicks           int
	WheelX, WheelY   int
	Shift, Alt, Ctrl bool
	ScreenX, ScreenY int
}

type MouseHandler func(e MouseEvent)

type zone struct {
	rect    Rect
	handler MouseHandler
}

type Zones struct {
	list     []zone
	captured *zone
	hovered  *zone
	observer func(MouseEvent)
}

func (z *Zones) Observe(fn func(MouseEvent)) { z.observer = fn }

func (z *Zones) reset(list []zone) {
	clear(z.list)
	z.list = append(z.list[:0], list...)
}

func (z *Zones) at(x, y int) *zone {
	for i := len(z.list) - 1; i >= 0; i-- {
		if z.list[i].rect.Contains(x, y) {
			if z.list[i].handler == nil {
				return nil
			}
			return &z.list[i]
		}
	}
	return nil
}

func (z *Zones) deliver(target *zone, e MouseEvent) {
	if z.observer != nil {
		z.observer(e)
	}
	e.ScreenX, e.ScreenY = e.X, e.Y
	e.X -= target.rect.X
	e.Y -= target.rect.Y
	target.handler(e)
}

func (z *Zones) Dispatch(e MouseEvent) bool {
	switch e.Action {
	case MousePress:
		target := z.at(e.X, e.Y)
		if target == nil {
			z.captured = nil
			return false
		}
		copied := *target
		z.captured = &copied
		z.deliver(&copied, e)
		return true
	case MouseDrag, MouseRelease:
		if z.captured == nil {
			return false
		}
		target := z.captured
		if e.Action == MouseRelease {
			z.captured = nil
		}
		z.deliver(target, e)
		return true
	case MouseHover:
		target := z.at(e.X, e.Y)
		if z.hovered != nil && (target == nil || target.rect != z.hovered.rect) {
			leave := e
			leave.Action = MouseLeave
			z.deliver(z.hovered, leave)
			z.hovered = nil
		}
		if target == nil {
			return false
		}
		copied := *target
		z.hovered = &copied
		z.deliver(&copied, e)
		return true
	default:
		target := z.at(e.X, e.Y)
		if target == nil {
			return false
		}
		z.deliver(target, e)
		return true
	}
}

func (z *Zones) Capturing() bool { return z.captured != nil }
