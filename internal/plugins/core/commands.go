package core

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

const sidebarPanel = "core.files"

func (p *Plugin) registerEditCommands() {
	p.documentCommand("edit.insert-date", "Insert Date", "Insert", func(d plugin.Document) {
		d.Buffer().InsertText(datefmt.FormatIn(time.Now(), notetmpl.DateFormat(p.h.Settings()), datefmt.Language(p.h.Getenv)))
	}, "alt+d")
	p.documentCommand("edit.insert-rule", "Insert Horizontal Rule", "Insert", func(d plugin.Document) {
		insertBlock(d, "---")
	})
	p.documentCommand("edit.insert-code-block", "Insert Code Block", "Insert", func(d plugin.Document) {
		insertBlock(d, "```\n\n```")
		d.Buffer().MoveUp(false)
		d.Buffer().MoveUp(false)
	})
	p.documentCommand("edit.toggle-line-ending", "Change Line Ending (LF/CRLF)", "Edit", toggleLineEnding)
	p.command("edit.indentation", "Change Indentation…", "Edit", p.pickIndentation)
}

func insertBlock(d plugin.Document, block string) {
	b := d.Buffer()
	b.BreakUndo()
	b.MoveLineEnd(false)
	prefix := "\n"
	if strings.TrimSpace(b.Line(b.Cursor().Line)) == "" {
		prefix = ""
	}
	b.InsertText(prefix + block + "\n")
	b.BreakUndo()
}

func toggleLineEnding(d plugin.Document) {
	b := d.Buffer()
	if b.MixedLineEndings() {
		b.SetLineEnding(b.LineEnding())
		return
	}
	if b.LineEnding() == buffer.CRLF {
		b.SetLineEnding(buffer.LF)
		return
	}
	b.SetLineEnding(buffer.CRLF)
}

func (p *Plugin) pickIndentation() {
	type choice struct {
		soft  bool
		width int
	}
	var items []plugin.PickItem
	editor := p.h.Settings().Editor
	for _, c := range []choice{{true, 2}, {true, 4}, {true, 8}, {false, 2}, {false, 4}, {false, 8}} {
		label := fmt.Sprintf("Tabs, width %d", c.width)
		if c.soft {
			label = fmt.Sprintf("Spaces: %d", c.width)
		}
		items = append(items, plugin.PickItem{Label: label, Data: c, Current: c.soft == editor.SoftTabs && c.width == editor.TabWidth})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Indentation", Placeholder: "Indent using", Items: items,
		OnAccept: func(item plugin.PickItem) {
			c := item.Data.(choice)
			p.fail("Settings", p.h.UpdateSettings(func(s *settings.Settings) {
				s.Editor.SoftTabs, s.Editor.TabWidth = c.soft, c.width
			}))
		},
	})
}

func (p *Plugin) toggleSetting(id, title string, get func(s settings.Settings) bool, set func(s *settings.Settings, on bool), keys ...string) {
	p.h.AddCommand(plugin.Command{
		ID: id, Title: title, Category: "View", Keys: keys,
		Checked: func() bool { return get(p.h.Settings()) },
		Run: func() {
			on := !get(p.h.Settings())
			p.fail("Settings", p.h.UpdateSettings(func(s *settings.Settings) { set(s, on) }))
		},
	})
}

