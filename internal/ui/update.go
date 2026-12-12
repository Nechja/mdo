package ui

import (
	"context"
	"fmt"
	"github.com/charmbracelet/colorprofile"
	"runtime/debug"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
)

type (
	frameMsg      struct{}
	themeAnimMsg  struct{}
	pollMsg       struct{}
	vaultReadyMsg struct{ err error }
	postMsg       struct{ fns []func() }
)

const (
	frameInterval     = 33 * time.Millisecond
	themeAnimInterval = 85 * time.Millisecond
	pollInterval      = time.Second
	chordTimeout      = 3 * time.Second
)

func (m *Model) Update(msg tea.Msg) (model tea.Model, cmd tea.Cmd) {
	defer func() {
		m.unprompted, m.copyNote = false, false
		if r := recover(); r != nil {
			m.crashed(r)
		}
	}()
	switch msg.(type) {
	case pollMsg, themeAnimMsg, tea.FocusMsg, tea.BlurMsg, timerMsg, vaultReadyMsg:
		m.unprompted = true
	}
	if m.quitWaiting > 0 {
		switch msg.(type) {
		case tea.KeyPressMsg, tea.MouseClickMsg, tea.MouseReleaseMsg, tea.MouseMotionMsg, tea.MouseWheelMsg, tea.PasteMsg:
			return m, m.flush()
		}
	}
	if cmd, ok := m.graphicsMsg(msg); ok {
		m.queue(cmd)
		return m, m.flush()
	}
	quiet, overlays := false, len(m.overlays)
	switch msg.(type) {
	case pollMsg:
		quiet = true
	case timerMsg:
		m.rearmed = false
	}
	defer func() {
		if _, ok := msg.(timerMsg); ok {
			quiet = m.rearmed
		}
		if !quiet || len(m.overlays) != overlays {
			m.dirty = true
		}
	}()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.graphicsResized()
		m.hover = nil
		m.hoveredTab = -1
		m.width, m.height, m.ready = msg.Width, msg.Height, true
		m.layout = m.computeLayout()
		m.pinRoomyDrawers()
		m.revealActiveTab()
	case TerminateMsg:
		m.terminate()
	case tea.ColorProfileMsg:
		depth, mono := m.renderedDepth()
		m.colorDepth = depthOf(msg.Profile)
		m.colorless = msg.Profile <= colorprofile.ASCII
		if d, c := m.renderedDepth(); d != depth || c != mono {
			m.invalidateEditors()
			m.registry.NotifyTheme(m.activeTheme())
		}
	case tea.KeyboardEnhancementsMsg:
		m.enhancedKeys = msg.SupportsKeyDisambiguation()
	case tea.KeyPressMsg:
		m.lastKey = m.now()
		m.noteInput()
		m.clearStatus()
		m.handleKey(msg)
	case tea.MouseClickMsg:
		m.noteInput()
		m.clearStatus()
		m.handleMouse(msg.Mouse(), draw.MousePress)
	case tea.MouseReleaseMsg:
		m.handleMouse(msg.Mouse(), draw.MouseRelease)
	case tea.MouseMotionMsg:
		m.handleMouse(msg.Mouse(), draw.MouseDrag)
	case tea.MouseWheelMsg:
		m.handleMouse(msg.Mouse(), draw.MouseWheel)
	case tea.PasteMsg:
		m.lastKey = m.now()
		m.noteInput()
		m.clearStatus()
		m.handlePaste(msg.Content)
	case tea.FocusMsg:
		m.focused = true
		m.retryUnwritable()
		m.checkExternalChanges()
		m.refreshVault()
		m.registry.NotifyFocus(true)
	case tea.BlurMsg:
		m.focused = false
		m.autosaveOnFocusChange()
		m.registry.NotifyFocus(false)
	case frameMsg:
		m.ticking = false
		m.advanceAnimations()
	case themeAnimMsg:
		m.themeAnimTicking = false
		if !m.themeAnimated() {
			quiet = true
		}
	case pollMsg:
		m.retryUnwritable()
		m.checkExternalChanges()
		m.warnHistoryBroken()
		m.warnHistoryStranded()
		m.refreshVaultIfFoldersChanged()
		m.noticeFolderKind()
		if m.settings.UI.ShowStats {
			m.perf.sample(m.now())
			quiet = false
		}
		m.queue(m.pollCmd())
	case vaultReadyMsg:
		if msg.err != nil {
			m.opts.Logf("vault scan: %v", msg.err)
		}
		m.vaultRefresh.ready = true
		m.registry.NotifyVault()
		m.hintOutsideLinks()
		m.workspace.WarmFiles()
		m.considerSetupGuide()
		m.saveAdoptedMemory()
	case postMsg:
		for _, fn := range msg.fns {
			fn()
		}
	case timerMsg:
		m.scheduler.fire(m, msg.id)
	case asyncMsg:
		m.finishAsync(msg)
	case commandMsg:
		m.registry.Guard(msg.owner, func() { msg.done(msg.msg) })
	}
	m.raiseShellFailure()
	m.afterUpdate()
	if m.quitting {
		return m, tea.Quit
	}
	return m, m.flush()
}

