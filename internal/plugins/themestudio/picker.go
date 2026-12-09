package themestudio

import (
	"math"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

func upperHex(c theme.Color) string { return strings.ToUpper(c.Hex()) }

const (
	pickHex = iota
	pickFirstSlider
	pickSecondSlider
	pickThirdSlider
	pickModel
	pickSwatches
	pickButtons
	pickCount
)

type colourPicker struct {
	s        *studio
	title    string
	original theme.Color
	current  theme.Color
	values   [3]float64
	hex      *widget.Input
	problem  string
	focus    int
	swatches []theme.Color
	swatch   int
	perRow   int
	buttons  widget.Buttons
	onChange func(c theme.Color)
	onDone   func(commit bool)
}

func newColourPicker(s *studio, title string, initial theme.Color, onChange func(theme.Color), onDone func(commit bool)) *colourPicker {
	p := &colourPicker{
		s: s, title: title, original: initial, current: initial, hex: widget.NewInput(),
		swatches: flagColours(), perRow: 1, onChange: onChange, onDone: onDone, focus: pickHex,
	}
	p.values = toChannels(s.model, initial)
	p.hex.SetValue(upperHex(initial))
	p.hex.SelectAll()
	p.hex.OnChange = p.hexEdited
	p.buttons.Items = []plugin.Button{{Label: "OK", Default: true}, {Label: "Cancel"}}
	p.buttons.OnPress = func(i int) {
		p.focus = pickButtons
		p.finish(i == 0)
	}
	return p
}

func (p *colourPicker) hexEdited(value string) {
	c, ok := parseColour(value)
	if !ok {
		p.problem = "Use #RGB or #RRGGBB"
		return
	}
	p.problem = ""
	p.current = c
	p.values = toChannels(p.s.model, c)
	p.onChange(c)
}

func (p *colourPicker) setColour(c theme.Color) {
	p.current, p.problem = c, ""
	p.values = toChannels(p.s.model, c)
	p.hex.SetValue(upperHex(c))
	p.onChange(c)
}

func (p *colourPicker) setChannel(i int, value float64) {
	p.values[i] = value
	p.current, p.problem = fromChannels(p.s.model, p.values), ""
	p.hex.SetValue(upperHex(p.current))
	p.onChange(p.current)
}

func (p *colourPicker) switchModel() {
	p.s.model = (p.s.model + 1) % modelCount
	p.values = toChannels(p.s.model, p.current)
}

func (p *colourPicker) finish(commit bool) {
	if commit && p.problem != "" {
		p.focus = pickHex
		return
	}
	p.onDone(commit)
}

func (p *colourPicker) back() { p.finish(false) }

func (p *colourPicker) hint() []string {
	switch p.focus {
	case pickHex:
		return []string{"Type a hex colour", "Tab next", "Enter OK", "Esc cancel"}
	case pickFirstSlider, pickSecondSlider, pickThirdSlider:
		return []string{"Left/Right adjust", "Shift faster", "Tab next", "Enter OK"}
	case pickSwatches:
		return []string{"Arrows choose", "Space picks", "Enter OK", "Esc cancel"}
	}
	return []string{"Tab next", "Enter OK", "Esc cancel"}
}

func (p *colourPicker) paste(text string) bool {
	if p.focus != pickHex {
		p.focus = pickHex
		p.hex.SelectAll()
	}
	if c, ok := parseColour(text); ok {
		p.setColour(c)
		p.hex.SetCursor(len(p.hex.Value()))
		return true
	}
	return p.hex.HandlePaste(strings.TrimSpace(firstLine(text)))
}

func (p *colourPicker) moveFocus(delta int) {
	p.focus = (p.focus + delta + pickCount) % pickCount
	if p.focus == pickHex {
		p.hex.SelectAll()
	}
}

func (p *colourPicker) key(e plugin.KeyEvent) bool {
	switch e.Key {
	case "tab":
		p.moveFocus(1)
		return true
	case "shift+tab":
		p.moveFocus(-1)
		return true
	}
	switch p.focus {
	case pickHex:
		return p.hexKey(e)
	case pickFirstSlider, pickSecondSlider, pickThirdSlider:
		return p.sliderKey(p.focus-pickFirstSlider, e)
	case pickModel:
		return p.modelKey(e)
	case pickSwatches:
		return p.swatchKey(e)
	}
	return p.buttonKey(e)
}

func (p *colourPicker) verticalKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "up":
		p.moveFocus(-1)
	case "down":
		p.moveFocus(1)
	case "enter":
		p.finish(true)
	default:
		return false
	}
	return true
}

