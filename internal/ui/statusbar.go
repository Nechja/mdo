package ui

import (
	"sort"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
)

type shownSegment struct {
	text       string
	compact    string
	fit        func(width int) string
	style      draw.Style
	onClick    func()
	width      int
	narrow     int
	side       plugin.Side
	priority   int
	place      int
	shrinkable bool
}

const (
	statusFlexibleNumerator   = 2
	statusFlexibleDenominator = 3
	statusShrunkMinimum       = 7
)

func (m *Model) statusSegments(c draw.Canvas) []shownSegment {
	bar := c.Style(theme.StatusBar)
	owned := append(m.registry.StatusSegments(plugin.SideLeft), m.registry.StatusSegments(plugin.SideRight)...)
	owned = append(owned, m.activeViewStatus()...)
	owned = append(owned, m.conflictStatus()...)
	owned = append(owned, m.historyStatus()...)
	var out []shownSegment
	for _, o := range owned {
		seg := o.Segment
		if seg.Text == nil {
			continue
		}
		text := m.icons.Label(seg.Text())
		if text == "" {
			continue
		}
		st := bar
		if seg.HasRole {
			st = c.Style(seg.Role).Over(bar)
			if th, phase, ok := m.themeAnimFrame(); ok &&
				(seg.Role == theme.StatusMode || seg.Role == theme.StatusAccent) && st.BG.Set && st.FG.Set {
				bg, fg := th.AnimatedBadge(st.BG.Color, st.FG.Color, phase)
				st.BG, st.FG = draw.FromThemeColor(bg), draw.FromThemeColor(fg)
			}
		}
		shown := shownSegment{
			text: text, style: st, onClick: seg.OnClick,
			width: max(draw.TextWidth(text), draw.TextWidth(m.icons.Label(seg.Reserve))) + 2,
			side:  seg.Side, priority: seg.Priority, place: seg.Place(), shrinkable: seg.Shrinkable,
		}
		if seg.Fit != nil && !seg.Shrinkable {
			fit := seg.Fit
			shown.fit = func(width int) string { return m.icons.Label(fit(width)) }
		}
		if seg.Compact != nil && !seg.Shrinkable {
			if compact := m.icons.Label(seg.Compact()); compact != "" && draw.TextWidth(compact) < draw.TextWidth(text) {
				shown.compact, shown.narrow = compact, draw.TextWidth(compact)+2
			}
		}
		out = append(out, shown)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].priority != out[j].priority {
			return out[i].priority > out[j].priority
		}
		return out[i].side < out[j].side
	})
	return out
}

func fitGap(preferred, used, gaps, available int) int {
	if gaps <= 0 {
		return 0
	}
	for try := preferred; try > 0; try-- {
		if used+try*gaps <= available {
			return try
		}
	}
	return 0
}

func (m *Model) drawStatusBar(c draw.Canvas) {
	bar := c.Style(theme.StatusBar)
	c.Clear(bar)
	if c.Height() == 0 {
		return
	}
	segments := m.statusSegments(c)
	message := m.icons.Label(m.statusText())
	wanted := 0
	if message != "" {
		wanted = draw.TextWidth(message) + 2
	}
	demands := make([]statusDemand, len(segments))
	for i, seg := range segments {
		demands[i] = statusDemand{width: seg.width, narrow: seg.narrow, shrinkable: seg.shrinkable, fit: segmentFit(seg)}
	}
	messageWidth, widths := fitStatus(c.Width(), wanted, demands)
	used, leftCount, rightCount := measureStatusFit(segments, widths, messageWidth)
	gaps := max(0, leftCount-1) + max(0, rightCount-1)
	if messageWidth > 0 && leftCount > 0 {
		gaps++
	}
	gap := fitGap(m.density().statusGap, used, gaps, c.Width())
	x := m.drawStatusMessage(c, bar, message, messageWidth, leftCount, gap)
	x, rx := m.drawStatusSegments(c, x, gap, segments, widths)
	m.drawAmbientStrip(c, x+1, rx-x-2, bar.BG)
	m.sweepStatusBarRGB(c, bar.BG)
}

func measureStatusFit(segments []shownSegment, widths []int, messageWidth int) (used, leftCount, rightCount int) {
	used = messageWidth
	for i, w := range widths {
		if w == 0 {
			continue
		}
		used += w
		if segments[i].side == plugin.SideLeft {
			leftCount++
		} else {
			rightCount++
		}
	}
	return used, leftCount, rightCount
}

func (m *Model) drawStatusMessage(c draw.Canvas, bar draw.Style, message string, width, leftCount, gap int) int {
	if width <= 0 {
		return 0
	}
	st := c.Style(theme.StatusAccent).Over(bar)
	if th, phase, ok := m.themeAnimFrame(); ok && st.BG.Set && st.FG.Set {
		bg, fg := th.AnimatedBadge(st.BG.Color, st.FG.Color, phase)
		st.BG, st.FG = draw.FromThemeColor(bg), draw.FromThemeColor(fg)
	}
	c.Fill(draw.Rect{W: width, H: 1}, st)
	c.TextTruncated(1, 0, width-2, message, st)
	if leftCount > 0 {
		return width + gap
	}
	return width
}