type TerminateMsg struct{}

func (m *Model) terminate() {
	m.recoveryPath = m.workspace.WriteRecovery()
	m.saveSession()
	m.terminated, m.quitting = true, true
}

func (m *Model) KeepUnsaved() []string {
	if len(m.recoveryPath) == 0 {
		m.recoveryPath = m.workspace.WriteRecovery()
	}
	return m.recoveryPath
}

func (m *Model) Terminated() bool { return m.terminated }

func (m *Model) crashed(r any) {
	m.recoveryPath = m.workspace.WriteRecovery()
	m.opts.Logf("panic: %v\n%s", r, debug.Stack())
	panic(fmt.Sprintf("%v\n\n%s", r, debug.Stack()))
}

func (m *Model) noteInput() {
	m.lastInput = m.now()
	m.armIdleListeners()
}

func (m *Model) afterUpdate() {
	m.saveSessionOnTabChange()
	m.refreshCompletion()
	m.dropStaleHover()
	m.notifyCursorMoved()
	m.noteRefusedEdits()
	m.promptHeldExternalChanges()
	if !m.toasts.Empty() || m.overlaysAnimating() || len(m.busy) > 0 || m.autoScrolling() {
		m.ensureTicking()
	}
	if m.themeAnimated() {
		m.ensureThemeAnimTick()
	}
}

func (m *Model) refusalPending() bool {
	t := m.currentTab()
	return t != nil && !t.welcome && t.doc.Buffer().Refused() != t.refused
}

func (m *Model) noteRefusedEdits() {
	t := m.currentTab()
	if t == nil || t.welcome {
		return
	}
	if refused := t.doc.Buffer().Refused(); refused != t.refused {
		t.refused = refused
		m.setStatus(t.doc.Name() + " is read-only, so it cannot be changed")
	}
}

func (m *Model) notifyCursorMoved() {
	doc := m.activeDoc()
	if doc == nil {
		m.lastCursor = cursorSnapshot{}
		return
	}
	snapshot := cursorSnapshot{docID: doc.ID(), sel: doc.Buffer().Selection()}
	if snapshot == m.lastCursor {
		return
	}
	m.lastCursor = snapshot
	m.notePrimary(doc, snapshot.sel)
	if m.hover != nil && m.hover.shown {
		m.hover = nil
	}
	m.registry.NotifyCursor(doc)
}

func (m *Model) ensureTicking() {
	if m.ticking {
		return
	}
	m.ticking = true
	m.queue(tea.Tick(frameInterval, func(time.Time) tea.Msg { return frameMsg{} }))
}

func (m *Model) themeAnimated() bool {
	return m.focused && !m.settings.UI.ReducedMotion && m.activeTheme().HasAnimation()
}

func (m *Model) themePhase() float64 {
	th := m.activeTheme()
	if !th.HasAnimation() || m.settings.UI.ReducedMotion {
		return 0
	}
	return th.AnimationPhase(m.now().Sub(m.themeAnimStart).Milliseconds())
}

