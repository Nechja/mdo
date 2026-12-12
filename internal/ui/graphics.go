package ui

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	graphicsProbeTimeout = 500 * time.Millisecond
	graphicsSettle       = 50 * time.Millisecond
	kittyProbeID         = 31
	kittyChunk           = 4096
	kittyQuery           = "\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"
	cellSizeQuery        = "\x1b[16t"
	deviceQuery          = "\x1b[c"
	defaultCellWidth     = 10
	defaultCellHeight    = 20
	maxSixels            = 16
)

type graphicsProbeDoneMsg struct{}

type graphicsFlushMsg struct{}

type sixelMsg struct{ gen int }

type graphics struct {
	caps    plugin.GraphicsCaps
	probing bool
	kittyOK bool
	cellW   int
	cellH   int
	sent    map[uint32]bool
	placed  map[uint32]draw.Rect
	want    map[uint32]draw.Graphic
	out     strings.Builder
	gen     int
	settle  bool
	posted  bool
	sixels  map[sixelKey]string
}

type sixelKey struct {
	id   uint32
	w, h int
}

func newGraphics() *graphics {
	return &graphics{sent: map[uint32]bool{}, placed: map[uint32]draw.Rect{}, want: map[uint32]draw.Graphic{}, sixels: map[sixelKey]string{}}
}

func (m *Model) startGraphics() tea.Cmd {
	g := m.gfx
	switch strings.ToLower(strings.TrimSpace(m.opts.Getenv("MDO_GRAPHICS"))) {
	case "off", "none", "0", "false":
		return nil
	case "kitty":
		g.caps = plugin.GraphicsCaps{Kitty: true, CellWidth: defaultCellWidth, CellHeight: defaultCellHeight}
		return nil
	case "sixel":
		g.caps = plugin.GraphicsCaps{Sixel: true, CellWidth: defaultCellWidth, CellHeight: defaultCellHeight}
		return nil
	}
	if m.opts.Getenv("TMUX") != "" || strings.HasPrefix(m.opts.Getenv("TERM"), "screen") || m.opts.Getenv("TERM") == "dumb" {
		return nil
	}
	g.probing = true
	return tea.Batch(
		tea.Raw(kittyQuery+cellSizeQuery+deviceQuery),
		tea.Tick(graphicsProbeTimeout, func(time.Time) tea.Msg { return graphicsProbeDoneMsg{} }),
	)
}

func (m *Model) graphicsMsg(msg tea.Msg) (tea.Cmd, bool) {
	g := m.gfx
	switch msg := msg.(type) {
	case uv.KittyGraphicsEvent:
		if g.probing && msg.Options.ID == kittyProbeID && string(msg.Payload) == "OK" {
			g.kittyOK = true
		}
	case uv.CellSizeEvent:
		if msg.Width > 0 && msg.Height > 0 {
			g.cellW, g.cellH = msg.Width, msg.Height
		}
	case uv.PrimaryDeviceAttributesEvent:
		if g.probing {
			m.finishProbe(slices.Contains(msg, 4))
		}
	case graphicsProbeDoneMsg:
		if g.probing {
			m.finishProbe(false)
		}
	case graphicsFlushMsg:
		g.posted = false
		var cmds []tea.Cmd
		if g.out.Len() > 0 {
			cmds = append(cmds, tea.Raw(g.out.String()))
			g.out.Reset()
		}
		if g.settle {
			g.settle = false
			gen := g.gen
			cmds = append(cmds, tea.Tick(graphicsSettle, func(time.Time) tea.Msg { return sixelMsg{gen: gen} }))
		}
		return tea.Batch(cmds...), true
	case sixelMsg:
		if msg.gen != g.gen {
			return nil, true
		}
		if seq := m.drawSixels(); seq != "" {
			return tea.Raw(seq), true
		}
		return nil, true
	default:
		return nil, false
	}
	return nil, true
}

func (m *Model) finishProbe(sixel bool) {
	g := m.gfx
	g.probing = false
	caps := plugin.GraphicsCaps{CellWidth: g.cellW, CellHeight: g.cellH}
	switch {
	case g.kittyOK:
		caps.Kitty = true
	case sixel && g.cellW > 0 && g.cellH > 0:
		caps.Sixel = true
	}
	if caps == g.caps {
		return
	}
	g.caps = caps
	m.invalidateEditors()
	m.registry.NotifyTheme(m.activeTheme())
}

