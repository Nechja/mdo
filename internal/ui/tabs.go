package ui

import (
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/editor"
)

type tab struct {
	doc         *app.Document
	ed          *editor.Editor
	view        plugin.DocumentView
	viewID      string
	viewOwner   string
	welcome     bool
	restoreView func()
	refused     uint64
	crumbs      bool
}

func (t *tab) restoreViewAfterCancel() {
	if restore := t.restoreView; restore != nil {
		t.restoreView = nil
		restore()
	}
}

func (t *tab) clearView() {
	t.view, t.viewID, t.viewOwner = nil, "", ""
}

func (m *Model) currentTab() *tab {
	if m.active < 0 || m.active >= len(m.tabs) {
		return nil
	}
	return m.tabs[m.active]
}

func (m *Model) activeDoc() *app.Document {
	if t := m.currentTab(); t != nil && !t.welcome {
		return t.doc
	}
	return nil
}

func (m *Model) activeEditor() *editor.Editor {
	if t := m.currentTab(); t != nil && !t.welcome && t.view == nil {
		return t.ed
	}
	return nil
}

func (m *Model) textEditorFocused() bool {
	return m.focus.kind == focusEditor && m.activeEditor() != nil
}

func (m *Model) tabIndex(doc *app.Document) int {
	for i, t := range m.tabs {
		if t.doc == doc && !t.welcome {
			return i
		}
	}
	return -1
}

func (m *Model) tabOf(d plugin.Document) *tab {
	if d == nil {
		return nil
	}
	for _, t := range m.tabs {
		if !t.welcome && t.doc.ID() == d.ID() {
			return t
		}
	}
	return nil
}

func (m *Model) editorConfig() editor.Config {
	e := m.settings.Editor
	cfg := editor.DefaultConfig()
	cfg.TabWidth = e.TabWidth
	cfg.Wrap = e.SoftWrap
	cfg.WrapColumn = e.WrapColumn
	cfg.LineNumbers = e.LineNumbers
	cfg.HighlightCurrentLine = e.HighlightCurrentLine
	cfg.ShowWhitespace = e.ShowWhitespace
	cfg.ScrollSpeed = e.ScrollSpeed
	cfg.CursorShape = cursorShape(m.settings.UI.CursorShape)
	cfg.GutterExtra = m.density().gutterExtra
	return cfg
}

func (m *Model) editorConfigFor(doc *app.Document) editor.Config {
	cfg := m.editorConfig()
	o := m.registry.DocumentOptions(doc)
	cfg.Wrap = cfg.Wrap && !o.NoWrap
	cfg.LineNumbers = (cfg.LineNumbers || o.LineNumbers) && !m.zen
	cfg.IndentGuides, cfg.StickyScroll = o.IndentGuides, o.StickyScroll
	return cfg
}

func cursorShape(name string) draw.CursorShape {
	switch name {
	case settings.CursorBlock:
		return draw.CursorBlock
	case settings.CursorUnderline:
		return draw.CursorUnderline
	}
	return draw.CursorBar
}

func (m *Model) addDocTab(doc *app.Document) *tab {
	t := &tab{doc: doc, ed: editor.New(doc.Buffer(), doc.Markdown())}
	t.ed.SetHooks(m.editorHooks(doc))
	t.ed.SetConfig(m.editorConfigFor(doc))
	m.closeWelcome()
	m.tabs = append(m.tabs, t)
	if doc.LooksBinary() {
		m.toast(plugin.ToastWarn, doc.Name()+" does not look like text, so it opened read-only.")
	}
	return t
}

func (m *Model) editorHooks(doc *app.Document) editor.Hooks {
	return editor.Hooks{
		Decorate: func(line int) plugin.LineDecorations {
			if !m.registry.HasDecorators() {
				return plugin.LineDecorations{}
			}
			return m.registry.Decorate(doc, line)
		},
		Click: func(pos buffer.Pos, e draw.MouseEvent, tags []any) bool {
			return m.registry.HandleClick(plugin.ClickEvent{
				Doc: doc, Pos: pos, Clicks: e.Clicks, Shift: e.Shift, Alt: e.Alt, Ctrl: e.Ctrl, Tags: tags,
			})
		},
		ContextMenu: func(pos buffer.Pos, e draw.MouseEvent, tags []any) {
			m.openContextMenu(plugin.ContextInfo{Target: plugin.ContextEditor, Doc: doc, Pos: pos, Path: doc.Path(), Tags: tags}, e.ScreenX, e.ScreenY)
		},
		Hover: func(pos buffer.Pos, onText bool, e draw.MouseEvent) {
			m.editorHovered(doc, pos, onText && e.Action == draw.MouseHover, e.ScreenX, e.ScreenY)
		},
		MiddleClick: func(pos buffer.Pos) { m.pastePrimaryAt(doc, pos) },
		Folds:       m.foldSource(doc),
		GutterClick: func(line int, marks []plugin.GutterMark, e draw.MouseEvent) bool {
			return m.registry.HandleGutterClick(plugin.GutterClick{Doc: doc, Line: line, Marks: marks, Button: e.Button, Clicks: e.Clicks})
		},
	}
}