func (m *Model) startThemeAnim() tea.Cmd {
	if !m.themeAnimated() {
		return nil
	}
	m.themeAnimTicking = true
	return tea.Tick(themeAnimInterval, func(time.Time) tea.Msg { return themeAnimMsg{} })
}

func (m *Model) ensureThemeAnimTick() {
	if m.themeAnimTicking || !m.themeAnimated() {
		return
	}
	m.themeAnimTicking = true
	m.queue(tea.Tick(themeAnimInterval, func(time.Time) tea.Msg { return themeAnimMsg{} }))
}

func (m *Model) autoScrolling() bool {
	ed := m.activeEditor()
	return ed != nil && ed.AutoScrolling()
}

func (m *Model) advanceAnimations() {
	m.toasts.Advance(m.now())
	if len(m.busy) > 0 {
		m.spinnerTick++
	}
	if ed := m.activeEditor(); ed != nil && ed.AutoScrolling() {
		ed.AutoScrollTick()
	}
}

func (m *Model) pollCmd() tea.Cmd {
	return tea.Tick(pollInterval, func(time.Time) tea.Msg { return pollMsg{} })
}

func (m *Model) scanVaultCmd() tea.Cmd {
	ws := m.workspace
	return tea.Batch(m.flush(), func() tea.Msg { return vaultReadyMsg{err: ws.ScanVault(context.Background())} })
}

func (m *Model) keyEvent(msg tea.KeyPressMsg) plugin.KeyEvent {
	name := keys.Name(msg)
	if name == "ctrl+_" && !m.enhancedKeys {
		name = "ctrl+/"
	}
	return plugin.KeyEvent{Key: name, Text: keys.Text(msg), Press: msg}
}

func (m *Model) handleKey(msg tea.KeyPressMsg) {
	e := m.keyEvent(msg)
	if m.opts.DebugFaultIn != "" && e.Key == debugFaultKey {
		m.injectDebugFault()
		return
	}
	if m.layout.tooSmall {
		if e.Key == "ctrl+q" {
			m.requestQuit()
		}
		return
	}
	if o := m.guardedOverlay(e); o != nil {
		m.keyPastGuardedOverlay(o, func() { m.handleKey(msg) })
		return
	}
	if len(m.pendingKeys) > 0 && !m.modalOpen() && !m.menusOpen() {
		m.hover = nil
		m.resolveBinding(e)
		return
	}
	if m.dismissTransientOnEsc(e) {
		return
	}
	if h := m.hover; h != nil && h.shown && (e.Key == "pgup" || e.Key == "pgdown") {
		direction := 1
		if e.Key == "pgup" {
			direction = -1
		}
		if h.scrollBy(direction * max(1, h.page-1)) {
			return
		}
	}
	m.hover = nil
	if len(m.overlays) > 0 && !(m.menusOpen() && m.topOverlay().docked()) {
		if m.overlayKey(e) {
			return
		}
	}
	if m.context != nil {
		if !m.context.menu.HandleKey(e) && e.Key == "esc" {
			m.context = nil
		}
		return
	}
	if m.menuBar.IsOpen() {
		m.menuBar.HandleKey(e)
		return
	}
	if len(m.pendingKeys) == 0 {
		if m.completionKey(e) || m.focusedComponentKey(e) {
			return
		}
	}
	if m.viewMenuMnemonic(e) || m.resolveBinding(e) {
		return
	}
	if m.menuMnemonic(e) {
		return
	}
	m.typeText(e)
}

func (m *Model) dismissTransientOnEsc(e plugin.KeyEvent) bool {
	if e.Key != "esc" || m.popoverOpen() || m.menusOpen() {
		return false
	}
	if m.completion != nil {
		m.hideCompletion(true)
		return true
	}
	if m.hover != nil && m.hover.shown {
		m.hover = nil
		return true
	}
	return false
}