func (p *Plugin) registerViewCommands() {
	p.command("view.command-palette", "Command Palette…", "View", p.commandPalette, "ctrl+shift+p", "f1", "ctrl+k")
	p.h.AddCommand(plugin.Command{
		ID: "view.toggle-sidebar", Title: "Sidebar", Category: "View", Keys: []string{"ctrl+\\"},
		Checked: func() bool { return p.h.PanelVisible(sidebarPanel) },
		Run:     func() { p.h.TogglePanel(sidebarPanel) },
	})
	p.command("view.focus-sidebar", "Focus File Tree", "View", func() { p.h.FocusPanel(sidebarPanel) }, "ctrl+e")
	p.command("view.focus-editor", "Focus Editor", "View", p.h.FocusEditor)
	p.toggleSetting("view.toggle-wrap", "Word Wrap",
		func(s settings.Settings) bool { return s.Editor.SoftWrap },
		func(s *settings.Settings, on bool) { s.Editor.SoftWrap = on }, "alt+z")
	p.toggleSetting("view.toggle-line-numbers", "Line Numbers",
		func(s settings.Settings) bool { return s.Editor.LineNumbers },
		func(s *settings.Settings, on bool) { s.Editor.LineNumbers = on })
	p.toggleSetting("view.toggle-whitespace", "Show Whitespace",
		func(s settings.Settings) bool { return s.Editor.ShowWhitespace },
		func(s *settings.Settings, on bool) { s.Editor.ShowWhitespace = on })
	p.toggleSetting("view.toggle-current-line", "Highlight Current Line",
		func(s settings.Settings) bool { return s.Editor.HighlightCurrentLine },
		func(s *settings.Settings, on bool) { s.Editor.HighlightCurrentLine = on })
	p.toggleSetting("view.toggle-reduced-motion", "Reduced Motion",
		func(s settings.Settings) bool { return s.UI.ReducedMotion },
		func(s *settings.Settings, on bool) { s.UI.ReducedMotion = on })
	p.h.AddCommand(plugin.Command{
		ID:       "view.toggle-stats",
		Title:    "Performance Stats",
		Category: "View",
		Keywords: []string{"memory", "heap", "gc", "goroutines", "fps", "render", "perf", "diagnostics", "hud"},
		Checked:  func() bool { return p.h.Settings().UI.ShowStats },
		Run: func() {
			next := !p.h.Settings().UI.ShowStats
			p.fail("Performance Stats", p.h.UpdateSettings(func(s *settings.Settings) { s.UI.ShowStats = next }))
		},
	})
	p.h.AddCommand(plugin.Command{
		ID: "view.zen", Title: "Zen Mode", Category: "View", Keys: []string{"f11", "alt+enter"},
		Checked: p.h.ZenMode, Run: func() { p.h.SetZenMode(!p.h.ZenMode()) },
	})
	p.command("view.menu", "Open Menu Bar", "View", func() { p.h.OpenMenu(plugin.MenuFile) }, "f10")
	p.h.AddCommand(plugin.Command{ID: "view.theme-picker", Title: "Color Theme…", Category: "View", Keywords: []string{"colours", "no color", "no colour", "monochrome"}, Run: p.themePicker})
	p.command("view.next-theme", "Next Theme", "View", func() { p.cycleTheme(1) }, "f8")
	p.command("view.previous-theme", "Previous Theme", "View", func() { p.cycleTheme(-1) }, "shift+f8")
	p.h.AddThemeListener(p.themeChanged)
	p.h.AddCommand(plugin.Command{ID: "view.saved-theme", Title: "Back to the Saved Theme", Category: "View", Keys: []string{"esc"}, Hidden: true,
		Enabled: p.sessionThemeFresh, Run: p.backToSavedTheme})
	p.command("view.icons", "Icon Set…", "View", p.pickIcons)
	p.h.AddCommand(plugin.Command{
		ID: "view.density", Title: "UI Density…", Category: "View",
		Keywords: []string{"density", "spacing", "padding", "bigus monitor", "cozy", "compact", "so smol"},
		Run:      p.pickDensity,
	})
	p.h.AddCommand(plugin.Command{
		ID: "view.keymap", Title: "Keymap Preset…", Category: "View",
		Keywords: []string{"keymap", "keybindings", "shortcuts", "preset", "vim", "vscode", "vs code", "emacs", "mdo basic", "the pro", "pretty cool", "the wizard"},
		Run:      p.pickKeymap,
	})
	p.h.AddCommand(plugin.Command{
		ID: "view.write", Title: "Back to Write", Category: "View", Keys: []string{"ctrl+e"},
		Scope: plugin.ScopeView, View: plugin.AnyView,
		Enabled: func() bool { d := p.h.ActiveDocument(); return d != nil && p.h.ActiveViewID(d) != "" },
		Run:     func() { p.h.CloseView(p.h.ActiveDocument()) },
	})
}