func (m *Model) drawStatusSegments(c draw.Canvas, x, gap int, segments []shownSegment, widths []int) (leftEnd, rightStart int) {
	var right []int
	drawnLeft := 0
	for i, seg := range segments {
		w := widths[i]
		if w == 0 {
			continue
		}
		if seg.side == plugin.SideLeft {
			if drawnLeft > 0 {
				x += gap
			}
			m.drawSegment(c, x, w, seg)
			x += w
			drawnLeft++
			continue
		}
		right = append(right, i)
	}
	sort.SliceStable(right, func(a, b int) bool { return segments[right[a]].place > segments[right[b]].place })
	rx := c.Width()
	for idx, i := range right {
		if idx > 0 {
			rx -= gap
		}
		rx -= widths[i]
		m.drawSegment(c, rx, widths[i], segments[i])
	}
	return x, rx
}

type statusDemand struct {
	width      int
	narrow     int
	shrinkable bool
	fit        func(room int) int
}

func segmentFit(seg shownSegment) func(room int) int {
	if seg.fit == nil {
		return nil
	}
	return func(room int) int {
		text := seg.fit(room - 2)
		if w := draw.TextWidth(text); text != "" && w+2 <= room {
			return w + 2
		}
		return 0
	}
}

func fitStatus(budget, message int, byPriority []statusDemand) (messageWidth int, widths []int) {
	widths = make([]int, len(byPriority))
	flexible := message
	for _, d := range byPriority {
		if d.shrinkable {
			flexible += d.width
		}
	}
	rigid := budget - min(flexible, budget*statusFlexibleNumerator/statusFlexibleDenominator)
	used, dropped := 0, false
	for i, d := range byPriority {
		if d.shrinkable || (dropped && d.fit == nil) {
			continue
		}
		w := d.width
		if used+w > rigid && d.narrow > 0 {
			w = d.narrow
		}
		if used+w > rigid && d.fit != nil {
			w = d.fit(rigid - used)
		}
		if w == 0 || used+w > rigid {
			dropped = true
			continue
		}
		widths[i] = w
		used += w
	}
	left := budget - used
	messageWidth = max(0, min(message, left))
	left -= messageWidth
	for i, d := range byPriority {
		if !d.shrinkable {
			continue
		}
		w := min(d.width, left)
		if w < d.width && w < statusShrunkMinimum {
			continue
		}
		widths[i] = w
		left -= w
	}
	return messageWidth, widths
}

func (m *Model) drawSegment(c draw.Canvas, x, w int, seg shownSegment) {
	c.Fill(draw.Rect{X: x, W: w, H: 1}, seg.style)
	text := seg.text
	switch {
	case w >= seg.width:
	case seg.narrow > 0 && w == seg.narrow:
		text = seg.compact
	case seg.fit != nil:
		if fitted := seg.fit(w - 2); fitted != "" {
			text = fitted
		}
	}
	c.Text(x+1, 0, m.truncateKeepingDirtyMark(text, w-2), seg.style)
	if seg.onClick == nil {
		return
	}
	c.OnMouse(draw.Rect{X: x, W: w, H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			seg.onClick()
		}
	})
}

func (m *Model) truncateKeepingDirtyMark(text string, width int) string {
	if draw.TextWidth(text) <= width {
		return text
	}
	ellipsis := m.icons.Glyph(icons.Ellipsis)
	mark := " " + m.icons.Glyph(icons.Dirty)
	name, dirty := strings.CutSuffix(text, mark)
	if !dirty || width < draw.TextWidth(mark)+draw.TextWidth(ellipsis)+1 {
		return truncateStatus(text, width, ellipsis)
	}
	return truncateStatus(name, width-draw.TextWidth(mark), ellipsis) + mark
}

func truncateStatus(text string, width int, ellipsis string) string {
	if strings.Contains(text, " / ") {
		return draw.Truncate(text, width, ellipsis)
	}
	return draw.TruncatePath(text, width, ellipsis)
}

func (m *Model) statusText() string {
	var parts []string
	if len(m.pendingKeys) > 0 {
		parts = append(parts, keys.Display(strings.Join(m.pendingKeys, " "))+" "+m.icons.Glyph(icons.Ellipsis))
	}
	if len(m.busy) > 0 {
		parts = append(parts, m.icons.SpinnerFrame(m.spinnerTick)+" "+m.busy[len(m.busy)-1].label)
	}
	if m.status.text != "" && m.now().Before(m.status.expires) {
		parts = append(parts, m.status.text)
	}
	return strings.Join(parts, "  ")
}

func (m *Model) activeViewStatus() []plugin.OwnedSegment {
	t := m.currentTab()
	if t == nil || t.view == nil {
		return nil
	}
	provider, ok := t.view.(plugin.StatusProvider)
	if !ok {
		return nil
	}
	var segments []plugin.StatusSegment
	m.registry.Guard(t.viewOwner, func() { segments = provider.StatusSegments() })
	out := make([]plugin.OwnedSegment, len(segments))
	for i, s := range segments {
		out[i] = plugin.OwnedSegment{Owner: t.viewOwner, Segment: m.hostFor(t.viewOwner).guardSegment(s)}
	}
	return out
}