func (m *Model) closeWelcome() {
	for i, t := range m.tabs {
		if t.welcome {
			m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
			if m.active > i {
				m.active--
			}
			return
		}
	}
}

func (m *Model) showWelcome() {
	for i, t := range m.tabs {
		if t.welcome {
			m.activateTab(i)
			return
		}
	}
	m.tabs = append(m.tabs, &tab{welcome: true})
	m.activateTab(len(m.tabs) - 1)
}

func (m *Model) activateTab(i int) {
	if i < 0 || i >= len(m.tabs) {
		return
	}
	changed := m.tabs[i] != m.activated
	if changed {
		m.autosaveOnFocusChange()
	}
	m.active = i
	m.activated = m.tabs[i]
	m.toasts.DismissAwayFrom(m.activated, m.now())
	m.noteTabUsed(m.tabs[i])
	m.setFocus(focusTarget{})
	m.hideCompletion(true)
	m.hover = nil
	m.revealActiveTab()
	if t := m.tabs[i]; changed && !t.welcome {
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentActivated, Doc: t.doc})
	}
}

func (m *Model) openPath(path string) (*app.Document, error) {
	doc, err := m.workspace.Open(path)
	if err != nil {
		return nil, err
	}
	i := m.tabIndex(doc)
	if i < 0 {
		m.addDocTab(doc)
		i = len(m.tabs) - 1
		m.rememberRecent(doc.Path())
		m.offerRecovery(doc)
	}
	m.activateTab(i)
	return doc, nil
}

func (m *Model) openPathAt(path string, pos buffer.Pos) (*app.Document, error) {
	doc, err := m.openPath(path)
	if err != nil {
		return nil, err
	}
	m.revealPosition(doc, pos)
	return doc, nil
}

func (m *Model) revealPosition(d plugin.Document, pos buffer.Pos) {
	t := m.tabOf(d)
	if t == nil {
		return
	}
	buf := t.doc.Buffer()
	buf.MoveTo(buf.Clamp(pos), false)
	t.ed.Reveal(buf.Cursor(), true)
}

func (m *Model) revealRange(d plugin.Document, r buffer.Range) {
	t := m.tabOf(d)
	if t == nil {
		return
	}
	buf := t.doc.Buffer()
	buf.SetSelection(buffer.Selection{Anchor: buf.Clamp(r.Start), Head: buf.Clamp(r.End)})
	t.ed.Reveal(buf.Cursor(), true)
}

func (m *Model) newDocument(content string) *app.Document {
	doc := m.workspace.New(content)
	m.addDocTab(doc)
	m.activateTab(len(m.tabs) - 1)
	return doc
}

func (m *Model) openVirtual(v plugin.VirtualDocument) *app.Document {
	doc := m.workspace.OpenVirtual(v.Key, v.Name, v.Content, v.LanguageHint)
	if m.tabOf(doc) == nil {
		m.addDocTab(doc)
	}
	m.activateTab(m.tabIndex(doc))
	return doc
}

type closedTab struct {
	path      string
	cursor    buffer.Pos
	scrollTop int
}

const closedTabsKept = 20

func (m *Model) noteTabUsed(t *tab) {
	m.recentTabs = slices.DeleteFunc(m.recentTabs, func(other *tab) bool { return other == t || m.tabPosition(other) < 0 })
	m.recentTabs = append([]*tab{t}, m.recentTabs...)
}