func (p *Plugin) cycleTheme(direction int) {
	current := p.h.Theme().ID
	next := p.h.Themes().Next(current)
	if direction < 0 {
		next = p.h.Themes().Prev(current)
	}
	p.fail("Theme", p.h.SetTheme(next.ID, false))
	p.h.SetStatusMessage("Theme: " + next.Name)
	undo := "view.previous-theme"
	if direction < 0 {
		undo = "view.next-theme"
	}
	p.session = sessionTheme{id: next.ID, since: time.Now()}
	text := next.Name + " for this session only · Esc"
	if back := p.h.CommandKeys(undo); back != "" {
		text += " or " + back
	}
	text += " goes back"
	p.h.ToastWithAction(plugin.ToastInfo, text, plugin.ToastAction{Label: "Keep", Run: p.keepTheme})
}

const sessionThemeEsc = 5 * time.Second

type sessionTheme struct {
	id    string
	since time.Time
}

func (p *Plugin) themeChanged(t *theme.Theme) {
	if t.ID != p.session.id {
		p.session = sessionTheme{id: t.ID, since: time.Now()}
	}
}

func (p *Plugin) sessionThemeFresh() bool {
	id := p.h.Theme().ID
	return id != p.h.Settings().Theme && id == p.session.id && time.Since(p.session.since) < sessionThemeEsc
}

func (p *Plugin) backToSavedTheme() {
	if err := p.h.SetTheme(p.h.Settings().Theme, false); err != nil {
		p.fail("Theme", err)
		return
	}
	p.h.SetStatusMessage("Back to " + p.h.Theme().Name)
}

func (p *Plugin) keepTheme() {
	current := p.h.Theme()
	if err := p.h.SetTheme(current.ID, true); err != nil {
		p.fail("Theme", err)
		return
	}
	p.h.SetStatusMessage("Kept theme " + current.Name)
}

const themeStudioCommand = "themestudio.open"

func (p *Plugin) hasCommand(id string) bool {
	for _, c := range p.h.Commands() {
		if c.ID == id {
			return true
		}
	}
	return false
}

func (p *Plugin) themePicker() {
	var items []plugin.PickItem
	current := p.h.Theme().ID
	for _, g := range theme.Grouped(p.h.Themes().List()) {
		for _, t := range g.Themes {
			items = append(items, plugin.PickItem{
				Label: t.Name, Detail: t.ID, Section: g.Collection, Icon: icons.Palette, HasIcon: true, Data: t.ID, Current: t.ID == current,
				FilterText: t.Name + " " + g.Collection,
			})
		}
	}
	themes := p.h.Themes()
	var actions []plugin.PickAction
	if p.hasCommand(themeStudioCommand) {
		actions = append(actions, plugin.PickAction{
			Label: "Open Theme Studio…", Detail: "make or edit a theme", Icon: icons.Palette, HasIcon: true,
			Run: func() { p.h.RunCommand(themeStudioCommand) },
		})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Color Theme", Placeholder: "Pick a theme (↑↓ to preview)", Items: items, Actions: actions, NoDim: true,
		OnHighlight: func(item plugin.PickItem) {
			if t, ok := themes.Get(item.Data.(string)); ok {
				p.h.PreviewTheme(t)
			}
		},
		OnAccept: func(item plugin.PickItem) { p.fail("Theme", p.h.SetTheme(item.Data.(string), true)) },
		OnCancel: func() { p.h.PreviewTheme(nil) },
	})
}

func (p *Plugin) setIcons(kind string) {
	p.fail("Settings", p.h.UpdateSettings(func(s *settings.Settings) { s.UI.Icons = kind }))
}

func (p *Plugin) pickIcons() {
	items := []plugin.PickItem{
		{Label: "Unicode", Detail: "works in any modern terminal", Data: settings.IconsUnicode},
		{Label: "Nerd Font", Detail: "needs a patched font", Data: settings.IconsNerd},
		{Label: "ASCII", Detail: "plain characters only", Data: settings.IconsASCII},
	}
	for i := range items {
		items[i].Current = items[i].Data == p.h.Icons().Kind()
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Icon Set", Items: items,
		OnAccept: func(item plugin.PickItem) { p.setIcons(item.Data.(string)) },
	})
}

