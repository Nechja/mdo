package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type probeComponent struct {
	handles []string
	keys    []string
	mouse   []draw.MouseEvent
}

func (c *probeComponent) Draw(canvas draw.Canvas, focused bool) {}

func (c *probeComponent) HandleKey(e plugin.KeyEvent) bool {
	c.keys = append(c.keys, e.Key)
	return slices.Contains(c.handles, e.Key)
}

func (c *probeComponent) HandleMouse(e plugin.MouseEvent) bool {
	c.mouse = append(c.mouse, e)
	return true
}

func (c *probeComponent) takeKeys() string {
	out := strings.Join(c.keys, " ")
	c.keys = nil
	return out
}

type probe struct {
	host      plugin.Host
	ran       map[string]int
	panel     *probeComponent
	docks     []plugin.Dock
	intercept string
}

func newProbe(docks ...plugin.Dock) *probe {
	return &probe{ran: map[string]int{}, panel: &probeComponent{handles: []string{"x", "f9"}}, docks: docks}
}

func (p *probe) Manifest() plugin.Manifest { return plugin.Manifest{ID: "probe", Name: "Probe"} }

func (p *probe) command(id string, scope plugin.Scope, keys ...string) {
	p.host.AddCommand(plugin.Command{ID: id, Title: id, Scope: scope, Keys: keys, Run: func() { p.ran[id]++ }})
}

func (p *probe) Activate(h plugin.Host) {
	p.host = h
	p.command("probe.global", plugin.ScopeGlobal, "f6")
	p.command("probe.editor", plugin.ScopeEditor, "f7")
	p.command("probe.shared-global", plugin.ScopeGlobal, "f8")
	p.command("probe.shared-editor", plugin.ScopeEditor, "f8")
	p.command("probe.panel-key", plugin.ScopeGlobal, "f9")
	p.command("probe.prefix", plugin.ScopeGlobal, "ctrl+k")
	p.command("probe.chord", plugin.ScopeGlobal, "ctrl+k w")
	h.AddMenuItems(plugin.MenuFile, 10, plugin.CommandItem("probe.global"))
	h.AddKeyInterceptor(0, func(_ plugin.Document, e plugin.KeyEvent) bool { return e.Key == p.intercept })
	for _, dock := range p.docks {
		id := [...]string{"probe.left", "probe.right", "probe.bottom"}[dock]
		component := plugin.Component(&probeComponent{})
		if dock == plugin.DockLeft {
			component = p.panel
		}
		h.AddPanel(plugin.Panel{ID: id, Title: "Probe", Dock: dock, Component: component})
	}
}

func (p *probe) took(id string) int {
	n := p.ran[id]
	p.ran[id] = 0
	return n
}

func openHarness(t *testing.T, content string, p *probe) (*harness, *buffer.Buffer) {
	t.Helper()
	h := newHarness(t, map[string]string{"note.md": content}, p)
	doc, err := h.m.openPath(filepath.Join(h.root, "note.md"))
	if err != nil {
		t.Fatal(err)
	}
	h.m.View()
	return h, doc.Buffer()
}

func (h *harness) press(code rune) { h.key(code, 0, "") }

func (h *harness) resize(w, height int) frameLayout {
	h.send(tea.WindowSizeMsg{Width: w, Height: height})
	return h.m.computeLayout()
}

func TestTypedTextAndEditorScopedCommandsReachTheFocusedEditor(t *testing.T) {
	p := newProbe()
	h, buf := openHarness(t, "", p)
	h.typeText("hi")
	if buf.Text() != "hi" {
		t.Fatalf("buffer = %q", buf.Text())
	}
	h.press(tea.KeyF7)
	h.press(tea.KeyF6)
	if p.took("probe.editor") != 1 || p.took("probe.global") != 1 {
		t.Fatal("both the editor-scoped and the global command must run while the editor is focused")
	}
	h.press(tea.KeyF8)
	if p.took("probe.shared-editor") != 1 || p.took("probe.shared-global") != 0 {
		t.Fatal("the last registered active command wins a shared key")
	}
}