func (m *Model) noteTabClosed(t *tab) {
	m.recentTabs = slices.DeleteFunc(m.recentTabs, func(other *tab) bool { return other == t })
	if t.welcome || t.doc.Untitled() {
		return
	}
	m.closedTabs = slices.DeleteFunc(m.closedTabs, func(c closedTab) bool { return c.path == t.doc.Path() })
	m.closedTabs = append(m.closedTabs, closedTab{path: t.doc.Path(), cursor: t.doc.Buffer().Cursor(), scrollTop: t.ed.ScrollTop()})
	if extra := len(m.closedTabs) - closedTabsKept; extra > 0 {
		m.closedTabs = slices.Clone(m.closedTabs[extra:])
	}
}

func (m *Model) lastUsedTab() int {
	for _, t := range m.recentTabs {
		if i := m.tabPosition(t); i >= 0 {
			return i
		}
	}
	return -1
}

func (m *Model) reopenable() (closedTab, bool) {
	for len(m.closedTabs) > 0 {
		last := m.closedTabs[len(m.closedTabs)-1]
		info, err := m.opts.FS.Stat(last.path)
		if err == nil && !info.IsDir() && m.workspace.Find(last.path) == nil {
			return last, true
		}
		m.closedTabs = m.closedTabs[:len(m.closedTabs)-1]
	}
	return closedTab{}, false
}

func (m *Model) reopenClosedTab() {
	last, ok := m.reopenable()
	if !ok {
		return
	}
	m.closedTabs = m.closedTabs[:len(m.closedTabs)-1]
	doc, err := m.openPath(last.path)
	if err != nil {
		m.toast(plugin.ToastError, "Could not reopen "+filepath.Base(last.path)+": "+m.pathProblem(err, filepath.Base(last.path)))
		return
	}
	if t := m.tabOf(doc); t != nil {
		buf := doc.Buffer()
		buf.MoveTo(buf.Clamp(last.cursor), false)
		t.ed.SetScrollTop(last.scrollTop)
	}
}

func (m *Model) removeTab(i int) {
	if i < 0 || i >= len(m.tabs) {
		return
	}
	t := m.tabs[i]
	wasActive := m.active == i
	if closer, ok := t.view.(plugin.Closer); ok {
		m.registry.Guard(t.viewOwner, closer.Close)
	}
	m.noteTabClosed(t)
	m.hoveredTab = -1
	m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
	if !t.welcome {
		t.ed.Close()
		m.workspace.Close(t.doc)
	}
	switch {
	case len(m.tabs) == 0:
		m.active = -1
		m.showWelcome()
	case wasActive:
		m.active = m.lastUsedTab()
		if m.active < 0 {
			m.active = min(i, len(m.tabs)-1)
		}
		m.activateCurrent()
	case m.active > i:
		m.active--
		m.revealActiveTab()
	}
}

func (m *Model) activateCurrent() {
	i := m.active
	m.active, m.activated = -1, nil
	m.activateTab(i)
}

func (m *Model) moveTab(from, to int) {
	if from == to || from < 0 || to < 0 || from >= len(m.tabs) || to >= len(m.tabs) {
		return
	}
	t := m.tabs[from]
	m.tabs = append(m.tabs[:from], m.tabs[from+1:]...)
	m.tabs = append(m.tabs[:to], append([]*tab{t}, m.tabs[to:]...)...)
	m.active = to
	m.hoveredTab = -1
}

func (m *Model) tabLabel(t *tab) (icon, name string) {
	switch {
	case t.welcome:
		return m.icons.Glyph(icons.App), "Welcome"
	case t.view != nil:
		if spec, _, ok := m.registry.View(t.viewID); ok {
			return m.icons.Glyph(spec.Icon), m.distinctName(t)
		}
	}
	if t.doc.Untitled() {
		return m.icons.Glyph(icons.Markdown), t.doc.Name()
	}
	return m.icons.Glyph(m.icons.ForFile(t.doc.Path())), m.distinctName(t)
}

func (m *Model) distinctName(t *tab) string {
	if t.doc.Untitled() {
		return t.doc.Name()
	}
	var namesakes []string
	for _, other := range m.tabs {
		if other != t && !other.welcome && !other.doc.Untitled() && other.doc.Name() == t.doc.Name() && other.doc.Path() != t.doc.Path() {
			namesakes = append(namesakes, other.doc.Path())
		}
	}
	return distinctFileName(t.doc.Path(), namesakes)
}