func (p *Plugin) setDensity(mode string) {
	mode = settings.NormalizeDensity(mode)
	if err := p.h.UpdateSettings(func(s *settings.Settings) { s.UI.Density = mode }); err != nil {
		p.fail("Settings", err)
		return
	}
	p.h.SetStatusMessage("UI Density: " + settings.DensityLabel(mode))
}

func (p *Plugin) pickDensity() {
	current := settings.NormalizeDensity(p.h.Settings().UI.Density)
	items := []plugin.PickItem{
		{Label: settings.DensityLabel(settings.DensityBigusMonitor), Detail: "extra room for big screens", Data: settings.DensityBigusMonitor},
		{Label: settings.DensityLabel(settings.DensityCozy), Detail: "default spacing", Data: settings.DensityCozy},
		{Label: settings.DensityLabel(settings.DensityCompact), Detail: "tighter spacing", Data: settings.DensityCompact},
		{Label: settings.DensityLabel(settings.DensitySoSmol), Detail: "as tight as it gets", Data: settings.DensitySoSmol},
	}
	for i := range items {
		items[i].Current = items[i].Data == current
	}
	p.h.Pick(plugin.PickOptions{
		Title: "UI Density", Items: items,
		OnAccept: func(item plugin.PickItem) { p.setDensity(item.Data.(string)) },
	})
}

func (p *Plugin) setKeymap(name string) {
	name = settings.NormalizeKeymap(name)
	if err := p.h.UpdateSettings(func(s *settings.Settings) { s.Keymap = name }); err != nil {
		p.fail("Settings", err)
		return
	}
	p.h.SetStatusMessage("Keymap: " + settings.KeymapLabel(name))
}

func (p *Plugin) pickKeymap() {
	current := settings.NormalizeKeymap(p.h.Settings().Keymap)
	items := make([]plugin.PickItem, 0, len(settings.Keymaps))
	for _, name := range settings.Keymaps {
		items = append(items, plugin.PickItem{
			Label:   settings.KeymapLabel(name),
			Detail:  settings.KeymapDescription(name),
			Current: name == current,
			Data:    name,
		})
	}
	p.h.Pick(plugin.PickOptions{
		Title:   "Keymap Preset",
		Items:   items,
		Preview: func(item plugin.PickItem) []string { return p.keymapPreview(item.Data.(string)) },
		OnAccept: func(item plugin.PickItem) {
			p.setKeymap(item.Data.(string))
		},
	})
}

var basicPreviewCommands = []string{
	"view.command-palette",
	"file.quick-open",
	"file.save",
	"file.save-as",
	"file.open",
	"file.new",
	"file.close",
	"view.toggle-sidebar",
	"view.zen",
	"find.find",
	"find.replace",
	"go.line",
	"editor.undo",
	"editor.redo",
	"editor.delete-line",
	"editor.duplicate-line",
	"settingsui.open",
}

func (p *Plugin) keymapPreview(name string) []string {
	cmds := map[string]plugin.Command{}
	for _, c := range p.h.Commands() {
		cmds[c.ID] = c
	}
	entries := keys.PresetEntries(name)
	if len(entries) == 0 {
		entries = defaultPresetEntries(cmds)
	}
	lines := []string{
		settings.KeymapLabel(name) + " — " + settings.KeymapDescription(name),
		"",
	}
	for _, entry := range entries {
		title := entry.Command
		if c, ok := cmds[entry.Command]; ok && c.Title != "" {
			title = c.Title
		}
		lines = append(lines, fmt.Sprintf("%-24s %s", title, formatBindingList(entry.Keys)))
	}
	return lines
}

func defaultPresetEntries(cmds map[string]plugin.Command) []keys.PresetEntry {
	var out []keys.PresetEntry
	for _, id := range basicPreviewCommands {
		if c, ok := cmds[id]; ok && len(c.Keys) > 0 {
			out = append(out, keys.PresetEntry{Command: id, Keys: c.Keys})
		}
	}
	return out
}

