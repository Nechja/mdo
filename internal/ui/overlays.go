package ui

import (
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type overlay struct {
	id             int
	owner          string
	spec           plugin.Overlay
	measure        func(maxW, maxH int) (w, h int)
	dismissOutside bool
	opened         time.Time
	guardUntil     time.Time
	automatic      bool
	closed         bool
	model          *Model
}

func (o *overlay) Close() {
	if o.closed {
		return
	}
	o.closed = true
	m := o.model
	for i, other := range m.overlays {
		if other == o {
			m.overlays = append(m.overlays[:i], m.overlays[i+1:]...)
			break
		}
	}
	if closer, ok := o.spec.Component.(plugin.Closer); ok {
		closer.Close()
	}
	if o.spec.OnClose != nil {
		o.spec.OnClose()
	}
	if len(m.waitingDialogs) > 0 {
		m.post(m.openWaitingDialog)
	}
}

func (m *Model) dialogOpen() bool {
	for _, o := range m.overlays {
		switch o.spec.Component.(type) {
		case *widget.Confirm, promptBody:
			return true
		}
	}
	return false
}

func (m *Model) waitForDialog(open func()) bool {
	if !m.unprompted || !m.dialogOpen() {
		return false
	}
	m.waitingDialogs = append(m.waitingDialogs, open)
	return true
}

func (m *Model) openWaitingDialog() {
	if len(m.waitingDialogs) == 0 || m.dialogOpen() {
		return
	}
	next := m.waitingDialogs[0]
	m.waitingDialogs = m.waitingDialogs[1:]
	next()
}

func (o *overlay) Resize(width, height int) { o.spec.Width, o.spec.Height = width, height }

func (o *overlay) Open() bool { return !o.closed }

const overlayOpenDuration = 90 * time.Millisecond

const editorCornerMargin = 3

func (m *Model) openOverlay(owner string, spec plugin.Overlay, measure func(maxW, maxH int) (int, int), dismissOutside bool) *overlay {
	m.overlaySeq++
	o := &overlay{id: m.overlaySeq, owner: owner, spec: spec, measure: measure, dismissOutside: dismissOutside, opened: m.now(), model: m}
	if c, choice := spec.Component.(*widget.Confirm); choice && m.unprompted {
		o.automatic = true
		c.Buttons().SpaceIgnored = true
	}
	if o.automatic && m.typingInFlight() {
		o.guardUntil = o.opened.Add(typingQuietGap)
		m.armGuardRedraw(o)
	} else if o.automatic {
		m.scheduler.after(m, shellOwner, automaticDialogSettle+time.Millisecond, func() {})
	}
	m.closeMenus()
	m.hover = nil
	m.overlays = append(m.overlays, o)
	m.ensureTicking()
	return o
}

const (
	typingInFlightWindow = 350 * time.Millisecond
	typingQuietGap       = 450 * time.Millisecond
)

func (m *Model) typingInFlight() bool {
	return m.unprompted && !m.lastKey.IsZero() && m.now().Sub(m.lastKey) < typingInFlightWindow
}

const automaticDialogSettle = 300 * time.Millisecond

func (m *Model) guardedOverlay(e plugin.KeyEvent) *overlay {
	o := m.topOverlay()
	switch {
	case o == nil:
		return nil
	case m.now().Before(o.guardUntil):
		return o
	case o.automatic && m.now().Sub(o.opened) < automaticDialogSettle && typedLetterOrSpace(e):
		return o
	}
	return nil
}

func typedLetterOrSpace(e plugin.KeyEvent) bool {
	if e.Key == "space" {
		return true
	}
	r, size := utf8.DecodeRuneInString(e.Text)
	return size > 0 && size == len(e.Text) && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

const guardedTitleNote = " · waiting until you stop typing"

func (m *Model) overlayTitle(o *overlay) string {
	if m.now().Before(o.guardUntil) || o.automatic && m.now().Sub(o.opened) < automaticDialogSettle {
		return o.spec.Title + guardedTitleNote
	}
	return o.spec.Title
}

func (m *Model) armGuardRedraw(o *overlay) {
	until := o.guardUntil
	m.scheduler.after(m, shellOwner, until.Sub(m.now())+time.Millisecond, func() {})
}

func (m *Model) keyPastGuardedOverlay(o *overlay, handle func()) {
	o.guardUntil = m.now().Add(typingQuietGap)
	m.armGuardRedraw(o)
	i := slices.Index(m.overlays, o)
	m.overlays = slices.Delete(m.overlays, i, i+1)
	handle()
	if !o.closed && !slices.Contains(m.overlays, o) {
		m.overlays = slices.Insert(m.overlays, min(i, len(m.overlays)), o)
	}
}

func (m *Model) modalOpen() bool {
	for _, o := range m.overlays {
		if o.spec.Modal {
			return true
		}
	}
	return false
}

func dockedAnchor(a plugin.Anchor) bool {
	return a == plugin.AnchorEditorTopRight || a == plugin.AnchorEditorBottomRight
}

func (o *overlay) docked() bool { return dockedAnchor(o.spec.Anchor) && !o.spec.Modal }

func (m *Model) popoverOpen() bool {
	for _, o := range m.overlays {
		if !o.docked() {
			return true
		}
	}
	return false
}

func (m *Model) dismissPopoversOutside(x, y int) {
	for i := len(m.overlays) - 1; i >= 0; i-- {
		o := m.overlays[i]
		if o.spec.Modal {
			return
		}
		if outer, _ := m.overlayRect(o, m.layout.screen); o.dismissOutside && !outer.Contains(x, y) {
			m.cancelOverlay(o)
		}
	}
}

func (m *Model) topOverlay() *overlay {
	if len(m.overlays) == 0 {
		return nil
	}
	return m.overlays[len(m.overlays)-1]
}

func (m *Model) overlayProgress(o *overlay) float64 {
	if m.settings.UI.ReducedMotion {
		return 1
	}
	p := float64(m.now().Sub(o.opened)) / float64(overlayOpenDuration)
	return min(1, max(0, p))
}

func (m *Model) overlaysAnimating() bool {
	for _, o := range m.overlays {
		if m.overlayProgress(o) < 1 {
			return true
		}
	}
	return false
}

func (m *Model) overlayRect(o *overlay, screen draw.Rect) (outer, inner draw.Rect) {
	border := 2
	if o.spec.Borderless {
		border = 0
	}
	maxW, maxH := max(1, screen.W-border-2), max(1, screen.H-border-2)
	w, h := o.spec.Width, o.spec.Height
	if o.measure != nil {
		w, h = o.measure(maxW, maxH)
	}
	if w <= 0 {
		w = min(60, maxW)
	}
	if h <= 0 {
		h = min(12, maxH)
	}
	w, h = min(w, maxW), min(h, maxH)
	if dockedAnchor(o.spec.Anchor) {
		w = min(w, max(1, m.layout.editor.W-border-editorCornerMargin))
	}
	outer = draw.Rect{W: w + border, H: h + border}
	switch o.spec.Anchor {
	case plugin.AnchorEditorTopRight:
		outer.X = m.layout.editor.Right() - editorCornerMargin - outer.W
		outer.Y = m.layout.editor.Y
	case plugin.AnchorEditorBottomRight:
		outer.X = m.layout.editor.Right() - editorCornerMargin - outer.W
		outer.Y = max(m.layout.editor.Y, m.layout.editor.Bottom()-outer.H-1)
	case plugin.AnchorTop:
		outer.X = screen.X + (screen.W-outer.W)/2
		outer.Y = screen.Y + min(3, max(0, (screen.H-outer.H)/4))
	case plugin.AnchorPoint:
		outer.X, outer.Y = o.spec.X, o.spec.Y
	case plugin.AnchorCursor:
		if x, y, ok := m.cursorScreen(); ok {
			outer.X, outer.Y = x, y+1
			if outer.Y+outer.H > screen.Bottom() {
				outer.Y = y - outer.H
			}
		} else {
			outer = screen.Centered(outer.W, outer.H)
		}
	default:
		outer = screen.Centered(outer.W, outer.H)
	}
	outer = outer.ClampInto(screen)
	inner = outer
	if !o.spec.Borderless {
		inner = outer.Inset(1, 1)
	}
	return outer, inner
}

func (m *Model) drawOverlays(c draw.Canvas, frame *draw.Frame) {
	for i, o := range m.overlays {
		if !o.docked() {
			m.drawOverlay(c, frame, o, i == len(m.overlays)-1)
		}
	}
}

func (m *Model) drawDockedOverlays(c draw.Canvas, frame *draw.Frame) {
	for i, o := range m.overlays {
		if o.docked() {
			m.drawOverlay(c, frame, o, i == len(m.overlays)-1 && !m.menusOpen())
		}
	}
}

func (m *Model) drawOverlay(c draw.Canvas, frame *draw.Frame, o *overlay, top bool) {
	screen := m.layout.screen
	progress := m.overlayProgress(o)
	if o.spec.Modal {
		frame.HideCursor()
		if !o.spec.NoDim {
			m.dim(c, progress)
		}
		c.OnMouse(screen, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && o.dismissOutside {
				m.cancelOverlay(o)
			}
		})
	}
	outer, inner := m.overlayRect(o, screen)
	if progress < 0.5 && outer.Y > 0 {
		outer.Y--
		inner.Y--
	}
	if !o.docked() {
		m.toastAvoid = draw.Rect{X: outer.X, Y: outer.Y, W: outer.W + 2, H: outer.H + 1}
	}
	dialog := c.Style(theme.Dialog)
	c.Shadow(outer, c.Style(theme.DialogShadow))
	c.Fill(outer, dialog)
	if !o.spec.Borderless {
		border := c.StyleOn(theme.DialogBorder, theme.Dialog)
		c.Box(outer, border)
		if o.spec.Title != "" && outer.W > 8 {
			title := " " + draw.Truncate(c.Icons().Label(m.overlayTitle(o)), outer.W-6, c.Icon(icons.Ellipsis)) + " "
			c.Text(outer.X+2, outer.Y, title, c.StyleOn(theme.DialogTitle, theme.Dialog))
		}
	}
	c.BlockMouse(outer)
	body := c.Sub(inner)
	component := o.spec.Component
	body.OnMouse(body.Bounds(), func(e draw.MouseEvent) { component.HandleMouse(e) })
	component.Draw(body, top)
}

func (m *Model) dim(c draw.Canvas, progress float64) {
	dimStyle := c.Style(theme.Dim)
	c.Restyle(m.layout.screen, func(st draw.Style) draw.Style {
		out := draw.Style{FG: st.FG.Mix(dimStyle.FG, progress), BG: st.BG.Mix(dimStyle.BG, progress)}
		if !st.FG.Set {
			out.FG = dimStyle.FG
		}
		if !st.BG.Set {
			out.BG = dimStyle.BG
		}
		return out
	})
}

func (m *Model) cancelOverlay(o *overlay) {
	if guarded, ok := o.spec.Component.(guardedComponent); ok && !guarded.cancels() {
		o.Close()
		return
	}
	if canceller, ok := o.spec.Component.(plugin.Canceller); ok {
		canceller.Cancel()
		return
	}
	o.Close()
}

func (m *Model) overlayKey(e plugin.KeyEvent) bool {
	o := m.topOverlay()
	if o == nil {
		return false
	}
	if o.spec.Modal && m.isToastActionKey(e) {
		m.cancelOverlay(o)
		m.runToastAction()
		return true
	}
	if o.spec.Component.HandleKey(e) || m.clipboardKey(o.spec.Component, e) {
		return true
	}
	if e.Key == "esc" && !o.spec.KeepOnEsc {
		m.cancelOverlay(o)
		return true
	}
	if o.spec.Modal && m.isQuitKey(e) {
		m.closeOverlaysAndQuit()
		return true
	}
	return o.spec.Modal
}

func (m *Model) isToastActionKey(e plugin.KeyEvent) bool {
	return m.toasts.HasAction(m.now()) && m.keymap.Resolve(nil, e.Key, m.commandActive).Command == toastActionCommand
}

func (m *Model) isQuitKey(e plugin.KeyEvent) bool {
	return m.keymap.Resolve(nil, e.Key, m.commandActive).Command == "file.quit"
}

func (m *Model) closeOverlaysAndQuit() {
	for _, o := range slices.Backward(slices.Clone(m.overlays)) {
		if !o.closed {
			m.cancelOverlay(o)
		}
	}
	m.requestQuit()
}

func (m *Model) clipboardKey(component plugin.Component, e plugin.KeyEvent) bool {
	switch e.Key {
	case "ctrl+c", "ctrl+insert", "ctrl+x", "shift+delete":
		copier, ok := component.(plugin.Copier)
		if !ok {
			return false
		}
		text, copied := copier.CopyText(e.Key == "ctrl+x" || e.Key == "shift+delete")
		if copied {
			m.copyText(text)
		}
		return copied
	case "ctrl+v", "shift+insert":
		paster, ok := component.(plugin.Paster)
		if !ok {
			return false
		}
		text := m.clipboardText()
		return text != "" && paster.HandlePaste(text)
	}
	return false
}

type pickerBody struct {
	*widget.Picker
}

func (p pickerBody) Cancel() { p.Picker.HandleKey(plugin.KeyEvent{Key: "esc"}) }

type promptBody struct{ *widget.Prompt }

func (p promptBody) Cancel() { p.Prompt.HandleKey(plugin.KeyEvent{Key: "esc"}) }

func (m *Model) pick(owner string, o plugin.PickOptions) plugin.Picker {
	var handle *overlay
	picker := widget.NewPicker(o, func() {
		if handle != nil {
			handle.Close()
		}
	})
	picker.SetNavKeys(m.widgetNavKeys())
	handle = m.openOverlay(owner, plugin.Overlay{
		Component: pickerBody{picker}, Title: o.Title, Anchor: plugin.AnchorTop, Modal: true, NoDim: o.NoDim, KeepOnEsc: true,
	}, picker.Measure, true)
	return picker
}

func (m *Model) prompt(owner string, o plugin.PromptOptions) {
	if m.waitForDialog(func() { m.prompt(owner, o) }) {
		return
	}
	var handle *overlay
	o.Label = m.icons.Label(o.Label)
	prompt := widget.NewPrompt(o, func() {
		if handle != nil {
			handle.Close()
		}
	})
	prompt.SetDensity(m.density().widget)
	handle = m.openOverlay(owner, plugin.Overlay{
		Component: promptBody{prompt}, Title: o.Title, Anchor: plugin.AnchorTop, Modal: true, KeepOnEsc: true,
	}, prompt.Measure, true)
}

func (m *Model) confirm(owner string, o plugin.ConfirmOptions) {
	if m.waitForDialog(func() { m.confirm(owner, o) }) {
		return
	}
	var handle *overlay
	o.Message = m.icons.Label(o.Message)
	o.Buttons = slices.Clone(o.Buttons)
	for i := range o.Buttons {
		o.Buttons[i].Label = m.icons.Label(o.Buttons[i].Label)
	}
	confirm := widget.NewConfirm(o, func() {
		if handle != nil {
			handle.Close()
		}
	})
	confirm.SetDensity(m.density().widget)
	handle = m.openOverlay(owner, plugin.Overlay{
		Component: confirm, Title: o.Title, Anchor: plugin.AnchorCenter, Modal: true, KeepOnEsc: true,
	}, confirm.Measure, false)
}