func distinctFileName(path string, namesakes []string) string {
	name := filepath.Base(path)
	if len(namesakes) == 0 {
		return name
	}
	folders := parentFolders(path)
	for depth := 1; depth <= len(folders); depth++ {
		suffix := folderSuffix(folders, depth)
		unique := true
		for _, other := range namesakes {
			if folderSuffix(parentFolders(other), depth) == suffix {
				unique = false
				break
			}
		}
		if unique {
			return suffix + "/" + name
		}
	}
	return filepath.ToSlash(path)
}

func parentFolders(path string) []string {
	dir := strings.Trim(filepath.ToSlash(filepath.Dir(path)), "/")
	if dir == "" || dir == "." {
		return nil
	}
	return strings.Split(dir, "/")
}

func folderSuffix(folders []string, depth int) string {
	return strings.Join(folders[max(0, len(folders)-depth):], "/")
}

func (m *Model) tabCloseGap(d densityMetrics) int {
	if d.mode == settings.DensitySoSmol {
		return 0
	}
	return 1
}

func (m *Model) tabMinWidthFits(d densityMetrics) bool {
	if d.tabMinWidth <= 0 {
		return false
	}
	if m.layout.tabBar.W <= 0 {
		return true
	}
	return len(m.tabs)*(d.tabMinWidth+d.tabGap) <= m.layout.tabBar.W
}

func (m *Model) tabWidth(t *tab) int {
	d := m.density()
	icon, name := m.tabLabel(t)
	closeW := max(draw.TextWidth(m.icons.Glyph(icons.Close)), draw.TextWidth(m.icons.Glyph(icons.Dirty)))
	natural := d.tabLead + draw.TextWidth(icon) + 1 + min(draw.TextWidth(name), d.maxTabName) + m.tabCloseGap(d) + closeW + d.tabTrail
	if d.tabMinWidth > natural && m.tabMinWidthFits(d) {
		return d.tabMinWidth
	}
	return natural
}

type tabStyles struct {
	strip, inactive, active, hover draw.Style
}

func (m *Model) tabStyles(c draw.Canvas) tabStyles {
	strip := c.Style(theme.TabBar)
	inactive := c.StyleOn(theme.TabInactive, theme.TabBar)
	active := c.StyleOn(theme.TabActive, theme.TabBar)
	hover := c.StyleOn(theme.TabHover, theme.TabBar)
	return tabStyles{strip: strip, inactive: inactive, active: active, hover: hover}
}

func (m *Model) revealActiveTab() {
	if m.active < m.tabScroll {
		m.tabScroll = max(0, m.active)
	}
	avail := m.layout.tabBar.W - 4
	if avail <= 0 {
		return
	}
	tabGap := m.density().tabGap
	for m.tabScroll < m.active {
		used := 0
		for i := m.tabScroll; i <= m.active; i++ {
			used += m.tabWidth(m.tabs[i]) + tabGap
		}
		if used <= avail {
			break
		}
		m.tabScroll++
	}
}

func (m *Model) drawTabBar(c draw.Canvas) {
	c.Clear(m.tabStyles(c).strip)
	if c.Height() == 0 {
		return
	}
	tabGap := m.density().tabGap
	m.tabScroll = min(max(0, m.tabScroll), max(0, len(m.tabs)-1))
	x := 0
	if m.tabScroll > 0 {
		x = m.drawTabScroller(c, 0, icons.ScrollLeft, -1)
	}
	limit := c.Width()
	overflow := false
	for i := m.tabScroll; i < len(m.tabs); i++ {
		w := m.tabWidth(m.tabs[i])
		if x+w > limit-2 && i < len(m.tabs)-1 || x+w > limit {
			overflow = true
			if i == m.tabScroll {
				m.drawTab(c, i, x, max(0, limit-2-x))
			}
			break
		}
		m.drawTab(c, i, x, w)
		x += w + tabGap
	}
	if overflow {
		m.drawTabScroller(c, limit-2, icons.ScrollRight, 1)
	} else {
		m.drawAmbientStrip(c, x+1, limit-x-2, m.tabStyles(c).strip.BG)
	}
	c.OnMouse(draw.Rect{X: x, W: max(0, limit-x-2), H: c.Height()}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft && e.Clicks == 2 {
			m.runCommand("file.new")
		}
		m.tabBarWheel(e)
	})
}

func (m *Model) tabBarWheel(e draw.MouseEvent) {
	if e.Action == draw.MouseWheel && e.WheelY != 0 {
		m.tabScroll = min(max(0, m.tabScroll+e.WheelY), max(0, len(m.tabs)-1))
	}
}

