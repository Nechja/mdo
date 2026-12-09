package layout

type Options struct {
	Compact       bool
	ASCII         bool
	MaxLabelWidth int
}

func (o Options) labelLimit() int {
	if o.MaxLabelWidth <= 0 {
		return 24
	}
	return max(4, o.MaxLabelWidth)
}

type spacing struct {
	orderGap    int
	rankGap     int
	approach    int
	leave       int
	framePadX   int
	framePadY   int
	labelPad    int
	edgeLabelHz int
}

func spacingFor(o Options, horizontal bool) spacing {
	s := spacing{approach: 2, leave: 1, framePadX: 3, framePadY: 2, labelPad: 1}
	switch {
	case horizontal && o.Compact:
		s.orderGap, s.rankGap = 1, 4
	case horizontal:
		s.orderGap, s.rankGap = 2, 6
	case o.Compact:
		s.orderGap, s.rankGap, s.leave, s.approach = 3, 2, 0, 1
	default:
		s.orderGap, s.rankGap, s.leave, s.approach = 4, 2, 0, 1
	}
	return s
}