func (p *colourPicker) hexKey(e plugin.KeyEvent) bool {
	return p.verticalKey(e) || p.hex.HandleKey(e)
}

func (p *colourPicker) sliderKey(i int, e plugin.KeyEvent) bool {
	ch := modelChannels[p.s.model][i]
	switch e.Key {
	case "left":
		p.setChannel(i, ch.adjust(p.values[i], -ch.step))
	case "right":
		p.setChannel(i, ch.adjust(p.values[i], ch.step))
	case "shift+left", "pgdown":
		p.setChannel(i, ch.adjust(p.values[i], -ch.bigStep))
	case "shift+right", "pgup":
		p.setChannel(i, ch.adjust(p.values[i], ch.bigStep))
	case "home":
		p.setChannel(i, 0)
	case "end":
		p.setChannel(i, ch.limit())
	default:
		return p.verticalKey(e)
	}
	return true
}

func (p *colourPicker) modelKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "left", "right", "space":
		p.switchModel()
		return true
	}
	return p.verticalKey(e)
}

func (p *colourPicker) swatchKey(e plugin.KeyEvent) bool {
	n := len(p.swatches)
	switch e.Key {
	case "left":
		p.swatch = max(0, p.swatch-1)
	case "right":
		p.swatch = min(n-1, p.swatch+1)
	case "up":
		if p.swatch < p.perRow {
			p.moveFocus(-1)
			break
		}
		p.swatch -= p.perRow
	case "down":
		if p.swatch+p.perRow >= n {
			p.moveFocus(1)
			break
		}
		p.swatch += p.perRow
	case "space":
		p.setColour(p.swatches[p.swatch])
	case "enter":
		p.setColour(p.swatches[p.swatch])
		p.finish(true)
	default:
		return false
	}
	return true
}

func (p *colourPicker) buttonKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "up":
		p.moveFocus(-1)
		return true
	case "down":
		p.moveFocus(1)
		return true
	}
	return p.buttons.HandleKey(e)
}

func (p *colourPicker) draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	surface := c.Style(theme.Dialog)
	text := c.StyleOn(theme.Text, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	p.drawHeading(c, w, text)
	p.drawHex(c, w, focused, muted, surface)
	for i := range 3 {
		if 2+i < h-1 {
			p.drawSlider(c, i, draw.Rect{X: 1, Y: 2 + i, W: w - 2, H: 1}, focused && p.focus == pickFirstSlider+i, text, muted)
		}
	}
	if 5 < h-1 {
		p.drawModel(c, w, focused && p.focus == pickModel, text, muted)
	}
	grid := draw.Rect{X: 1, Y: 6, W: w - 2, H: h - 7}
	if e := p.s.editing(); e != nil && grid.H > 3 {
		statusH := min(e.statusHeight(h), grid.H-3)
		grid.H -= statusH
		e.drawStatus(c, h-1-statusH, statusH)
	}
	if grid.H >= 3 {
		c.TextTruncated(1, 6, w-2, "Flag colours", muted)
		grid.Y, grid.H = 7, grid.H-1
	}
	p.drawSwatches(c.Sub(grid), focused && p.focus == pickSwatches)
	p.buttons.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused && p.focus == pickButtons)
}

func (p *colourPicker) drawHeading(c draw.Canvas, w int, text draw.Style) {
	const swatchW = 6
	c.TextTruncated(1, 0, w-2*swatchW-4, p.title, text.With(draw.Bold))
	c.Fill(draw.Rect{X: w - 1 - 2*swatchW, W: swatchW, H: 1}, draw.Style{BG: draw.FromThemeColor(p.original)})
	c.Fill(draw.Rect{X: w - 1 - swatchW, W: swatchW, H: 1}, draw.Style{BG: draw.FromThemeColor(p.current)})
}