func TestKeyInterceptorRunsBeforeCommandsAndTyping(t *testing.T) {
	p := newProbe()
	h, buf := openHarness(t, "", p)
	p.intercept = "f6"
	h.press(tea.KeyF6)
	if p.took("probe.global") != 0 {
		t.Fatal("a consuming key interceptor must stop the key before the keymap")
	}
	p.intercept = "a"
	h.typeText("ab")
	if buf.Text() != "b" {
		t.Fatalf("an intercepted key must not be typed, buffer = %q", buf.Text())
	}
	p.intercept = ""
	h.press(tea.KeyF6)
	if p.took("probe.global") != 1 {
		t.Fatal("keys the interceptor ignores still reach commands")
	}
}

func TestFocusedPanelGetsKeysFirstAndUnhandledOnesFallToGlobalCommands(t *testing.T) {
	p := newProbe(plugin.DockLeft)
	h, buf := openHarness(t, "", p)
	p.host.FocusPanel("probe.left")
	h.m.View()
	if _, ok := h.m.focusedPanel(); !ok {
		t.Fatal("panel did not take focus")
	}
	h.typeText("x")
	h.press(tea.KeyF9)
	if got := p.panel.takeKeys(); got != "x f9" {
		t.Fatalf("panel keys = %q", got)
	}
	if p.took("probe.panel-key") != 0 {
		t.Fatal("a key handled by the panel must not run the command bound to it")
	}
	h.press(tea.KeyF6)
	if got := p.panel.takeKeys(); got != "f6" || p.took("probe.global") != 1 {
		t.Fatalf("an unhandled key is offered to the panel (%q) and then runs the global command", got)
	}
	h.press(tea.KeyF7)
	if p.took("probe.editor") != 0 {
		t.Fatal("editor-scoped commands must not fire while a panel is focused")
	}
	h.press(tea.KeyF8)
	if p.took("probe.shared-global") != 1 || p.took("probe.shared-editor") != 0 {
		t.Fatal("with a panel focused a shared key falls through to the global command")
	}
	h.typeText("zx")
	if buf.Text() != "" {
		t.Fatalf("typing with a panel focused must not edit the document, buffer = %q", buf.Text())
	}
	p.panel.takeKeys()
	h.press(tea.KeyEscape)
	if _, ok := h.m.focusedPanel(); ok || h.m.focus.kind != focusEditor {
		t.Fatal("esc in a panel that does not handle it returns focus to the editor")
	}
	h.press(tea.KeyF7)
	h.typeText("x")
	if p.took("probe.editor") != 1 || buf.Text() != "x" || p.panel.takeKeys() != "esc" {
		t.Fatalf("after leaving the panel the editor gets keys again, buffer = %q", buf.Text())
	}
}

func TestModalOverlaySwallowsEveryKey(t *testing.T) {
	p := newProbe(plugin.DockLeft)
	h, buf := openHarness(t, "", p)
	body := &probeComponent{}
	closed := 0
	handle := p.host.OpenOverlay(plugin.Overlay{Component: body, Modal: true, Width: 20, Height: 3, OnClose: func() { closed++ }})
	h.press(tea.KeyF6)
	h.press(tea.KeyF7)
	h.typeText("a")
	h.key('f', tea.ModAlt, "")
	if got := body.takeKeys(); got != "f6 f7 a alt+f" {
		t.Fatalf("overlay keys = %q", got)
	}
	if p.took("probe.global")+p.took("probe.editor") != 0 || buf.Text() != "" || h.m.menuBar.IsOpen() {
		t.Fatalf("a modal overlay must swallow commands, typing and menu mnemonics; buffer = %q", buf.Text())
	}
	if p.panel.takeKeys() != "" {
		t.Fatal("panels must not see keys while an overlay is open")
	}
	h.press(tea.KeyEscape)
	if handle.Open() || closed != 1 || len(h.m.overlays) != 0 {
		t.Fatalf("esc closes the overlay exactly once, closed = %d", closed)
	}
	h.press(tea.KeyF6)
	h.typeText("a")
	if p.took("probe.global") != 1 || buf.Text() != "a" {
		t.Fatal("keys flow normally again after the overlay closed")
	}
}