func formatBindingList(bindings []string) string {
	shown := make([]string, len(bindings))
	for i, b := range bindings {
		shown[i] = keys.Display(b)
	}
	return strings.Join(shown, ", ")
}

func (p *Plugin) registerGoCommands() {
	p.documentCommand("go.line", "Go to Line…", "Go", p.goToLine, "ctrl+g")
	p.command("go.next-tab", "Next Tab", "Go", func() { p.stepTab(1) }, "ctrl+pgdown", "ctrl+tab")
	p.command("go.previous-tab", "Previous Tab", "Go", func() { p.stepTab(-1) }, "ctrl+pgup", "ctrl+shift+tab")
	for i := 1; i <= 9; i++ {
		index := i - 1
		p.h.AddCommand(plugin.Command{
			ID: "go.tab-" + strconv.Itoa(i), Title: "Go to Tab " + strconv.Itoa(i), Category: "Go", Hidden: true,
			Keys:    []string{"alt+" + strconv.Itoa(i)},
			Enabled: func() bool { return index < p.h.TabCount() },
			Run:     func() { p.h.ActivateTab(index) },
		})
	}
}

func (p *Plugin) stepTab(delta int) {
	if n := p.h.TabCount(); n > 0 {
		p.h.ActivateTab((p.h.ActiveTab() + delta + n) % n)
	}
}

func parseLineColumn(value string) (line, column int, ok bool) {
	head, tail, hasColumn := strings.Cut(strings.TrimSpace(value), ":")
	line, err := strconv.Atoi(strings.TrimSpace(head))
	if err != nil {
		return 0, 0, false
	}
	column = 1
	if hasColumn && strings.TrimSpace(tail) != "" {
		if column, err = strconv.Atoi(strings.TrimSpace(tail)); err != nil {
			return 0, 0, false
		}
	}
	return line, column, true
}

func (p *Plugin) goToLine(d plugin.Document) {
	b := d.Buffer()
	count := b.LineCount()
	p.h.Prompt(plugin.PromptOptions{
		Title:       "Go to Line",
		Label:       fmt.Sprintf("Line 1–%d, optionally line:column. Negative counts from the end.", count),
		Placeholder: strconv.Itoa(b.Cursor().Line + 1),
		Validate: func(value string) string {
			if _, _, ok := parseLineColumn(value); !ok {
				return "Enter a line number, for example 42 or 42:7"
			}
			return ""
		},
		OnAccept: func(value string) {
			line, column, _ := parseLineColumn(value)
			if line < 0 {
				line = count + 1 + line
			}
			line = min(max(1, line), count)
			col := buffer.GraphemeToCol(b.Line(line-1), max(0, column-1))
			p.h.RevealPosition(d, buffer.Pos{Line: line - 1, Col: col})
			p.h.FocusEditor()
		},
	})
}

func (p *Plugin) registerHelpCommands() {
	p.h.AddCommand(plugin.Command{
		ID: "help.keyboard-shortcuts", Title: "Keyboard Shortcuts", Category: "Help", Keys: []string{"ctrl+f1"},
		Keywords: []string{"keybindings", "shortcuts", "hotkeys", "keyboard shortcuts settings"}, Run: p.keyboardShortcuts,
	})
	p.command("help.welcome", "Welcome", "Help", p.h.ShowWelcome)
	p.command("help.about", "About MDO", "Help", func() {
		p.h.Confirm(plugin.ConfirmOptions{
			Title:   "MDO",
			Message: "mdo " + p.h.Version() + "\nWrite, Mathlines, Deck and Pixels: an office suite for plain Markdown files, in your terminal.",
		})
	})
	p.command("tools.open-settings", "Open Settings File", "Tools", p.openSettingsFile)
}

func (p *Plugin) openSettingsFile() {
	_, err := p.h.OpenDocument(p.h.SettingsPath())
	p.fail("Open", err)
}