func (p *colourPicker) drawHex(c draw.Canvas, w int, focused bool, muted, surface draw.Style) {
	const fieldX, fieldW = 5, 10
	c.Text(1, 1, "Hex", muted)
	field := draw.Rect{X: fieldX, Y: 1, W: min(fieldW, w-fieldX-1), H: 1}
	p.hex.Draw(c.Sub(field), focused && p.focus == pickHex)
	c.OnMouse(field, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			p.focus = pickHex
			p.hex.SetCursor(len(p.hex.Value()))
		}
	})
	if p.problem != "" {
		problem := surface
		problem.FG = c.Style(theme.GutterError).FG
		c.TextTruncated(field.Right()+2, 1, w-field.Right()-3, p.problem, problem)
	}
}

const sliderValueWidth = 6

func (p *colourPicker) drawSlider(c draw.Canvas, i int, r draw.Rect, focused bool, text, muted draw.Style) {
	ch := modelChannels[p.s.model][i]
	label := muted
	if focused {
		label = c.Style(theme.PickerItemSelected)
	}
	c.Text(r.X, r.Y, " "+ch.label+" ", label)
	track := draw.Rect{X: r.X + 4, Y: r.Y, W: r.W - 4 - sliderValueWidth, H: 1}
	if track.W < 2 {
		return
	}
	span := float64(track.W - 1)
	values := p.values
	for x := 0; x < track.W; x++ {
		values[i] = float64(x) / span * ch.max
		c.Set(track.X+x, r.Y, " ", 1, draw.Style{BG: draw.FromThemeColor(fromChannels(p.s.model, values))})
	}
	thumb := clampInt(int(math.Round(p.values[i]/ch.max*span)), 0, track.W-1)
	under := c.Get(track.X+thumb, r.Y).Style.BG
	c.Set(track.X+thumb, r.Y, c.Icon(icons.Dirty), 1, draw.Style{FG: draw.FromThemeColor(readableOn(theme.RGB(under.R, under.G, under.B))), BG: under})
	value := text
	if focused {
		value = value.With(draw.Bold)
	}
	c.TextRight(r.Right(), r.Y, ch.format(p.values[i]), value)
	c.OnMouse(r, func(e draw.MouseEvent) {
		switch e.Action {
		case draw.MousePress, draw.MouseDrag:
			if e.Button != draw.ButtonLeft {
				return
			}
			p.focus = pickFirstSlider + i
			at := clampInt(e.X-(track.X-r.X), 0, track.W-1)
			p.setChannel(i, math.Min(ch.limit(), float64(at)/span*ch.max))
		case draw.MouseWheel:
			p.focus = pickFirstSlider + i
			p.setChannel(i, ch.adjust(p.values[i], -float64(e.WheelY)*ch.step))
		}
	})
}

func (p *colourPicker) drawModel(c draw.Canvas, w int, focused bool, text, muted draw.Style) {
	c.Text(1, 5, "Model", muted)
	x := 8
	for m := colourModel(0); m < modelCount; m++ {
		st := text
		switch {
		case m == p.s.model && focused:
			st = c.Style(theme.ButtonFocused)
		case m == p.s.model:
			st = c.Style(theme.Button).With(draw.Bold)
		default:
			st = muted
		}
		label := " " + m.String() + " "
		target := m
		c.OnMouse(draw.Rect{X: x, Y: 5, W: draw.TextWidth(label), H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				p.focus = pickModel
				if p.s.model != target {
					p.switchModel()
				}
			}
		})
		x += c.TextMax(x, 5, w-x-1, label, st) + 1
	}
}

const swatchWidth = 2

func (p *colourPicker) drawSwatches(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w < swatchWidth || h <= 0 {
		return
	}
	p.perRow = max(1, w/swatchWidth)
	p.swatch = clampInt(p.swatch, 0, len(p.swatches)-1)
	firstRow := clampInt(p.swatch/p.perRow-h+1, 0, max(0, (len(p.swatches)-1)/p.perRow))
	for i, colour := range p.swatches {
		x, y := (i%p.perRow)*swatchWidth, i/p.perRow-firstRow
		if y < 0 || y >= h {
			continue
		}
		st := draw.Style{FG: draw.FromThemeColor(readableOn(colour)), BG: draw.FromThemeColor(colour)}
		label := "  "
		switch {
		case focused && i == p.swatch:
			label = "<>"
		case colour == p.current:
			label = c.Icon(icons.Check) + " "
		}
		c.Text(x, y, label, st.With(draw.Bold))
		index := i
		c.OnMouse(draw.Rect{X: x, Y: y, W: swatchWidth, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				p.focus, p.swatch = pickSwatches, index
				p.setColour(p.swatches[index])
			}
		})
	}
}