func TestOverlayHandlingAKeyStopsItAndNonModalLetsOthersThrough(t *testing.T) {
	p := newProbe()
	h, buf := openHarness(t, "", p)
	body := &probeComponent{handles: []string{"f6", "esc"}}
	handle := p.host.OpenOverlay(plugin.Overlay{Component: body, Width: 20, Height: 3})
	h.press(tea.KeyF6)
	if p.took("probe.global") != 0 {
		t.Fatal("a key handled by the overlay must not run a command")
	}
	h.press(tea.KeyF7)
	h.typeText("a")
	if p.took("probe.editor") != 1 || buf.Text() != "a" {
		t.Fatalf("keys a non-modal overlay ignores reach the editor, buffer = %q", buf.Text())
	}
	h.press(tea.KeyEscape)
	if !handle.Open() {
		t.Fatal("an overlay that handles esc itself stays open")
	}
	upper := &probeComponent{}
	p.host.OpenOverlay(plugin.Overlay{Component: upper, Modal: true, Width: 10, Height: 2})
	body.takeKeys()
	h.press(tea.KeyF6)
	if upper.takeKeys() != "f6" || body.takeKeys() != "" {
		t.Fatal("only the topmost overlay receives keys")
	}
	h.press(tea.KeyEscape)
	if len(h.m.overlays) != 1 || !handle.Open() {
		t.Fatal("esc closes the topmost overlay first")
	}
}

func TestOpenMenuSwallowsKeysUntilClosed(t *testing.T) {
	p := newProbe()
	h, buf := openHarness(t, "", p)
	h.m.openMenu(plugin.MenuFile)
	h.m.View()
	h.press(tea.KeyF6)
	h.typeText("z")
	if p.took("probe.global") != 0 || buf.Text() != "" || !h.m.menuBar.IsOpen() {
		t.Fatalf("an open menu swallows shortcuts and typing, buffer = %q", buf.Text())
	}
	h.press(tea.KeyEscape)
	if h.m.menuBar.IsOpen() {
		t.Fatal("esc closes the menu")
	}
	h.m.openMenu(plugin.MenuFile)
	h.press(tea.KeyEnter)
	if p.took("probe.global") != 1 || h.m.menuBar.IsOpen() {
		t.Fatal("enter runs the highlighted menu item and closes the menu")
	}
}

func TestChordPrefixWaitsThenResolvesOrCancels(t *testing.T) {
	p := newProbe()
	h, buf := openHarness(t, "", p)
	h.key('k', tea.ModCtrl, "")
	if p.took("probe.prefix") != 0 || !slices.Equal(h.m.pendingKeys, []string{"ctrl+k"}) {
		t.Fatalf("ctrl+k must wait for the chord, pending = %v", h.m.pendingKeys)
	}
	if status := lastLine(h.screen()); !strings.Contains(status, "Ctrl+K") {
		t.Fatalf("the status bar must show the pending chord, got %q", status)
	}
	h.typeText("w")
	if p.took("probe.chord") != 1 || buf.Text() != "" || len(h.m.pendingKeys) != 0 {
		t.Fatalf("ctrl+k w runs the chord command without typing, buffer = %q", buf.Text())
	}
	h.key('k', tea.ModCtrl, "")
	h.typeText("q")
	if p.took("probe.chord")+p.took("probe.prefix") != 0 || buf.Text() != "" || len(h.m.pendingKeys) != 0 {
		t.Fatalf("an unknown second key cancels the chord and is swallowed, buffer = %q", buf.Text())
	}
	h.typeText("q")
	if buf.Text() != "q" {
		t.Fatalf("typing works again after a cancelled chord, buffer = %q", buf.Text())
	}
	if strings.Contains(lastLine(h.screen()), "Ctrl+K") {
		t.Fatal("the pending chord must disappear from the status bar")
	}
}

func lastLine(screen string) string {
	lines := strings.Split(screen, "\n")
	return lines[len(lines)-1]
}