func (m *Model) drawTabScroller(c draw.Canvas, x int, icon icons.Name, delta int) int {
	st := c.StyleOn(theme.TabInactive, theme.TabBar).WithBG(m.tabStyles(c).strip.BG)
	c.Text(x, 0, m.icons.Glyph(icon), st)
	c.OnMouse(draw.Rect{X: x, W: 2, H: c.Height()}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress {
			m.tabScroll = min(max(0, m.tabScroll+delta), max(0, len(m.tabs)-1))
		}
	})
	return x + 2
}

func tabAccentGlyph(c draw.Canvas) string {
	if c.Icon(icons.BorderVertical) == "|" {
		return "|"
	}
	return "▎"
}

func bugGlyph(c draw.Canvas, step int) string {
	if c.Icon(icons.BorderVertical) == "|" {
		if step%2 == 0 {
			return "m"
		}
		return "w"
	}
	if step%2 == 0 {
		return "⁖"
	}
	return "•"
}

func bubbleGlyph(c draw.Canvas, stage int) string {
	idx := ((stage % 4) + 4) % 4
	if c.Icon(icons.BorderVertical) == "|" {
		return [4]string{".", "o", "O", "*"}[idx]
	}
	return [4]string{"·", "°", "o", "."}[idx]
}

func catGlyph(step int) string {
	if step%2 == 0 {
		return "=^.^="
	}
	return "=^o^="
}

func (m *Model) drawAmbientStrip(c draw.Canvas, from, span int, bg draw.Color) {
	th := m.activeTheme()
	if !th.HasAnimation() || m.settings.UI.ReducedMotion {
		return
	}
	phase := m.themePhase()
	switch th.Animation.Kind {
	case theme.AnimBugs:
		if span < 6 {
			return
		}
		count := 1
		if span >= 20 {
			count = 2
		}
		for i, bug := range theme.BugPositions(phase, span, count) {
			fg := draw.FromThemeColor(th.AnimatedAccent(phase, i, bg.Color, 3.0))
			c.Set(from+bug.Pos, 0, bugGlyph(c, bug.Step), 1, draw.Style{FG: fg, BG: bg})
		}
	case theme.AnimBeer:
		if span < 6 {
			return
		}
		count := min(max(span/8, 2), 6)
		for i, b := range theme.BeerBubbles(phase, span, count) {
			fg := draw.FromThemeColor(th.AnimatedAccent(phase, i+b.Stage, bg.Color, 3.0))
			c.Set(from+b.Pos, 0, bubbleGlyph(c, b.Stage), 1, draw.Style{FG: fg, BG: bg})
		}
	case theme.AnimCats:
		const catWidth = 5
		if span < 10 {
			return
		}
		count := 1
		if span >= 24 {
			count = 2
		}
		for _, cat := range theme.CatParade(phase, span, catWidth, count) {
			fg := draw.FromThemeColor(th.AnimatedAccent(phase, cat.Accent, bg.Color, 4.5))
			c.Text(from+cat.Pos, 0, catGlyph(cat.Step), draw.Style{FG: fg, BG: bg})
		}
	}
}

