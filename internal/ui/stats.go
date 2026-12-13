package ui

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

const (
	statsHistoryLen = 18
	statsRenderLen  = 16
	statsHUDWidth   = 32
	statsHUDHeight  = 9
)

type perfStats struct {
	initialized   bool
	samples       uint64
	lastSampleAt  time.Time
	heapAlloc     uint64
	heapSys       uint64
	peakHeap      uint64
	totalAlloc    uint64
	allocRateBPS  float64
	numGC         uint32
	lastGCPause   time.Duration
	goroutines    int
	baseGoroutine int

	history    [statsHistoryLen]uint64
	historyLen int
	historyPos int

	lastRender time.Duration
	renders    [statsRenderLen]time.Duration
	renderLen  int
	renderPos  int
}

func (p *perfStats) sample(now time.Time) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	g := runtime.NumGoroutine()

	if p.initialized && !p.lastSampleAt.IsZero() {
		if dt := now.Sub(p.lastSampleAt).Seconds(); dt > 0 && ms.TotalAlloc >= p.totalAlloc {
			p.allocRateBPS = float64(ms.TotalAlloc-p.totalAlloc) / dt
		}
	} else {
		p.initialized = true
		p.baseGoroutine = g
	}

	p.samples++
	p.lastSampleAt = now
	p.heapAlloc = ms.HeapAlloc
	p.heapSys = ms.HeapSys
	if ms.HeapAlloc > p.peakHeap {
		p.peakHeap = ms.HeapAlloc
	}
	p.totalAlloc = ms.TotalAlloc
	p.numGC = ms.NumGC
	if ms.NumGC > 0 {
		idx := (ms.NumGC + 255) % 256
		p.lastGCPause = time.Duration(ms.PauseNs[idx])
	}
	p.goroutines = g

	p.history[p.historyPos] = ms.HeapAlloc
	p.historyPos = (p.historyPos + 1) % statsHistoryLen
	if p.historyLen < statsHistoryLen {
		p.historyLen++
	}
}

func (p *perfStats) noteRender(d time.Duration) {
	p.lastRender = d
	p.renders[p.renderPos] = d
	p.renderPos = (p.renderPos + 1) % statsRenderLen
	if p.renderLen < statsRenderLen {
		p.renderLen++
	}
}

func (p *perfStats) avgRender() time.Duration {
	if p.renderLen == 0 {
		return 0
	}
	var sum time.Duration
	for i := range p.renderLen {
		sum += p.renders[i]
	}
	return sum / time.Duration(p.renderLen)
}

func (p *perfStats) sparkline(ascii bool) string {
	if p.historyLen == 0 {
		return "-"
	}
	bars := []rune("▁▂▃▄▅▆▇█")
	if ascii {
		bars = []rune("._-=+*#%")
	}
	start := (p.historyPos - p.historyLen + statsHistoryLen) % statsHistoryLen
	minV, maxV := p.history[start], p.history[start]
	for i := range p.historyLen {
		v := p.history[(start+i)%statsHistoryLen]
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	var b strings.Builder
	b.Grow(p.historyLen * 3)
	span := maxV - minV
	for i := range p.historyLen {
		v := p.history[(start+i)%statsHistoryLen]
		level := 0
		if span > 0 {
			level = int(((v - minV) * uint64(len(bars)-1)) / span)
		} else if v > 0 {
			level = len(bars) / 2
		}
		b.WriteRune(bars[level])
	}
	return b.String()
}

func formatBytesShort(b uint64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.0fK", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%dB", b)
	}
}

func formatDurationShort(d time.Duration) string {
	switch {
	case d >= time.Second:
		return fmt.Sprintf("%.2fs", d.Seconds())
	case d >= time.Millisecond:
		return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond))
	case d >= time.Microsecond:
		return fmt.Sprintf("%dµs", d/time.Microsecond)
	default:
		return fmt.Sprintf("%dns", d.Nanoseconds())
	}
}

func (m *Model) statsHUDRect() (draw.Rect, bool) {
	area := m.layout.document
	if area.Empty() {
		area = m.layout.screen
	}
	if area.W < statsHUDWidth+2 || area.H < statsHUDHeight+1 {
		return draw.Rect{}, false
	}
	return draw.Rect{
		X: area.X + area.W - statsHUDWidth - 1,
		Y: area.Y,
		W: statsHUDWidth,
		H: statsHUDHeight,
	}, true
}

const (
	statsWarnAllocRateBPS   = 10 * (1 << 20)
	statsWarnGoroutineDelta = 10
	statsWarnRenderDuration = 16 * time.Millisecond
)