func TestClickTrackerCountsByTimePositionAndButton(t *testing.T) {
	start := time.Unix(1000, 0)
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	type click struct {
		x, y   int
		button draw.MouseButton
		ms     int
		want   int
	}
	sequences := map[string][]click{
		"double then triple then restart": {
			{5, 5, draw.ButtonLeft, 0, 1}, {5, 5, draw.ButtonLeft, 100, 2}, {5, 5, draw.ButtonLeft, 200, 3}, {5, 5, draw.ButtonLeft, 300, 1}, {5, 5, draw.ButtonLeft, 400, 2},
		},
		"window is measured from the previous click": {
			{5, 5, draw.ButtonLeft, 0, 1}, {5, 5, draw.ButtonLeft, 390, 2}, {5, 5, draw.ButtonLeft, 780, 3},
		},
		"exactly at the window still counts": {
			{5, 5, draw.ButtonLeft, 0, 1}, {5, 5, draw.ButtonLeft, 400, 2},
		},
		"too slow restarts": {
			{5, 5, draw.ButtonLeft, 0, 1}, {5, 5, draw.ButtonLeft, 401, 1}, {5, 5, draw.ButtonLeft, 500, 2},
		},
		"moving one cell restarts": {
			{5, 5, draw.ButtonLeft, 0, 1}, {6, 5, draw.ButtonLeft, 50, 1}, {6, 6, draw.ButtonLeft, 100, 1}, {6, 6, draw.ButtonLeft, 150, 2},
		},
		"another button restarts": {
			{5, 5, draw.ButtonLeft, 0, 1}, {5, 5, draw.ButtonRight, 50, 1}, {5, 5, draw.ButtonRight, 100, 2}, {5, 5, draw.ButtonLeft, 150, 1},
		},
	}
	for name, sequence := range sequences {
		var tracker clickTracker
		for i, c := range sequence {
			if got := tracker.press(c.x, c.y, c.button, at(c.ms)); got != c.want {
				t.Errorf("%s: click %d counted %d, want %d", name, i, got, c.want)
			}
		}
	}
}

func runeIndex(line, needle string) int {
	i := strings.Index(line, needle)
	if i < 0 {
		return -1
	}
	return len([]rune(line[:i]))
}

func TestDoubleAndTripleClickSelectWordAndLineOnlyAtTheSamePosition(t *testing.T) {
	p := newProbe()
	h, buf := openHarness(t, "alpha beta gamma\nsecond line\n", p)
	rows := strings.Split(h.screen(), "\n")
	y := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, "alpha beta gamma") })
	if y < 0 {
		t.Fatalf("document not on screen:\n%s", h.screen())
	}
	x := runeIndex(rows[y], "beta") + 1
	h.click(x, y)
	if buf.HasSelection() {
		t.Fatalf("a single click selects nothing, got %q", buf.SelectedText())
	}
	h.click(x, y)
	if buf.SelectedText() != "beta" {
		t.Fatalf("double click selects the word, got %q", buf.SelectedText())
	}
	h.click(x, y)
	if got := strings.TrimRight(buf.SelectedText(), "\n"); got != "alpha beta gamma" {
		t.Fatalf("triple click selects the line, got %q", buf.SelectedText())
	}
	h.click(x, y)
	if buf.HasSelection() {
		t.Fatalf("a fourth click starts over with a plain click, got %q", buf.SelectedText())
	}
	h.click(x+7, y)
	if buf.HasSelection() {
		t.Fatalf("a quick click at another position is a single click, got %q", buf.SelectedText())
	}
	h.click(x+7, y)
	if buf.SelectedText() != "gamma" {
		t.Fatalf("double click at the new position selects that word, got %q", buf.SelectedText())
	}
}

func TestClickCountAndButtonAreDeliveredToPanelsOnPressAndRelease(t *testing.T) {
	p := newProbe(plugin.DockLeft)
	h, _ := openHarness(t, "text", p)
	h.click(5, 8)
	h.click(5, 8)
	h.send(tea.MouseClickMsg{X: 6, Y: 8, Button: tea.MouseRight})
	h.send(tea.MouseReleaseMsg{X: 6, Y: 8, Button: tea.MouseNone})
	type seen struct {
		action draw.MouseAction
		button draw.MouseButton
		clicks int
	}
	var got []seen
	for _, e := range p.panel.mouse {
		got = append(got, seen{e.Action, e.Button, e.Clicks})
	}
	want := []seen{
		{draw.MousePress, draw.ButtonLeft, 1}, {draw.MouseRelease, draw.ButtonLeft, 1},
		{draw.MousePress, draw.ButtonLeft, 2}, {draw.MouseRelease, draw.ButtonLeft, 2},
		{draw.MousePress, draw.ButtonRight, 1}, {draw.MouseRelease, draw.ButtonRight, 1},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("panel mouse events = %+v\nwant %+v", got, want)
	}
	if first := p.panel.mouse[0]; first.ScreenX != 5 || first.ScreenY != 8 || first.Y != 8-h.m.layout.left.Y-1 {
		t.Fatalf("panel coordinates must be relative to the panel body, got %+v", first)
	}
	if _, ok := h.m.focusedPanel(); !ok {
		t.Fatal("clicking a panel focuses it")
	}
	h.click(h.m.layout.editor.X+10, h.m.layout.editor.Y+1)
	if h.m.focus.kind != focusEditor {
		t.Fatal("clicking the editor focuses it again")
	}
}