func (m *Model) drawTab(c draw.Canvas, i, x, w int) {
	h := c.Height()
	if w <= 0 || h <= 0 {
		return
	}
	t := m.tabs[i]
	styles := m.tabStyles(c)
	active := i == m.active
	st := styles.inactive
	switch {
	case active:
		st = styles.active.With(draw.Bold)
	case i == m.hoveredTab:
		st = styles.hover
	}
	accent := st.UL
	if !accent.Set || (st.BG.Set && theme.Contrast(accent.Color, st.BG.Color) < 3.0) {
		accent = c.Style(theme.BorderFocused).FG
	}
	if !accent.Set || (st.BG.Set && theme.Contrast(accent.Color, st.BG.Color) < 3.0) {
		accent = st.FG
	}
	st.Underline, st.UL = draw.UnderlineNone, draw.Color{}
	if active {
		if th := m.activeTheme(); th.HasAnimation() && !m.settings.UI.ReducedMotion {
			phase := m.themePhase()
			accent = draw.FromThemeColor(th.AnimatedAccent(phase, 0, st.BG.Color, 3.0))
			if st.BG.Set {
				st.BG = draw.FromThemeColor(th.GlowSurface(st.BG.Color, accent.Color, phase))
				if st.FG.Set && theme.Contrast(st.FG.Color, st.BG.Color) < 4.5 {
					st.FG = draw.FromThemeColor(st.FG.Color.WithContrast(4.5, st.BG.Color))
				}
				accent = draw.FromThemeColor(th.AnimatedAccent(phase, 0, st.BG.Color, 3.0))
			}
		}
	}
	area := c.Sub(draw.Rect{X: x, W: w, H: h})
	area.Clear(st)
	if active {
		bar := draw.Style{FG: accent, BG: st.BG}
		glyph := tabAccentGlyph(c)
		for row := 0; row < h; row++ {
			area.Set(0, row, glyph, 1, bar)
		}
	}
	d := m.density()
	icon, name := m.tabLabel(t)
	closeGap := m.tabCloseGap(d)
	closeW := max(draw.TextWidth(m.icons.Glyph(icons.Close)), draw.TextWidth(m.icons.Glyph(icons.Dirty)))
	cx := d.tabLead
	iconStyle := st
	if active && m.activeTheme().HasAnimation() && !m.settings.UI.ReducedMotion {
		iconFG := draw.FromThemeColor(m.activeTheme().AnimatedAccent(m.themePhase(), 0, st.BG.Color, 4.5))
		iconStyle = draw.Style{FG: iconFG, BG: st.BG, Attr: st.Attr}
	}
	cx += area.Text(cx, 0, icon, iconStyle) + 1
	nameMax := min(d.maxTabName, w-cx-closeW-closeGap-d.tabTrail)
	cx += area.TextTruncated(cx, 0, nameMax, name, st) + closeGap
	closeX := max(cx, w-closeW-d.tabTrail)
	modified := !t.welcome && t.doc.Modified()
	if modified {
		area.Text(closeX, 0, m.icons.Glyph(icons.Dirty), c.Style(theme.TabModified).Over(st))
	} else {
		area.Text(closeX, 0, m.icons.Glyph(icons.Close), c.Style(theme.TextMuted).Over(st).WithBG(st.BG))
	}
	c.OnMouse(draw.Rect{X: x, W: w, H: h}, func(e draw.MouseEvent) { m.tabMouse(i, closeX, closeW, e) })
}

func (m *Model) tabMouse(i, closeX, closeW int, e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseHover:
		m.hoveredTab = i
	case draw.MouseLeave:
		if m.hoveredTab == i {
			m.hoveredTab = -1
		}
	case draw.MousePress:
		switch {
		case e.Button == draw.ButtonMiddle:
			m.requestCloseTab(i)
		case e.Button == draw.ButtonRight:
			m.openTabContextMenu(i, e.ScreenX, e.ScreenY)
		case e.X >= closeX && e.X < closeX+closeW:
			m.requestCloseTab(i)
		default:
			m.activateTab(i)
		}
	case draw.MouseDrag:
		if target := m.tabAtScreenX(e.ScreenX); target >= 0 && target != m.active && e.Button == draw.ButtonLeft {
			m.moveTab(m.active, target)
		}
	case draw.MouseWheel:
		m.tabBarWheel(e)
	}
}

func (m *Model) tabAtScreenX(sx int) int {
	tabGap := m.density().tabGap
	x := m.layout.tabBar.X
	if m.tabScroll > 0 {
		x += 2
	}
	for i := m.tabScroll; i < len(m.tabs); i++ {
		w := m.tabWidth(m.tabs[i])
		if sx >= x && sx < x+w {
			return i
		}
		x += w + tabGap
	}
	return -1
}

func (m *Model) openTabContextMenu(i, x, y int) {
	if i < 0 || i >= len(m.tabs) {
		return
	}
	t := m.tabs[i]
	info := plugin.ContextInfo{Target: plugin.ContextTab}
	if !t.welcome {
		info.Doc, info.Path = t.doc, t.doc.Path()
	}
	m.activateTab(i)
	m.openContextMenu(info, x, y)
}

func (m *Model) foldSource(doc *app.Document) func() []plugin.FoldRange {
	var ranges []plugin.FoldRange
	var version, frame uint64
	fresh := false
	return func() []plugin.FoldRange {
		if !m.registry.HasFoldProviders() {
			return nil
		}
		if v := doc.Buffer().Version(); !fresh || v != version || frame != m.frameSeq {
			ranges, version, frame, fresh = m.registry.Folds(doc), v, m.frameSeq, true
		}
		return ranges
	}
}
