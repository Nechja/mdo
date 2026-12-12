package ui

import (
	"fmt"
	"image/color"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type frameLayout struct {
	screen    draw.Rect
	menuBar   draw.Rect
	tabBar    draw.Rect
	body      draw.Rect
	left      draw.Rect
	right     draw.Rect
	bottom    draw.Rect
	editor    draw.Rect
	document  draw.Rect
	statusBar draw.Rect
	zenFooter draw.Rect
	tooSmall  bool
}

const (
	minWidth          = 24
	minHeight         = 6
	minEditorWidth    = 24
	minEditorHeight   = 3
	zenAutoMin        = 80
	zenAutoMax        = 140
	zenStep           = 8
	sideDockMinScreen = 64
)

func (m *Model) computeLayout() frameLayout {
	l := frameLayout{screen: draw.Rect{W: m.width, H: m.height}}
	if m.width < minWidth || m.height < minHeight {
		l.tooSmall = true
		return l
	}
	rest := l.screen
	if m.viewFullScreen() {
		l.editor, l.document, l.body = rest, rest, rest
		return l
	}
	if m.zen {
		l.editor = rest
		if w := m.zenWidth(rest.W); w < rest.W {
			l.editor = draw.Rect{X: (rest.W - w) / 2, Y: 0, W: w, H: rest.H}
		}
		l.editor, l.zenFooter = l.editor.SplitBottom(1)
		l.body, l.document = rest, l.editor
		return l
	}
	l.menuBar, rest = rest.SplitTop(1)
	l.tabBar, rest = rest.SplitTop(m.tabBarHeight())
	rest, l.statusBar = rest.SplitBottom(1)
	l.body = rest
	rest, l.bottom = rest.SplitBottom(m.bottomDockHeight(rest.H))
	l.left, rest = rest.SplitLeft(m.sideDockWidth(plugin.DockLeft, rest.W))
	rest, l.right = rest.SplitRight(m.sideDockWidth(plugin.DockRight, rest.W))
	l.editor, l.document = rest, rest
	m.layoutDrawer(&l)
	return l
}

func (m *Model) View() (view tea.View) {
	defer func() {
		if r := recover(); r != nil {
			m.crashed(r)
		}
	}()
	if !m.dirty && m.viewed {
		return m.lastView
	}
	defer func() {
		m.lastView, m.viewed, m.dirty = view, true, false
	}()
	frame := m.render()
	m.raiseShellFailure()
	frame.CommitZones(&m.zones)
	m.planGraphics(frame)
	view = tea.NewView(frame.String())
	view.AltScreen = true
	view.ReportFocus = true
	if m.settings.Editor.Mouse {
		view.MouseMode = tea.MouseModeAllMotion
	}
	view.WindowTitle = terminalSafe(m.windowTitle())
	th := m.activeTheme()
	view.BackgroundColor = themeColor(th.Style(theme.AppBG).BG)
	if cur := frame.Cursor(); cur.Visible {
		c := tea.NewCursor(cur.X, cur.Y)
		c.Shape = teaCursorShape(cur.Shape)
		c.Blink = m.settings.UI.CursorBlink
		c.Color = themeColor(th.Style(theme.Cursor).BG)
		view.Cursor = c
	}
	return view
}

func themeColor(c theme.Color) color.Color {
	if !c.IsSet() {
		return nil
	}
	r, g, b := c.RGB8()
	return color.RGBA{R: r, G: g, B: b, A: 255}
}

func teaCursorShape(s draw.CursorShape) tea.CursorShape {
	switch s {
	case draw.CursorBlock:
		return tea.CursorBlock
	case draw.CursorUnderline:
		return tea.CursorUnderline
	}
	return tea.CursorBar
}

func (m *Model) windowTitle() string {
	dash := " " + m.icons.Glyph(icons.Dash) + " "
	suffix := "MDO"
	if m.workspace != nil && m.workspace.Root() != "" {
		suffix = path.Base(m.workspace.Root()) + dash + suffix
	}
	t := m.currentTab()
	if t == nil || t.welcome {
		return suffix
	}
	title := m.distinctName(t)
	if t.doc.Modified() {
		title = m.icons.Glyph(icons.Dirty) + " " + title
	}
	return title + dash + suffix
}

func (m *Model) zenWidth(screen int) int {
	w := m.settings.UI.ZenWidth
	if w == 0 {
		w = min(max(screen*3/4, zenAutoMin), zenAutoMax)
	}
	if w+8 >= screen {
		return screen
	}
	return w
}

func (m *Model) resizeZen(delta int) {
	current := m.zenWidth(m.width)
	next := min(max(current+delta, settings.ZenWidthMin), min(settings.ZenWidthMax, max(settings.ZenWidthMin, m.width-8)))
	if next == current && m.settings.UI.ZenWidth != 0 {
		return
	}
	m.storeLayout(func(s *settings.Settings) { s.UI.ZenWidth = next })
	m.setStatus("Zen width: " + strconv.Itoa(next) + " columns")
}

func (m *Model) render() *draw.Frame {
	var renderStart time.Time
	if m.settings.UI.ShowStats {
		renderStart = time.Now()
		defer func() {
			m.perf.noteRender(time.Since(renderStart))
		}()
	}
	m.frameSeq++
	m.registry.BeginDraw()
	defer m.registry.EndDraw()
	m.zones.Observe(m.observeMouse)
	th := m.activeTheme()
	m.refreshDecorations(th)
	output := m.frameOutput(th)
	frame := m.output.frames.next()
	frame.Reset(m.width, m.height, th, m.icons, draw.FromTheme(th.Style(theme.AppBG)))
	frame.SetOutput(output)
	c := frame.Canvas()
	m.layout = m.computeLayout()
	m.toastAvoid = draw.Rect{}
	l := m.layout
	if l.tooSmall {
		m.drawTooSmall(c)
		return frame
	}
	if !m.chromeHidden() {
		m.drawMenuBar(c.Sub(l.menuBar))
		m.drawTabBar(c.Sub(l.tabBar))
		m.drawStatusBar(c.Sub(l.statusBar))
	} else {
		c.Fill(l.screen, c.Style(theme.EditorBG))
	}
	m.drawDocumentArea(c.Sub(l.document))
	if !l.zenFooter.Empty() {
		m.drawZenFooter(c.Sub(l.zenFooter))
	}
	if !m.chromeHidden() {
		m.drawDock(c, plugin.DockLeft, l.left)
		m.drawDock(c, plugin.DockRight, l.right)
		m.drawDock(c, plugin.DockBottom, l.bottom)
	}
	m.drawDockedOverlays(c, frame)
	m.drawStatsHUD(c)
	m.drawCompletion(c)
	m.drawHover(c)
	m.drawMenus(c)
	m.drawOverlays(c, frame)
	m.caretRow = draw.Rect{}
	if cur := frame.Cursor(); cur.Visible {
		m.caretRow = draw.Rect{X: 0, Y: cur.Y, W: m.width, H: 1}
	}
	m.drawToasts(c)
	return frame
}

func (m *Model) observeMouse(draw.MouseEvent) { m.registry.InvalidateDecorations() }

func (m *Model) refreshDecorations(th *theme.Theme) {
	now := m.now()
	f := &m.output.frames
	if f.theme != th || now.Sub(f.decorated) >= time.Second || now.Before(f.decorated) {
		f.theme, f.decorated = th, now
		m.registry.InvalidateDecorations()
	}
}

func (m *Model) monochrome() bool { return m.colorless || m.opts.Getenv("NO_COLOR") != "" }

type outputCache struct {
	theme       *theme.Theme
	depth       draw.Depth
	monochrome  bool
	transparent bool
	output      *draw.Output
	frames      framePair
}

type framePair struct {
	frames    [2]*draw.Frame
	last      int
	theme     *theme.Theme
	decorated time.Time
}

func (p *framePair) next() *draw.Frame {
	p.last = 1 - p.last
	if p.frames[p.last] == nil {
		p.frames[p.last] = &draw.Frame{}
	}
	return p.frames[p.last]
}

func depthOf(p colorprofile.Profile) draw.Depth {
	switch p {
	case colorprofile.ANSI256:
		return draw.Depth256
	case colorprofile.ANSI:
		return draw.Depth16
	}
	return draw.DepthTrue
}

func (m *Model) renderedDepth() (draw.Depth, bool) {
	if m.monochrome() {
		return draw.DepthTrue, true
	}
	return m.colorDepth, false
}

func (m *Model) frameOutput(th *theme.Theme) *draw.Output {
	depth, mono := m.renderedDepth()
	clear := m.settings.UI.TransparentBackground && !mono
	if depth == draw.DepthTrue && !mono && !clear {
		return nil
	}
	if c := m.output; c.output != nil && c.theme == th && c.depth == depth && c.monochrome == mono && c.transparent == clear {
		return c.output
	}
	surfaces, highlights := highlightBackgrounds(th)
	var marks map[draw.Color]draw.Mark
	if mono {
		marks = monochromeMarks(th, highlights)
	}
	var cleared []draw.Color
	if clear {
		cleared = transparentSurfaces(th)
	}
	m.output = outputCache{frames: m.output.frames, theme: th, depth: depth, monochrome: mono, transparent: clear, output: draw.NewOutput(draw.OutputOptions{
		Monochrome: mono, Depth: depth, Marks: marks, Surfaces: surfaces, Highlights: highlights, Dim: dimForegrounds(th), Clear: cleared,
	})}
	return m.output.output
}

var (
	plainSurfaceRoles = []theme.Role{
		theme.AppBG, theme.EditorBG, theme.MenuBar, theme.MenuItem, theme.TabBar, theme.TabInactive, theme.Sidebar, theme.SidebarItem,
		theme.StatusBar, theme.Dialog, theme.PickerItem, theme.Input, theme.CurrentLine,
	}
	reversedHighlightRoles = []theme.Role{
		theme.Selection, theme.MenuItemSelected, theme.PickerItemSelected, theme.SidebarItemSelected,
		theme.ButtonFocused, theme.FindMatchActive, theme.StatusMode, theme.StatusAccent,
		theme.ToastInfo, theme.ToastSuccess, theme.ToastWarn, theme.ToastError,
	}
	underlinedHighlightRoles = []theme.Role{theme.FindMatch}
	distinctHighlightRoles   = []theme.Role{theme.ButtonDanger}
)

var transparentRoles = []theme.Role{theme.AppBG, theme.EditorBG, theme.Sidebar, theme.SidebarItem, theme.TabBar, theme.MenuBar}

func transparentSurfaces(th *theme.Theme) []draw.Color {
	solid := map[draw.Color]bool{}
	for _, r := range []theme.Role{
		theme.Dialog, theme.MenuItem, theme.PickerItem, theme.Input, theme.Tooltip, theme.Button,
		theme.CurrentLine, theme.Selection, theme.FindMatch, theme.FindMatchActive, theme.MDCodeBlock, theme.StatusBar,
	} {
		solid[draw.FromThemeColor(th.Style(r).BG)] = true
	}
	var out []draw.Color
	for _, r := range transparentRoles {
		if bg := draw.FromThemeColor(th.Style(r).BG); bg.Set && !solid[bg] {
			out = append(out, bg)
		}
	}
	return out
}

func highlightBackgrounds(th *theme.Theme) (surfaces, highlights []draw.Color) {
	for _, role := range plainSurfaceRoles {
		surfaces = append(surfaces, draw.FromThemeColor(th.Style(role).BG))
	}
	for _, role := range slices.Concat(reversedHighlightRoles, underlinedHighlightRoles, distinctHighlightRoles) {
		if bg := draw.FromThemeColor(th.Style(role).BG); bg.Set && !slices.Contains(surfaces, bg) {
			highlights = append(highlights, bg)
		}
	}
	return surfaces, highlights
}

func dimForegrounds(th *theme.Theme) []draw.Color {
	body := map[draw.Color]bool{}
	var dim []draw.Color
	for _, p := range theme.Pairings() {
		fg := draw.FromThemeColor(th.Style(p.Role).FG)
		switch {
		case p.Underline || !fg.Set:
		case p.Tier == theme.TierBody:
			body[fg] = true
		default:
			dim = append(dim, fg)
		}
	}
	return slices.DeleteFunc(dim, func(c draw.Color) bool { return body[c] })
}

func monochromeMarks(th *theme.Theme, highlights []draw.Color) map[draw.Color]draw.Mark {
	marks := map[draw.Color]draw.Mark{}
	for _, role := range underlinedHighlightRoles {
		if bg := draw.FromThemeColor(th.Style(role).BG); slices.Contains(highlights, bg) {
			marks[bg] = draw.Mark{Underline: draw.UnderlineSingle}
		}
	}
	for _, role := range reversedHighlightRoles {
		if bg := draw.FromThemeColor(th.Style(role).BG); slices.Contains(highlights, bg) {
			marks[bg] = draw.Mark{Attr: draw.Reverse}
		}
	}
	return marks
}

func (m *Model) drawTooSmall(c draw.Canvas) {
	st := c.StyleOn(theme.TextMuted, theme.AppBG)
	lines := []string{"Terminal too small", fmt.Sprintf("MDO needs %d%s%d", minWidth, m.icons.Glyph(icons.Times), minHeight)}
	y := max(0, (c.Height()-len(lines))/2)
	for i, line := range lines {
		if y+i < c.Height() {
			c.TextCentered(draw.Rect{Y: y + i, W: c.Width(), H: 1}, line, st)
		}
	}
}

func menuBarStyle(c draw.Canvas) draw.Style {
	return c.Style(theme.MenuBar)
}

func (m *Model) drawMenuBar(c draw.Canvas) {
	bar := menuBarStyle(c)
	c.Clear(bar)
	m.menuBar.Surface = &bar
	m.syncMenuBar()
	mark := m.titleMark(c.Width() - m.menuBar.TitlesWidth())
	titleW := c.Width() - mark.width()
	m.menuBar.DrawTitles(c.Sub(draw.Rect{W: titleW, H: 1}), 0)
	if th := m.activeTheme(); th.Animation.Kind == theme.AnimRGB && !m.settings.UI.ReducedMotion {
		phase := m.themePhase()
		for x := 0; x < titleW; x++ {
			cell := c.Get(x, 0)
			if cell.Text == "" || cell.Text == " " || cell.Style.BG != bar.BG {
				continue
			}
			st := cell.Style
			st.FG = draw.FromThemeColor(th.AnimatedAccent(phase, x/3, st.BG.Color, 4.5))
			c.Set(x, 0, cell.Text, int(cell.Width), st)
		}
	}
	m.drawTitleMark(c, mark)
}

type titleMark struct {
	stripes int
	name    string
}

func (t titleMark) width() int {
	if t.stripes == 0 {
		return 0
	}
	w := t.stripes + 2
	if t.name != "" {
		w += draw.TextWidth(t.name) + 1
	}
	return w
}

func (m *Model) titleMark(room int) titleMark {
	stripes := min(len(m.activeTheme().Stripes()), 6)
	for _, mark := range []titleMark{{stripes, "MDO"}, {stripes, ""}, {3, ""}} {
		if mark.stripes > 0 && mark.width() <= room {
			return mark
		}
	}
	return titleMark{}
}

func (m *Model) drawTitleMark(c draw.Canvas, mark titleMark) {
	if mark.width() == 0 {
		return
	}
	bar := menuBarStyle(c)
	left := c.Width() - mark.width()
	x := left + 1
	th := m.activeTheme()
	animated := th.HasAnimation() && !m.settings.UI.ReducedMotion
	phase := m.themePhase()
	for i, col := range th.StripeBar(mark.stripes) {
		if animated {
			col = th.AnimatedAccent(phase, i, bar.BG.Color, 3.0)
		}
		c.Set(x, 0, m.icons.Glyph(icons.Stripe), 1, draw.Style{FG: draw.FromThemeColor(col), BG: bar.BG})
		x++
	}
	if mark.name != "" {
		nameStyle := bar.With(draw.Bold)
		if animated {
			nameStyle.FG = draw.FromThemeColor(th.AnimatedAccent(phase, mark.stripes, bar.BG.Color, 4.5))
		}
		c.Text(x+1, 0, mark.name, nameStyle)
	}
	c.OnMouse(draw.Rect{X: left, W: mark.width(), H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress {
			m.closeMenus()
			m.showWelcome()
		}
	})
}

func (m *Model) drawDocumentArea(c draw.Canvas) {
	t := m.currentTab()
	focused := m.focus.kind == focusEditor && !m.modalOpen() && !m.menuBar.IsOpen() && m.context == nil
	switch {
	case t == nil || t.welcome:
		m.drawWelcome(c)
	case t.view != nil:
		c.Clear(c.Style(theme.EditorBG))
		view, owner := t.view, t.viewOwner
		c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
			m.registry.Guard(owner, func() { view.HandleMouse(e) })
		})
		m.registry.Guard(owner, func() { view.Draw(c, focused) })
		m.viewRect = c.ScreenRect()
	default:
		if cfg := m.editorConfigFor(t.doc); cfg != t.ed.Config() {
			t.ed.SetConfig(cfg)
		}
		crumbs := m.registry.Breadcrumbs(t.doc, t.doc.Buffer().Cursor())
		t.crumbs = t.crumbs || len(crumbs) > 0
		if t.crumbs && c.Height() > 3 {
			m.drawBreadcrumbs(c.Sub(draw.Rect{W: c.Width(), H: 1}), crumbs)
			c = c.Sub(draw.Rect{Y: 1, W: c.Width(), H: c.Height() - 1})
		}
		t.ed.Draw(c, focused)
	}
}