func TestMotionWithoutPressIsHoverAndWithPressIsDrag(t *testing.T) {
	p := newProbe(plugin.DockLeft)
	h, _ := openHarness(t, "text", p)
	h.send(tea.MouseMotionMsg{X: 4, Y: 8})
	h.send(tea.MouseClickMsg{X: 4, Y: 8, Button: tea.MouseLeft})
	h.send(tea.MouseMotionMsg{X: 60, Y: 20, Button: tea.MouseLeft})
	h.send(tea.MouseReleaseMsg{X: 60, Y: 20, Button: tea.MouseLeft})
	h.send(tea.MouseMotionMsg{X: 5, Y: 9})
	var actions []draw.MouseAction
	for _, e := range p.panel.mouse {
		actions = append(actions, e.Action)
	}
	want := []draw.MouseAction{draw.MouseHover, draw.MousePress, draw.MouseDrag, draw.MouseRelease, draw.MouseHover}
	if !slices.Equal(actions, want) {
		t.Fatalf("actions = %v, want %v", actions, want)
	}
	if drag := p.panel.mouse[2]; drag.Button != draw.ButtonLeft || drag.ScreenX != 60 {
		t.Fatalf("a drag keeps the pressed button and is captured outside the panel, got %+v", drag)
	}
}

func TestLayoutRowsAndSidebarAtComfortableSize(t *testing.T) {
	h := newHarness(t, nil, newProbe(plugin.DockLeft))
	l := h.resize(100, 30)
	if l.tooSmall || l.menuBar != (draw.Rect{W: 100, H: 1}) || l.tabBar != (draw.Rect{Y: 1, W: 100, H: 1}) || l.statusBar != (draw.Rect{Y: 29, W: 100, H: 1}) {
		t.Fatalf("chrome rows = %+v", l)
	}
	if l.left != (draw.Rect{Y: 2, W: 28, H: 27}) || l.editor != (draw.Rect{X: 28, Y: 2, W: 72, H: 27}) {
		t.Fatalf("left = %+v editor = %+v", l.left, l.editor)
	}
}

func TestSideDocksCollapseBelowTheThreshold(t *testing.T) {
	h := newHarness(t, nil, newProbe(plugin.DockLeft))
	if l := h.resize(64, 20); l.left.W != 28 || l.editor.W != 36 {
		t.Fatalf("at 64 columns the sidebar still shows: left = %+v editor = %+v", l.left, l.editor)
	}
	l := h.resize(63, 20)
	if !l.left.Empty() || l.editor != (draw.Rect{Y: 2, W: 63, H: 17}) {
		t.Fatalf("below 64 columns the sidebar collapses: left = %+v editor = %+v", l.left, l.editor)
	}
	if !h.m.docks[plugin.DockLeft].visible {
		t.Fatal("collapsing for lack of space must not change the user's sidebar preference")
	}
	if l := h.resize(100, 20); l.left.W != 28 {
		t.Fatalf("the sidebar returns when there is room again, left = %+v", l.left)
	}
	h.m.docks[plugin.DockLeft].size = 80
	if l := h.resize(70, 20); l.left.W != 46 || l.editor.W != minEditorWidth {
		t.Fatalf("an oversized sidebar leaves the minimum editor width: left = %+v editor = %+v", l.left, l.editor)
	}
}