func (m *Model) focusedComponentKey(e plugin.KeyEvent) bool {
	if panel, ok := m.focusedPanel(); ok {
		if panel.Component.HandleKey(e) || m.clipboardKey(panel.Component, e) || m.stepDockTab(panel.Dock, e.Key) {
			return true
		}
		if e.Key == "esc" {
			m.setFocus(focusTarget{})
			return true
		}
		return false
	}
	t := m.currentTab()
	if t == nil || m.focus.kind != focusEditor {
		return false
	}
	if t.welcome {
		return m.welcomeKey(e)
	}
	if t.view != nil {
		handled := false
		m.registry.Guard(t.viewOwner, func() { handled = t.view.HandleKey(e) })
		return handled
	}
	return m.registry.InterceptKey(t.doc, e)
}

func (m *Model) resolveBinding(e plugin.KeyEvent) bool {
	result := m.keymap.Resolve(m.pendingKeys, e.Key, m.commandActive)
	switch {
	case result.Command != "":
		m.pendingKeys = nil
		m.runCommand(result.Command)
		return true
	case result.Pending:
		m.pendingKeys = append(m.pendingKeys, e.Key)
		pending := len(m.pendingKeys)
		m.scheduler.after(m, shellOwner, chordTimeout, func() {
			if len(m.pendingKeys) == pending {
				m.pendingKeys = nil
			}
		})
		return true
	case len(m.pendingKeys) > 0:
		m.pendingKeys = nil
		return true
	}
	return false
}

func (m *Model) commandActive(id string) bool {
	return m.commandInContext(id) && m.registry.CommandEnabled(id)
}

func (m *Model) commandInContext(id string) bool {
	cmd, ok := m.registry.Command(id)
	if !ok {
		return false
	}
	switch cmd.Scope {
	case plugin.ScopeEditor:
		return m.textEditorFocused()
	case plugin.ScopeView:
		return m.viewFocused(cmd.View)
	}
	return true
}

func (m *Model) viewFocused(viewID string) bool {
	t := m.currentTab()
	if t == nil || t.view == nil || m.focus.kind != focusEditor {
		return false
	}
	return viewID == plugin.AnyView || viewID == t.viewID
}

func (m *Model) shownKeys(id string) string {
	return m.keymap.ShownIn(id, m.enhancedKeys, m.commandActive)
}

func (m *Model) runCommand(id string) bool {
	cmd, ok := m.registry.Command(id)
	if !ok {
		return false
	}
	if cmd.Scope == plugin.ScopeEditor && m.activeEditor() == nil {
		return false
	}
	if cmd.Scope == plugin.ScopeView && !m.viewOpen(cmd.View) {
		return false
	}
	return m.registry.RunCommand(id)
}

func (m *Model) viewOpen(viewID string) bool {
	t := m.currentTab()
	return t != nil && t.view != nil && (viewID == plugin.AnyView || viewID == t.viewID)
}

func (m *Model) menuMnemonic(e plugin.KeyEvent) bool {
	if m.chromeHidden() || !e.Press.Mod.Contains(tea.ModAlt) || e.Press.Mod.Contains(tea.ModCtrl) || e.Press.Mod.Contains(tea.ModShift) {
		return false
	}
	r := e.Press.Code
	if !unicode.IsLetter(r) || unicode.IsUpper(r) {
		return false
	}
	m.context = nil
	m.syncMenuBar()
	return m.menuBar.OpenByMnemonic(r)
}

func (m *Model) typeText(e plugin.KeyEvent) {
	ed := m.activeEditor()
	if ed == nil || e.Text == "" || m.focus.kind != focusEditor {
		return
	}
	ed.InsertText(e.Text)
	if doc := m.activeDoc(); doc != nil {
		m.registry.NotifyTextInput(doc, e.Text)
	}
}

func (m *Model) handlePaste(text string) {
	text = cleanPastedText(text)
	if text == "" {
		return
	}
	if o := m.topOverlay(); o != nil {
		handled := false
		if p, ok := o.spec.Component.(plugin.Paster); ok {
			handled = p.HandlePaste(text)
		}
		if handled || !o.docked() {
			return
		}
	}
	if m.menusOpen() {
		return
	}
	if panel, ok := m.focusedPanel(); ok {
		if p, ok := panel.Component.(plugin.Paster); ok {
			p.HandlePaste(text)
		}
		return
	}
	t := m.currentTab()
	if t == nil || t.welcome {
		return
	}
	if t.view != nil {
		if p, ok := t.view.(plugin.Paster); ok {
			m.registry.Guard(t.viewOwner, func() { p.HandlePaste(text) })
		}
		return
	}
	if m.registry.InterceptPaste(t.doc, text) {
		return
	}
	t.ed.Paste(text)
}