func (m *Model) graphicsResized() {
	clear(m.gfx.placed)
	clear(m.gfx.sixels)
}

func (m *Model) planGraphics(frame *draw.Frame) {
	g := m.gfx
	shown := map[uint32]draw.Graphic{}
	for _, gr := range frame.Graphics() {
		if !gr.Hidden && !gr.Rect.Empty() {
			shown[gr.ID] = gr
		}
	}
	switch {
	case g.caps.Kitty:
		m.planKitty(shown)
	case g.caps.Sixel:
		m.planSixel(shown, frame)
	default:
		return
	}
	if (g.out.Len() > 0 || g.settle) && !g.posted && m.program != nil {
		g.posted = true
		go m.program.Send(graphicsFlushMsg{})
	}
}

func (m *Model) planKitty(shown map[uint32]draw.Graphic) {
	g := m.gfx
	for _, id := range sortedIDs(g.placed) {
		if _, ok := shown[id]; !ok {
			fmt.Fprintf(&g.out, "\x1b_Ga=d,d=i,i=%d,q=2\x1b\\", id)
			delete(g.placed, id)
		}
	}
	for _, id := range sortedIDs(shown) {
		gr := shown[id]
		if !g.sent[id] {
			data := gr.Payload()
			if len(data) == 0 {
				continue
			}
			writeKittyTransmit(&g.out, id, data)
			g.sent[id] = true
		}
		if r, ok := g.placed[id]; ok && r == gr.Rect {
			continue
		}
		fmt.Fprintf(&g.out, "\x1b7\x1b[%d;%dH\x1b_Ga=p,i=%d,p=1,c=%d,r=%d,C=1,q=2\x1b\\\x1b8", gr.Rect.Y+1, gr.Rect.X+1, id, gr.Rect.W, gr.Rect.H)
		g.placed[id] = gr.Rect
	}
}

func writeKittyTransmit(b *strings.Builder, id uint32, data []byte) {
	encoded := base64.StdEncoding.EncodeToString(data)
	for first := true; first || encoded != ""; first = false {
		chunk := encoded[:min(kittyChunk, len(encoded))]
		encoded = encoded[len(chunk):]
		more := 0
		if encoded != "" {
			more = 1
		}
		if first {
			fmt.Fprintf(b, "\x1b_Ga=t,f=100,t=d,i=%d,q=2,m=%d;%s\x1b\\", id, more, chunk)
		} else {
			fmt.Fprintf(b, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
}

func (m *Model) planSixel(shown map[uint32]draw.Graphic, frame *draw.Frame) {
	g := m.gfx
	_, screenH := frame.Size()
	for id, gr := range shown {
		if gr.Rect.Bottom() >= screenH {
			delete(shown, id)
		}
	}
	for id := range g.placed {
		if gr, ok := shown[id]; !ok || gr.Rect != g.placed[id] {
			delete(g.placed, id)
		}
	}
	changed := len(shown) != len(g.want)
	for id, gr := range shown {
		if w, ok := g.want[id]; !ok || w.Rect != gr.Rect {
			changed = true
		}
	}
	g.want = shown
	if !changed {
		return
	}
	g.gen++
	g.settle = true
}

func (m *Model) drawSixels() string {
	g := m.gfx
	var b strings.Builder
	for _, id := range sortedIDs(g.want) {
		gr := g.want[id]
		if r, ok := g.placed[id]; ok && r == gr.Rect {
			continue
		}
		cw, ch := max(g.caps.CellWidth, 1), max(g.caps.CellHeight, 1)
		key := sixelKey{id: id, w: gr.Rect.W * cw, h: gr.Rect.H * ch}
		seq, ok := g.sixels[key]
		if !ok {
			seq = encodeSixel(gr.Payload(), key.w, key.h)
			if len(g.sixels) >= maxSixels {
				clear(g.sixels)
			}
			g.sixels[key] = seq
		}
		if seq == "" {
			continue
		}
		b.WriteString("\x1b7\x1b[" + strconv.Itoa(gr.Rect.Y+1) + ";" + strconv.Itoa(gr.Rect.X+1) + "H")
		b.WriteString(seq)
		b.WriteString("\x1b8")
		g.placed[id] = gr.Rect
	}
	return b.String()
}

func sortedIDs[V any](m map[uint32]V) []uint32 {
	ids := make([]uint32, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}