func TestBottomDockCollapsesWhenTheEditorWouldGetTooShort(t *testing.T) {
	h := newHarness(t, nil, newProbe(plugin.DockBottom))
	h.m.docks[plugin.DockBottom].visible = true
	if l := h.resize(80, 30); l.bottom != (draw.Rect{Y: 19, W: 80, H: 10}) || l.editor.H != 17 {
		t.Fatalf("bottom = %+v editor = %+v", l.bottom, l.editor)
	}
	if l := h.resize(80, 16); l.bottom.H != 6 || l.editor.H != 7 {
		t.Fatalf("the bottom dock takes at most half of the body: bottom = %+v editor = %+v", l.bottom, l.editor)
	}
	if l := h.resize(80, 10); l.bottom.H != 3 || l.editor.H != 4 {
		t.Fatalf("a short terminal shrinks the bottom dock: bottom = %+v editor = %+v", l.bottom, l.editor)
	}
	if l := h.resize(80, 9); !l.bottom.Empty() || l.editor.H != 6 {
		t.Fatalf("too short for a bottom dock: bottom = %+v editor = %+v", l.bottom, l.editor)
	}
}

func rectsOverlap(a, b draw.Rect) bool { return !a.Empty() && !b.Empty() && !a.Intersect(b).Empty() }

func TestLayoutTilesTheScreenAtEverySize(t *testing.T) {
	h := newHarness(t, nil, newProbe(plugin.DockLeft, plugin.DockRight, plugin.DockBottom))
	for dock := range h.m.docks {
		h.m.docks[dock].visible = true
	}
	for _, sizes := range [][3]int{{28, 32, 10}, {80, 120, 60}, {12, 12, 3}} {
		h.m.docks[plugin.DockLeft].size, h.m.docks[plugin.DockRight].size, h.m.docks[plugin.DockBottom].size = sizes[0], sizes[1], sizes[2]
		for w := minWidth; w <= 150; w++ {
			for height := minHeight; height <= 40; height++ {
				l := h.resize(w, height)
				if l.tooSmall {
					t.Fatalf("%dx%d reported too small", w, height)
				}
				if l.editor.W < minEditorWidth || l.editor.H < minEditorHeight {
					t.Fatalf("%dx%d docks %v: editor squeezed to %+v", w, height, sizes, l.editor)
				}
				parts := []draw.Rect{l.menuBar, l.tabBar, l.statusBar, l.left, l.right, l.bottom, l.editor}
				area := 0
				for i, part := range parts {
					if part.Empty() {
						continue
					}
					area += part.W * part.H
					if part.Intersect(l.screen) != part {
						t.Fatalf("%dx%d docks %v: %+v leaves the screen", w, height, sizes, part)
					}
					for _, other := range parts[i+1:] {
						if rectsOverlap(part, other) {
							t.Fatalf("%dx%d docks %v: %+v overlaps %+v", w, height, sizes, part, other)
						}
					}
				}
				if area != w*height {
					t.Fatalf("%dx%d docks %v: layout covers %d of %d cells: %+v", w, height, sizes, area, w*height, l)
				}
				if w < sideDockMinScreen && (!l.left.Empty() || !l.right.Empty()) {
					t.Fatalf("%dx%d: side docks must collapse on narrow screens", w, height)
				}
			}
		}
	}
}

func TestTooSmallThresholdAndInputIsIgnoredExceptQuit(t *testing.T) {
	p := newProbe(plugin.DockLeft)
	h, buf := openHarness(t, "", p)
	for _, size := range [][2]int{{23, 6}, {24, 5}, {20, 5}, {10, 3}, {1, 1}, {0, 0}} {
		if l := h.resize(size[0], size[1]); !l.tooSmall {
			t.Fatalf("%dx%d must be too small", size[0], size[1])
		}
	}
	h.resize(23, 6)
	if screen := h.screen(); !strings.Contains(screen, "Terminal too small") || strings.Contains(screen, "File") {
		t.Fatalf("too-small screen:\n%s", screen)
	}
	h.typeText("a")
	h.press(tea.KeyF6)
	h.click(3, 3)
	if buf.Text() != "" || p.took("probe.global") != 0 || len(p.panel.mouse) != 0 {
		t.Fatal("input must be ignored while the terminal is too small")
	}
	if l := h.resize(24, 6); l.tooSmall || l.editor != (draw.Rect{Y: 2, W: 24, H: 3}) {
		t.Fatalf("24x6 is the smallest usable size, layout = %+v", l)
	}
	if strings.Contains(h.screen(), "too small") {
		t.Fatal("24x6 must render the editor")
	}
	h.typeText("a")
	if buf.Text() != "a" {
		t.Fatalf("typing works at the minimum size, buffer = %q", buf.Text())
	}
	buf.Undo()
	h.resize(20, 5)
	h.key('q', tea.ModCtrl, "")
	if !h.m.quitting {
		t.Fatal("ctrl+q must still quit while the terminal is too small")
	}
}