type statsStyles struct {
	bg     draw.Style
	border draw.Style
	title  draw.Style
	muted  draw.Style
	warn   draw.Style
}

func (m *Model) drawStatsHUD(c draw.Canvas) {
	if !m.settings.UI.ShowStats {
		return
	}
	if !m.perf.initialized {
		m.perf.sample(m.now())
	}
	r, ok := m.statsHUDRect()
	if !ok {
		return
	}
	st := statsStyles{
		bg:     c.Style(theme.Dialog),
		border: c.StyleOn(theme.DialogBorder, theme.Dialog),
		title:  c.StyleOn(theme.DialogTitle, theme.Dialog),
		muted:  c.StyleOn(theme.TextMuted, theme.Dialog),
		warn:   c.StyleOn(theme.DiagWarning, theme.Dialog),
	}
	c.Shadow(r, c.Style(theme.DialogShadow))
	c.Fill(r, st.bg)
	c.Box(r, st.border)
	c.BlockMouse(r)

	m.drawStatsHeader(c, r, st)
	m.drawStatsMetrics(c, r, st)
}

func (m *Model) drawStatsHeader(c draw.Canvas, r draw.Rect, st statsStyles) {
	c.Text(r.X+2, r.Y, " Stats ", st.title)
	gcLabel := "[GC]"
	closeLabel := "[×]"
	if m.icons.Kind() == icons.KindASCII {
		closeLabel = "[x]"
	}
	closeW := draw.TextWidth(closeLabel)
	closeX := r.X + r.W - closeW - 2
	gcX := closeX - len(gcLabel) - 1

	c.Text(gcX, r.Y, gcLabel, st.title)
	c.OnMouse(draw.Rect{X: gcX, Y: r.Y, W: len(gcLabel), H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			runtime.GC()
			m.perf.sample(m.now())
			m.dirty = true
		}
	})

	c.Text(closeX, r.Y, closeLabel, st.muted)
	c.OnMouse(draw.Rect{X: closeX, Y: r.Y, W: closeW, H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			_ = m.updateSettings(func(s *settings.Settings) { s.UI.ShowStats = false })
		}
	})
}

func (m *Model) drawStatsMetrics(c draw.Canvas, r draw.Rect, st statsStyles) {
	innerX, valX, maxValW := r.X+2, r.X+9, r.W-11
	row := func(dy int, label, val string, valStyle draw.Style) {
		c.Text(innerX, r.Y+dy, label, st.muted)
		c.TextTruncated(valX, r.Y+dy, maxValW, val, valStyle)
	}
	p := &m.perf
	row(1, "Heap", fmt.Sprintf("%s / %s", formatBytesShort(p.heapAlloc), formatBytesShort(p.heapSys)), st.bg)

	rateStr := "+0B/s"
	if p.allocRateBPS > 0 {
		rateStr = "+" + formatBytesShort(uint64(p.allocRateBPS)) + "/s"
	}
	peakStyle := st.bg
	if p.allocRateBPS > statsWarnAllocRateBPS {
		peakStyle = st.warn
	}
	row(2, "Peak", fmt.Sprintf("%s  %s", formatBytesShort(p.peakHeap), rateStr), peakStyle)
	row(3, "Trend", p.sparkline(m.icons.Kind() == icons.KindASCII), st.title)

	gcVal := fmt.Sprintf("%d", p.numGC)
	if p.numGC > 0 {
		gcVal = fmt.Sprintf("%d (last %s)", p.numGC, formatDurationShort(p.lastGCPause))
	}
	row(4, "GC", gcVal, st.bg)

	gDelta := p.goroutines - p.baseGoroutine
	gSign := "+"
	if gDelta < 0 {
		gSign = ""
	}
	gStyle := st.bg
	if gDelta >= statsWarnGoroutineDelta {
		gStyle = st.warn
	}
	row(5, "Gorout", fmt.Sprintf("%d (%s%d)", p.goroutines, gSign, gDelta), gStyle)

	renderVal := "n/a"
	if p.renderLen > 0 {
		renderVal = fmt.Sprintf("%s (avg %s)", formatDurationShort(p.lastRender), formatDurationShort(p.avgRender()))
	}
	renderStyle := st.bg
	if p.avgRender() > statsWarnRenderDuration {
		renderStyle = st.warn
	}
	row(6, "Render", renderVal, renderStyle)
	row(7, "Tabs", fmt.Sprintf("%d   Frames %d", len(m.tabs), m.frameSeq), st.bg)
}