func (m *Model) drawToasts(c draw.Canvas) {
	if m.viewFullScreen() {
		return
	}
	area := m.layout.screen
	if !m.chromeHidden() && !m.layout.tooSmall {
		area.H = max(0, area.H-1)
	}
	menuBar := draw.Rect{}
	if !m.toastAvoid.Empty() {
		menuBar = m.layout.menuBar
	}
	m.toasts.Draw(c.Sub(area), m.now(), m.settings.UI.ReducedMotion, m.toastAvoid.Intersect(area), m.caretRow.Intersect(area), m.layout.bottom.Intersect(area), menuBar.Intersect(area))
}

func (m *Model) drawZenFooter(c draw.Canvas) {
	var parts []string
	for _, o := range m.registry.StatusSegments(plugin.SideRight) {
		if seg := o.Segment; seg.Zen && seg.Text != nil {
			if text := m.icons.Label(seg.Text()); text != "" {
				parts = append(parts, text)
			}
		}
	}
	c.TextRight(c.Width()-1, 0, strings.Join(parts, " · "), c.StyleOn(theme.TextMuted, theme.EditorBG))
}

func (m *Model) chromeHidden() bool { return m.zen || m.viewFullScreen() }

func (m *Model) viewFullScreen() bool {
	t := m.currentTab()
	if t == nil || t.view == nil {
		return false
	}
	full, ok := t.view.(plugin.FullScreen)
	if !ok {
		return false
	}
	on := false
	m.registry.Guard(t.viewOwner, func() { on = full.FullScreen() })
	return on
}