func TestZenModeUsesTheWholeScreenAndCentresOnWideTerminals(t *testing.T) {
	p := newProbe(plugin.DockLeft)
	h, buf := openHarness(t, "zen text", p)
	h.m.zen = true
	l := h.resize(zenAutoMin+8, 30)
	if l.editor != (draw.Rect{W: zenAutoMin + 8, H: 29}) || l.zenFooter != (draw.Rect{Y: 29, W: zenAutoMin + 8, H: 1}) || !l.left.Empty() || !l.menuBar.Empty() || !l.statusBar.Empty() || !l.tabBar.Empty() {
		t.Fatalf("zen at %d columns = %+v", zenAutoMin+8, l)
	}
	for w, want := range map[int]int{zenAutoMin + 9: zenAutoMin, 120: 90, 121: 90, 160: 120, 200: zenAutoMax, 250: zenAutoMax} {
		l := h.resize(w, 36)
		leftMargin, rightMargin := l.editor.X, w-l.editor.Right()
		if l.editor.W != want || l.editor.Y != 0 || l.editor.H != 35 || leftMargin < 4 || rightMargin-leftMargin < 0 || rightMargin-leftMargin > 1 {
			t.Fatalf("zen at %d columns: editor = %+v margins %d/%d, want width %d", w, l.editor, leftMargin, rightMargin, want)
		}
	}
	h.m.settings.UI.ZenWidth = 100
	if l := h.resize(200, 36); l.editor.W != 100 {
		t.Fatalf("a set zen width is used as is: %+v", l.editor)
	}
	h.m.settings.UI.ZenWidth = 0
	h.resize(120, 36)
	rows := strings.Split(h.screen(), "\n")
	if len(rows) != 36 || runeIndex(rows[0], "zen text") < 12 || strings.Contains(h.screen(), "File") || strings.Contains(h.screen(), "Probe") {
		t.Fatalf("zen screen must show only the centred document:\n%s", rows[0])
	}
	h.key('f', tea.ModAlt, "")
	if h.m.menuBar.IsOpen() {
		t.Fatal("alt+letter must not open the hidden menu bar in zen mode")
	}
	h.typeText("!")
	if buf.Text() != "!zen text" {
		t.Fatalf("typing still works in zen mode, buffer = %q", buf.Text())
	}
	if l := h.resize(20, 5); !l.tooSmall {
		t.Fatal("zen mode keeps the too-small guard")
	}
	h.m.zen = false
	if l := h.resize(120, 36); l.left.W != 28 || l.menuBar.H != 1 || l.statusBar.Y != 35 {
		t.Fatalf("leaving zen restores the chrome: %+v", l)
	}
	h.key('f', tea.ModAlt, "")
	if !h.m.menuBar.IsOpen() {
		t.Fatal("alt+f opens the File menu outside zen mode")
	}
}