type clickTracker struct {
	x, y   int
	button draw.MouseButton
	at     time.Time
	count  int
	held   draw.MouseButton
}

const doubleClickWindow = 400 * time.Millisecond

func (c *clickTracker) press(x, y int, button draw.MouseButton, now time.Time) int {
	if button == c.button && x == c.x && y == c.y && now.Sub(c.at) <= doubleClickWindow && c.count < 3 {
		c.count++
	} else {
		c.count = 1
	}
	c.x, c.y, c.button, c.at, c.held = x, y, button, now, button
	return c.count
}

func mouseButton(b tea.MouseButton) draw.MouseButton {
	switch b {
	case tea.MouseLeft:
		return draw.ButtonLeft
	case tea.MouseMiddle:
		return draw.ButtonMiddle
	case tea.MouseRight:
		return draw.ButtonRight
	}
	return draw.ButtonNone
}

func (m *Model) dropHoverUnlessOver(x, y int) {
	if h := m.hover; h != nil && h.shown && h.rect.Contains(x, y) {
		return
	}
	m.hover = nil
}

func (m *Model) handleMouse(mouse tea.Mouse, action draw.MouseAction) {
	if m.layout.tooSmall {
		return
	}
	e := draw.MouseEvent{
		X: mouse.X, Y: mouse.Y, Action: action, Button: mouseButton(mouse.Button),
		Shift: mouse.Mod.Contains(tea.ModShift), Alt: mouse.Mod.Contains(tea.ModAlt), Ctrl: mouse.Mod.Contains(tea.ModCtrl),
	}
	switch action {
	case draw.MousePress:
		e.Clicks = m.clicks.press(e.X, e.Y, e.Button, m.now())
		m.dismissPopoversOutside(e.X, e.Y)
		m.focusRegionAt(e.X, e.Y)
		m.dropHoverUnlessOver(e.X, e.Y)
	case draw.MouseRelease:
		e.Clicks = m.clicks.count
		if e.Button == draw.ButtonNone {
			e.Button = m.clicks.held
		}
		m.clicks.held = draw.ButtonNone
	case draw.MouseDrag:
		if m.clicks.held == draw.ButtonNone || !m.zones.Capturing() {
			e.Action = draw.MouseHover
			e.Button = draw.ButtonNone
		} else {
			e.Button = m.clicks.held
			e.Clicks = m.clicks.count
		}
	case draw.MouseWheel:
		m.dropHoverUnlessOver(e.X, e.Y)
		switch mouse.Button {
		case tea.MouseWheelUp:
			e.WheelY = -1
		case tea.MouseWheelDown:
			e.WheelY = 1
		case tea.MouseWheelLeft:
			e.WheelX = -1
		case tea.MouseWheelRight:
			e.WheelX = 1
		}
		e.Button = draw.ButtonNone
	}
	m.zones.Dispatch(e)
	if m.replayPress {
		m.replayPress = false
		m.render().CommitZones(&m.zones)
		m.focusRegionAt(e.X, e.Y)
		m.zones.Dispatch(e)
	}
}

func (m *Model) focusRegionAt(x, y int) {
	if m.modalOpen() || m.menusOpen() {
		return
	}
	l := m.layout
	switch {
	case l.editor.Contains(x, y):
		m.setFocus(focusTarget{})
	case l.left.Contains(x, y):
		m.focusDock(plugin.DockLeft)
	case l.right.Contains(x, y):
		m.focusDock(plugin.DockRight)
	case l.bottom.Contains(x, y):
		m.focusDock(plugin.DockBottom)
	}
}

func (m *Model) focusDock(dock plugin.Dock) {
	if p, ok := m.dockPanel(dock); ok {
		m.setFocus(focusTarget{kind: focusPanel, panel: p.ID})
	}
}
