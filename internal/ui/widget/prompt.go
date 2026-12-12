package widget

import (
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const promptWidth = 60

type Prompt struct {
	opts  plugin.PromptOptions
	close func()

	input      *Input
	density    Density
	problem    string
	candidates []string
	closed     bool
}

var (
	_ Body          = (*Prompt)(nil)
	_ plugin.Paster = (*Prompt)(nil)
	_ plugin.Copier = (*Prompt)(nil)
)

func NewPrompt(o plugin.PromptOptions, close func()) *Prompt {
	p := &Prompt{opts: o, close: close, input: NewInput(), density: DefaultDensity()}
	p.input.Prefix = " "
	p.input.Placeholder = o.Placeholder
	p.input.SetValue(o.Initial)
	p.input.SelectAll()
	p.input.OnChange = func(string) { p.valueChanged() }
	return p
}

func (p *Prompt) SetDensity(d Density) { p.density = d }

func (p *Prompt) Value() string { return p.input.Value() }

func (p *Prompt) Input() *Input { return p.input }

func (p *Prompt) Problem() string { return p.problem }

func (p *Prompt) Candidates() []string { return p.candidates }

func (p *Prompt) valueChanged() {
	p.candidates = nil
	p.validate()
}

func (p *Prompt) validate() bool {
	p.problem = ""
	if p.opts.Validate != nil {
		p.problem = p.opts.Validate(p.input.Value())
	}
	return p.problem == ""
}

func (p *Prompt) finish() {
	if p.closed {
		return
	}
	p.closed = true
	if p.close != nil {
		p.close()
	}
}

func (p *Prompt) accept() {
	if p.closed {
		return
	}
	if !p.validate() {
		p.candidates = nil
		return
	}
	p.finish()
	if p.opts.OnAccept != nil {
		p.opts.OnAccept(p.input.Value())
	}
}

func (p *Prompt) cancel() {
	if p.closed {
		return
	}
	p.finish()
	if p.opts.OnCancel != nil {
		p.opts.OnCancel()
	}
}

func commonPrefix(values []string) string {
	if len(values) == 0 {
		return ""
	}
	prefix := values[0]
	for _, value := range values[1:] {
		n := 0
		for n < len(prefix) && n < len(value) && prefix[n] == value[n] {
			n++
		}
		prefix = prefix[:n]
	}
	for len(prefix) > 0 {
		if r, size := utf8.DecodeLastRuneInString(prefix); r != utf8.RuneError || size != 1 {
			break
		}
		prefix = prefix[:len(prefix)-1]
	}
	return prefix
}

func (p *Prompt) complete() {
	if p.opts.Complete == nil {
		return
	}
	candidates := p.opts.Complete(p.input.Value())
	p.candidates = nil
	switch len(candidates) {
	case 0:
		return
	case 1:
		p.input.SetValue(candidates[0])
	default:
		if prefix := commonPrefix(candidates); len(prefix) > len(p.input.Value()) && strings.HasPrefix(prefix, p.input.Value()) {
			p.input.SetValue(prefix)
		}
		p.candidates = candidates
	}
	p.validate()
}

func (p *Prompt) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "enter":
		p.accept()
	case "esc":
		p.cancel()
	case "tab":
		p.complete()
	case "shift+tab":
	default:
		return p.input.HandleKey(e)
	}
	return true
}

func (p *Prompt) HandlePaste(text string) bool { return p.input.HandlePaste(text) }

func (p *Prompt) CopyText(cut bool) (string, bool) { return p.input.CopyText(cut) }

func (p *Prompt) HandleMouse(plugin.MouseEvent) bool { return false }

func (p *Prompt) padX(width int) int {
	want := max(1, p.density.DialogPadX)
	if width < 2*want+4 {
		return 1
	}
	return want
}

func (p *Prompt) labelLines(width int) []string {
	if strings.TrimSpace(p.opts.Label) == "" {
		return nil
	}
	padX := p.padX(width)
	return WrapText(p.opts.Label, max(1, width-2*padX))
}

func (p *Prompt) vertical(labelCount, maxH int) (padY, gap int) {
	wantPadY := max(0, p.density.DialogPadY)
	base := labelCount + 2
	if labelCount > 0 {
		if wantPadY > 0 && maxH >= base+1+2*wantPadY {
			return wantPadY, 1
		}
		if wantPadY > 0 && maxH >= base+1 {
			return 0, 1
		}
		return 0, 0
	}
	if wantPadY > 0 && maxH >= base+2*wantPadY {
		return wantPadY, 0
	}
	return 0, 0
}

func (p *Prompt) Measure(maxW, maxH int) (w, h int) {
	wantW := p.density.PromptWidth
	if wantW <= 0 {
		wantW = promptWidth
	}
	w = max(0, min(maxW, wantW))
	label := len(p.labelLines(w))
	padY, gap := p.vertical(label, maxH)
	return w, max(0, min(maxH, label+gap+2+2*padY))
}

func (p *Prompt) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	surface := c.Style(theme.Dialog)
	c.Fill(c.Bounds(), surface)
	padX := p.padX(w)
	rawLabel := p.labelLines(w)
	padY, gap := p.vertical(len(rawLabel), h)
	label := clampLines(rawLabel, max(0, h-2-gap-2*padY), max(1, w-2*padX), c.Icon(icons.Ellipsis))
	for y, line := range label {
		c.Text(padX, padY+y, line, mutedOn(c, surface))
	}
	inputY := padY + len(label) + gap
	inputX := max(0, padX-1)
	p.input.Draw(c.Sub(draw.Rect{X: inputX, Y: inputY, W: max(0, w-2*inputX), H: 1}), focused)
	p.drawMessage(c, inputY+1, padX, surface)
}

func (p *Prompt) drawMessage(c draw.Canvas, y, padX int, surface draw.Style) {
	width := max(0, c.Width()-2*padX)
	switch {
	case len(p.candidates) > 0:
		c.TextTruncated(padX, y, width, strings.Join(p.candidates, "  "), mutedOn(c, surface))
	case p.problem != "":
		c.TextTruncated(padX, y, width, p.problem, withFG(c, theme.GutterError, surface))
	}
}