func (m *Model) drawBreadcrumbs(c draw.Canvas, crumbs []plugin.Crumb) {
	bar := c.Style(theme.EditorBG)
	c.Clear(bar)
	muted := c.StyleOn(theme.TextMuted, theme.EditorBG)
	separator := " " + c.Icon(icons.ChevronRight) + " "
	parts := make([]string, len(crumbs))
	widths, total := make([]int, len(crumbs)), 0
	for i, crumb := range crumbs {
		parts[i] = crumb.Text
		if crumb.HasIcon {
			parts[i] = c.Icon(crumb.Icon) + " " + crumb.Text
		}
		widths[i] = draw.TextWidth(parts[i])
		total += widths[i]
	}
	total += draw.TextWidth(separator) * (len(crumbs) - 1)
	first, ellipsis := 0, ""
	for first < len(crumbs)-1 && total+1 > c.Width() {
		total -= widths[first] + draw.TextWidth(separator)
		first++
		ellipsis = c.Icon(icons.Ellipsis) + separator
	}
	x := 1 + c.Text(1, 0, ellipsis, muted)
	for i := first; i < len(crumbs); i++ {
		if i > first {
			x += c.Text(x, 0, separator, muted)
		}
		st := muted
		if i == len(crumbs)-1 {
			st = c.StyleOn(theme.Text, theme.EditorBG)
		}
		w := c.TextTruncated(x, 0, max(0, c.Width()-x), parts[i], st)
		if run := crumbs[i].Run; run != nil {
			c.OnMouse(draw.Rect{X: x, W: w, H: 1}, func(e draw.MouseEvent) {
				if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
					run()
				}
			})
		}
		x += w
	}
}