func TestRenderingSurvivesEverySmallSizeWithOverlaysAndMenusOpen(t *testing.T) {
	p := newProbe(plugin.DockLeft, plugin.DockRight, plugin.DockBottom)
	h, _ := openHarness(t, strings.Repeat("日本語 wide text line\n", 50), p)
	for dock := range h.m.docks {
		h.m.docks[dock].visible = true
	}
	sizes := [][2]int{{120, 36}, {64, 20}, {63, 20}, {44, 12}, {30, 8}, {24, 6}, {23, 6}, {24, 5}, {10, 3}, {2, 2}, {1, 1}, {0, 0}, {300, 2}, {2, 300}, {120, 36}}
	states := []struct {
		name  string
		enter func()
	}{
		{"plain", func() {}},
		{"menu", func() { h.m.openMenu(plugin.MenuFile) }},
		{"context", func() { h.m.popupMenu(500, 500, []plugin.MenuItem{plugin.CommandItem("probe.global")}) }},
		{"overlay", func() {
			p.host.OpenOverlay(plugin.Overlay{Component: &probeComponent{}, Title: "A fairly long overlay title", Modal: true, Width: 60, Height: 20})
		}},
		{"confirm", func() {
			p.host.Confirm(plugin.ConfirmOptions{Title: "Confirm", Message: strings.Repeat("long message ", 30), Buttons: []plugin.Button{{Label: "Yes"}, {Label: "No"}}})
		}},
		{"toast", func() { p.host.Toast(plugin.ToastError, strings.Repeat("something failed ", 12)) }},
		{"zen", func() { h.m.zen = true }},
	}
	for _, state := range states {
		name := state.name
		state.enter()
		for _, size := range sizes {
			h.resize(size[0], size[1])
			screen := h.screen()
			rows := strings.Split(screen, "\n")
			if size[1] > 0 && len(rows) != size[1] {
				t.Fatalf("%s at %dx%d rendered %d rows", name, size[0], size[1], len(rows))
			}
			for _, row := range rows {
				if draw.TextWidth(row) > size[0] {
					t.Fatalf("%s at %dx%d: row wider than the screen: %q", name, size[0], size[1], row)
				}
			}
			if cur := h.m.render().Cursor(); cur.Visible && (cur.X >= size[0] || cur.Y >= size[1]) {
				t.Fatalf("%s at %dx%d: cursor outside the screen at %d,%d", name, size[0], size[1], cur.X, cur.Y)
			}
			h.send(tea.MouseMotionMsg{X: size[0] / 2, Y: size[1] / 2})
			h.click(size[0]-1, size[1]-1)
		}
		h.m.zen = false
		h.m.closeMenus()
		for len(h.m.overlays) > 0 {
			h.m.overlays[0].Close()
		}
	}
}

type leaky struct{ host plugin.Host }

func (l *leaky) Manifest() plugin.Manifest { return plugin.Manifest{ID: "leaky", Name: "Leaky"} }

func (l *leaky) Activate(h plugin.Host) {
	l.host = h
	h.AddCommand(plugin.Command{ID: "leaky.work", Title: "Work", Run: func() {
		h.Busy("Leaky is working")
		h.PreviewTheme(h.Themes().GetOrDefault("trans-light"))
	}})
	h.AddStatusSegment(plugin.StatusSegment{ID: "leaky.segment", Side: plugin.SideLeft, Text: func() string { return "leaky segment" }})
}

func TestACrashedPluginLeavesNoSpinnerPreviewOrSegmentBehind(t *testing.T) {
	l := &leaky{}
	h := newHarness(t, map[string]string{"a.md": "text\n"}, l)
	h.m.hostFor("bystander").Busy("Someone else is working")
	real := h.m.activeTheme().ID
	l.host.RunCommand("leaky.work")
	h.send(nil)
	if h.m.activeTheme().ID != "trans-light" || len(h.m.busy) != 2 || !strings.Contains(h.screen(), "leaky segment") {
		t.Fatalf("the plugin's work is not visible before the crash: theme %s, %d busy", h.m.activeTheme().ID, len(h.m.busy))
	}
	if !h.m.registry.InjectFault("leaky") {
		t.Fatal("a running plugin refused the injected fault")
	}
	h.send(nil)
	screen := h.screen()
	if !strings.Contains(screen, "Plugin Leaky crashed and was disabled") {
		t.Fatalf("no crash toast:\n%s", screen)
	}
	if h.m.activeTheme().ID != real {
		t.Errorf("the crashed plugin's theme preview is still showing: %s", h.m.activeTheme().ID)
	}
	if len(h.m.busy) != 1 || h.m.busy[0].label != "Someone else is working" {
		t.Errorf("busy tasks after the crash: %+v", h.m.busy)
	}
	if strings.Contains(screen, "leaky segment") || strings.Contains(screen, "Leaky is working") {
		t.Errorf("the crashed plugin still draws:\n%s", screen)
	}
	if h.m.registry.InjectFault("leaky") || h.m.registry.InjectFault("nobody") {
		t.Error("a fault was armed for a plugin that is not running")
	}
}
