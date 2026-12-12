package ui

import (
	"strings"
	"time"

	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type welcomeAction struct {
	icon    string
	label   string
	detail  string
	hint    string
	keys    string
	accent  int
	app     bool
	run     func()
	dismiss func()
}

type welcomeState struct {
	selected int
	typed    string
	typedAt  time.Time
	unknown  bool
	facts    folderFacts
}

const welcomeRecentLimit = 6

func (m *Model) welcomeActions() []welcomeAction {
	command := func(icon icons.Name, id string) (welcomeAction, bool) {
		cmd, ok := m.registry.Command(id)
		if !ok {
			return welcomeAction{}, false
		}
		return welcomeAction{
			icon: m.icons.Glyph(icon), label: cmd.Title, hint: m.keymap.Shown(id, m.enhancedKeys),
			run: func() { m.runCommand(id) },
		}, true
	}
	var actions []welcomeAction
	for _, entry := range m.welcomeEntries() {
		if a, ok := command(entry.icon, entry.id); ok && (entry.label == "" || m.commandActive(entry.id)) {
			if entry.label != "" {
				a.label, a.hint = entry.label, m.keymap.Shown(entry.keys, m.enhancedKeys)
			}
			actions = append(actions, a)
		}
	}
	return append(m.welcomeFolder(), actions...)
}

type welcomeEntry struct {
	icon        icons.Name
	id          string
	label, keys string
}

func (m *Model) welcomeEntries() []welcomeEntry {
	if m.folderFacts().code {
		return []welcomeEntry{
			{icon: icons.Search, id: "file.quick-open"},
			{icon: icons.Search, id: "code.search-project", label: "Find in Project…", keys: "code.find-in-project"},
			{icon: icons.GitBranch, id: "git.show-scm", label: "Changes", keys: "git.show-scm"},
			{icon: icons.Clock, id: "git.log", label: "Repository History…", keys: "git.log"},
			{icon: icons.FolderOpen, id: "file.open"}, {icon: icons.Keyboard, id: "view.command-palette"},
		}
	}
	return []welcomeEntry{
		{icon: icons.FolderOpen, id: "file.open"}, {icon: icons.Search, id: "file.quick-open"}, {icon: icons.Clock, id: "daily.today"}, {icon: icons.File, id: "file.new-from-template"},
		{icon: icons.Keyboard, id: "view.command-palette"}, {icon: icons.Palette, id: "view.theme-picker"},
	}
}

const welcomeFolderLimit = 3

func (m *Model) welcomeRecents() []welcomeAction {
	var out []welcomeAction
	for _, f := range m.recentFolders() {
		if len(out) == welcomeFolderLimit {
			break
		}
		dir := f.Path
		out = append(out, welcomeAction{
			icon: m.icons.Glyph(icons.Folder), label: f.Name, detail: f.Short,
			run: func() { m.openFolder(dir) },
		})
	}
	for _, path := range m.session.RecentFiles {
		if len(out) == welcomeRecentLimit {
			break
		}
		if info, err := m.opts.FS.Stat(path); err != nil || info.IsDir() {
			continue
		}
		target := path
		out = append(out, welcomeAction{
			icon: m.icons.Glyph(m.icons.ForFile(path)), label: m.recentFileLabel(path),
			run: func() {
				if _, err := m.openPath(target); err != nil {
					m.toast(plugin.ToastError, "Could not open "+m.workspace.Rel(target)+": "+m.pathProblem(err, m.workspace.Rel(target)))
				}
			},
		})
	}
	return out
}

func (m *Model) welcomeApps() []welcomeAction {
	app := func(icon icons.Name, name, description, create string, accent int) welcomeAction {
		a := welcomeAction{icon: m.icons.Glyph(icon), label: name, detail: description, accent: accent, app: true}
		cmd, ok := m.registry.Command(create)
		if !ok {
			return a
		}
		a.hint = cmd.Title
		if keys := m.keymap.Shown(create, m.enhancedKeys); keys != "" {
			a.hint += "  " + keys
			a.keys = keys
		}
		a.run = func() { m.runCommand(create) }
		return a
	}
	if m.folderFacts().code {
		return nil
	}
	apps := []welcomeAction{app(icons.Write, "Write", "Notes, letters and reports", "file.new", 0)}
	for _, v := range m.registry.Views() {
		if !v.Hidden {
			apps = append(apps, app(v.Icon, v.Name, v.Description, v.NewCommand, len(apps)))
		}
	}
	return apps
}

type welcomeLayout struct {
	density                welcomeDensity
	apps, actions, recents []welcomeAction
}

func (m *Model) welcomeLayout(height int) welcomeLayout {
	l := welcomeLayout{apps: m.welcomeApps(), actions: m.welcomeActions(), recents: m.welcomeRecents()}
	l.density = welcomeDensityFor(height, len(l.apps), len(l.actions), len(l.recents))
	if !l.density.apps {
		l.apps = nil
	}
	l.recents = l.recents[:l.density.recentRows(height-l.density.rows(len(l.apps), len(l.actions)), len(l.recents))]
	return l
}

func (l welcomeLayout) items() []welcomeAction {
	return append(append(append([]welcomeAction(nil), l.apps...), l.actions...), l.recents...)
}

func (l welcomeLayout) height() int {
	rows := l.density.rows(len(l.apps), len(l.actions))
	if len(l.recents) > 0 {
		rows += len(l.recents) + l.density.recentOverhead()
	}
	return rows
}

func (m *Model) welcomeKey(e plugin.KeyEvent) bool {
	items := m.welcomeLayout(m.layout.document.H).items()
	if len(items) == 0 {
		return false
	}
	selected := min(max(0, m.welcome.selected), len(items)-1)
	if e.Key != "enter" && !welcomeTyping(e) {
		m.welcome.typed, m.welcome.unknown = "", false
	}
	switch e.Key {
	case "down", "tab":
		selected = (selected + 1) % len(items)
	case "up", "shift+tab":
		selected = (selected + len(items) - 1) % len(items)
	case "home":
		selected = 0
	case "end":
		selected = len(items) - 1
	case "enter":
		if m.welcome.unknown {
			m.explainWelcomeTyping()
			return true
		}
		m.welcome.typed = ""
		if run := items[selected].run; run != nil {
			run()
		}
	case "delete", "backspace":
		dismiss := items[selected].dismiss
		if dismiss == nil {
			return false
		}
		dismiss()
		selected = min(selected, len(m.welcomeLayout(m.layout.document.H).items())-1)
	default:
		if !welcomeTyping(e) {
			return false
		}
		selected = m.welcomeTypeAhead(items, selected, e.Text)
	}
	m.welcome.selected = selected
	return true
}

const welcomeTypingPause = 1500 * time.Millisecond

func welcomeTyping(e plugin.KeyEvent) bool {
	return e.Text != "" && e.Key != "enter" && e.Key != "tab" && strings.TrimSpace(e.Text) != "" || e.Text == " " && e.Key == "space"
}

func (m *Model) welcomeTypeAhead(items []welcomeAction, selected int, text string) int {
	if m.now().Sub(m.welcome.typedAt) > welcomeTypingPause {
		m.welcome.typed = ""
	}
	m.welcome.typed += strings.ToLower(text)
	m.welcome.typedAt = m.now()
	typed := fuzzy.Fold(strings.TrimSpace(m.welcome.typed))
	if typed == "" {
		return selected
	}
	for i, a := range items {
		label := fuzzy.Fold(strings.ToLower(m.icons.Label(a.label)))
		if strings.HasPrefix(label, typed) || strings.Contains(label, " "+typed) {
			m.welcome.unknown = false
			return i
		}
	}
	m.welcome.unknown = true
	m.explainWelcomeTyping()
	return selected
}

func (m *Model) explainWelcomeTyping() {
	text := "No match for \"" + strings.TrimSpace(m.welcome.typed) + "\"."
	if keys := m.keymap.Shown("file.quick-open", m.enhancedKeys); keys != "" {
		text += " " + keys + " open file"
	}
	if keys := m.keymap.Shown("view.command-palette", m.enhancedKeys); keys != "" {
		text += " · " + keys + " commands"
	}
	m.setStatus(text)
}

type welcomeDensity struct {
	logoRows    int
	apps        bool
	headings    bool
	sectionGaps bool
}

var welcomeDensities = []welcomeDensity{
	{logoRows: 4, apps: true, headings: true, sectionGaps: true},
	{logoRows: 2, apps: true, headings: true, sectionGaps: true},
	{logoRows: 1, apps: true, headings: true},
	{apps: true},
	{},
}

var welcomeDensitiesWithRecents = []welcomeDensity{
	{logoRows: 4, apps: true, headings: true, sectionGaps: true},
	{logoRows: 2, apps: true, headings: true, sectionGaps: true},
	{logoRows: 1, apps: true, headings: true},
	{logoRows: 1, headings: true, sectionGaps: true},
	{headings: true},
	{},
}

const welcomeRecentsWanted = 3

func (d welcomeDensity) rows(apps, actions int) int {
	rows := d.logoRows + actions
	if d.apps {
		rows += apps
	}
	if d.headings {
		rows++
	}
	if d.sectionGaps && d.apps {
		rows++
	}
	return rows
}

func (d welcomeDensity) recentOverhead() int {
	overhead := 0
	if d.headings {
		overhead++
	}
	if d.sectionGaps {
		overhead++
	}
	return overhead
}

func (d welcomeDensity) recentRows(available, recents int) int {
	return max(0, min(recents, available-d.recentOverhead()))
}

func welcomeDensityFor(height, apps, actions, recents int) welcomeDensity {
	if wanted := min(recents, welcomeRecentsWanted); wanted > 0 {
		for _, d := range welcomeDensitiesWithRecents {
			if d.rows(apps, actions)+wanted+d.recentOverhead() <= height {
				return d
			}
		}
	}
	for _, d := range welcomeDensities {
		if d.rows(apps, actions) <= height {
			return d
		}
	}
	return welcomeDensities[len(welcomeDensities)-1]
}

const (
	welcomeMaxWidth = 64
	welcomeMinWidth = 20
	welcomeMinRows  = 4
)

func (m *Model) drawWelcome(c draw.Canvas) {
	bg := c.Style(theme.EditorBG)
	text := c.StyleOn(theme.Text, theme.EditorBG)
	heading := c.StyleOn(theme.MDHeading2, theme.EditorBG)
	c.Clear(bg)
	width := min(welcomeMaxWidth, c.Width()-4)
	if width < welcomeMinWidth || c.Height() < welcomeMinRows {
		c.TextCentered(c.Bounds(), "MDO", text.With(draw.Bold))
		return
	}
	l := m.welcomeLayout(c.Height())
	density := l.density
	x := (c.Width() - width) / 2
	y := max(0, (c.Height()-l.height())/2)
	y = m.drawWelcomeLogo(c, x, y, width, density.logoRows)
	index := 0
	section := func(title string, rows []welcomeAction) {
		if len(rows) == 0 {
			return
		}
		if index > 0 && density.sectionGaps {
			y++
		}
		if title != "" && density.headings {
			c.Text(x, y, title, heading)
			y++
		}
		columns := welcomeColumnsFor(m.icons, rows)
		for _, a := range rows {
			m.drawWelcomeRow(c, x, y, width, columns, a, index)
			y, index = y+1, index+1
		}
	}
	section("", l.apps)
	section("Start", l.actions)
	section("Recent", l.recents)
}

type welcomeColumns struct {
	label, hint, detail, keys int
}

func welcomeColumnsFor(set icons.Set, rows []welcomeAction) welcomeColumns {
	var columns welcomeColumns
	for _, a := range rows {
		if a.detail != "" {
			columns.label = max(columns.label, draw.TextWidth(set.Label(a.label)))
			columns.detail = max(columns.detail, draw.TextWidth(set.Label(a.detail)))
			columns.keys = max(columns.keys, draw.TextWidth(set.Label(a.keys)))
		}
		columns.hint = max(columns.hint, draw.TextWidth(set.Label(a.hint)))
	}
	return columns
}

func (m *Model) drawWelcomeLogo(c draw.Canvas, x, y, width, rows int) int {
	th := m.activeTheme()
	bg := c.Style(theme.EditorBG)
	animated := th.HasAnimation() && !m.settings.UI.ReducedMotion
	phase := m.themePhase()
	title := c.StyleOn(theme.MDHeading1, theme.EditorBG).With(draw.Bold)
	if animated {
		title.FG = draw.FromThemeColor(th.AnimatedAccent(phase, 0, bg.BG.Color, 4.5))
	}
	switch {
	case rows == 0:
		return y
	case rows < 4:
		c.Text(x, y, "MDO", title)
		return y + rows
	}
	stripes := th.StripeBar(len(th.Stripes()))
	for i, col := range stripes {
		if i >= 8 {
			break
		}
		if animated {
			col = th.AnimatedAccent(phase, i, bg.BG.Color, 3.0)
		}
		c.Text(x+i*2, y, strings.Repeat(m.icons.Glyph(icons.Block), 2), draw.Style{FG: draw.FromThemeColor(col), BG: bg.BG})
	}
	c.Text(x, y+1, "MDO", title)
	gradient := th.StripeGradient(width)
	for i := 0; i < width && i < len(gradient); i++ {
		col := gradient[i]
		if animated {
			col = th.AnimatedAccent(phase, i/3, bg.BG.Color, 3.0)
		}
		c.Set(x+i, y+2, m.icons.Glyph(icons.Overline), 1, draw.Style{FG: draw.FromThemeColor(col), BG: bg.BG})
	}
	return y + rows
}

func (m *Model) drawWelcomeRow(c draw.Canvas, x, y, width int, columns welcomeColumns, a welcomeAction, index int) {
	text := c.StyleOn(theme.Text, theme.EditorBG)
	muted := c.StyleOn(theme.TextMuted, theme.EditorBG)
	iconStyle := muted
	if a.app {
		text = text.With(draw.Bold)
		th := m.activeTheme()
		col := th.Accent(a.accent)
		if th.HasAnimation() && !m.settings.UI.ReducedMotion {
			col = th.AnimatedAccent(m.themePhase(), a.accent, text.BG.Color, 4.5)
		}
		iconStyle = draw.Style{FG: draw.FromThemeColor(col), BG: text.BG}
	}
	focused := m.focus.kind == focusEditor && len(m.overlays) == 0 && !m.menusOpen()
	if index == m.welcome.selected && focused {
		selected := c.Style(theme.PickerItemSelected)
		c.Fill(draw.Rect{X: x - 1, Y: y, W: width + 2, H: 1}, selected)
		muted = c.Style(theme.MenuShortcut).Over(selected).WithBG(selected.BG)
		text, iconStyle = selected.With(text.Attr), muted
	}
	label := m.icons.Label(a.label)
	hint, hintW := m.icons.Label(a.hint), columns.hint
	cx := x + c.Text(x, y, a.icon, iconStyle) + 1
	right := x + width
	if a.detail != "" && cx+columns.label+2+columns.detail+2+hintW > right {
		hint, hintW = m.icons.Label(a.keys), columns.keys
	}
	hintRect := draw.Rect{}
	if hint != "" && right-hintW-2 >= cx+max(columns.label, min(draw.TextWidth(label), welcomeMinLabel)) {
		c.TextRight(right, y, hint, muted)
		hintRect = draw.Rect{X: right - draw.TextWidth(hint), Y: y, W: draw.TextWidth(hint), H: 1}
		right -= hintW + 2
	}
	used := c.TextTruncated(cx, y, right-cx, label, text)
	if a.detail != "" {
		detailX := cx + max(used, columns.label) + 2
		c.TextTruncated(detailX, y, right-detailX, m.icons.Label(a.detail), muted)
	}
	c.OnMouse(draw.Rect{X: x - 1, Y: y, W: width + 2, H: 1}, func(e draw.MouseEvent) {
		switch e.Action {
		case draw.MouseHover:
			m.welcome.selected = index
		case draw.MousePress:
			if e.Button == draw.ButtonLeft && a.run != nil {
				a.run()
			}
		}
	})
	if a.dismiss != nil && !hintRect.Empty() {
		c.OnMouse(hintRect, func(e draw.MouseEvent) {
			switch {
			case e.Action == draw.MouseHover:
				m.welcome.selected = index
			case e.Action == draw.MousePress && e.Button == draw.ButtonLeft:
				a.dismiss()
			}
		})
	}
}

const welcomeMinLabel = 12
