package ui

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
	"mdoffice/internal/ui/widget"
)

type host struct {
	plugin.Registration
	m *Model
}

func (m *Model) hostFor(owner string) *host {
	if h, ok := m.hosts[owner]; ok {
		return h
	}
	h := &host{Registration: plugin.Registration{Owner: owner, Registry: m.registry}, m: m}
	m.hosts[owner] = h
	return h
}

func (h *host) guard(fn func()) { h.Registry.Guard(h.Owner, fn) }

func (h *host) guardFunc(fn func()) func() {
	if fn == nil {
		return nil
	}
	return func() { h.guard(fn) }
}

func (h *host) guardBool(fn func() bool) func() bool {
	if fn == nil {
		return nil
	}
	return func() (out bool) {
		h.guard(func() { out = fn() })
		return out
	}
}

func (h *host) guardItems(items []plugin.MenuItem) []plugin.MenuItem {
	out := make([]plugin.MenuItem, len(items))
	for i, item := range items {
		item.Run = h.guardFunc(item.Run)
		item.Enabled = h.guardBool(item.Enabled)
		item.Checked = h.guardBool(item.Checked)
		item.Visible = h.guardBool(item.Visible)
		if item.Submenu != nil {
			item.Submenu = h.guardItems(item.Submenu)
		}
		if dynamic := item.Dynamic; dynamic != nil {
			item.Dynamic = func() (out []plugin.MenuItem) {
				h.guard(func() { out = h.guardItems(dynamic()) })
				return out
			}
		}
		out[i] = item
	}
	return out
}

func (h *host) guardSegment(s plugin.StatusSegment) plugin.StatusSegment {
	if text := s.Text; text != nil {
		s.Text = func() (out string) {
			h.guard(func() { out = text() })
			return out
		}
	}
	if compact := s.Compact; compact != nil {
		s.Compact = func() (out string) {
			h.guard(func() { out = compact() })
			return out
		}
	}
	s.OnClick = h.guardFunc(s.OnClick)
	return s
}

type guardedComponent struct {
	h     *host
	inner plugin.Component
}

func (g guardedComponent) Draw(c draw.Canvas, focused bool) {
	g.h.guard(func() { g.inner.Draw(c, focused) })
}

func (g guardedComponent) HandleKey(e plugin.KeyEvent) (handled bool) {
	g.h.guard(func() { handled = g.inner.HandleKey(e) })
	return handled
}

func (g guardedComponent) HandleMouse(e plugin.MouseEvent) (handled bool) {
	g.h.guard(func() { handled = g.inner.HandleMouse(e) })
	return handled
}

func (g guardedComponent) HandlePaste(text string) (handled bool) {
	if p, ok := g.inner.(plugin.Paster); ok {
		g.h.guard(func() { handled = p.HandlePaste(text) })
	}
	return handled
}

func (g guardedComponent) CopyText(cut bool) (text string, ok bool) {
	if c, isCopier := g.inner.(plugin.Copier); isCopier {
		g.h.guard(func() { text, ok = c.CopyText(cut) })
	}
	return text, ok
}

func (g guardedComponent) FocusChanged(focused bool) {
	if aware, ok := g.inner.(plugin.FocusAware); ok {
		g.h.guard(func() { aware.FocusChanged(focused) })
	}
}

func (g guardedComponent) cancels() bool {
	_, ok := g.inner.(plugin.Canceller)
	return ok
}

func (g guardedComponent) Cancel() {
	if canceller, ok := g.inner.(plugin.Canceller); ok {
		g.h.guard(canceller.Cancel)
	}
}

func (g guardedComponent) Close() {
	if closer, ok := g.inner.(plugin.Closer); ok {
		g.h.guard(closer.Close)
	}
}

func (h *host) AddMenuItems(menu string, group int, items ...plugin.MenuItem) {
	h.Registration.AddMenuItems(menu, group, h.guardItems(items)...)
}

func (h *host) AddContextMenu(target plugin.ContextTarget, provider plugin.ContextMenuProvider) {
	h.Registration.AddContextMenu(target, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		return h.guardItems(provider(ctx))
	})
}

func (h *host) AddPanel(p plugin.Panel) {
	p.Component = guardedComponent{h: h, inner: p.Component}
	h.Registration.AddPanel(p)
}

func (h *host) AddView(v plugin.ViewSpec) {
	if available := v.Available; available != nil {
		v.Available = func(d plugin.Document, line int) (ok bool) {
			h.guard(func() { ok = available(d, line) })
			return ok
		}
	}
	if open := v.Open; open != nil {
		v.Open = func(d plugin.Document, line int) (view plugin.DocumentView) {
			h.guard(func() { view = open(d, line) })
			return view
		}
	}
	h.Registration.AddView(v)
}

func (h *host) AddStatusSegment(s plugin.StatusSegment) {
	h.Registration.AddStatusSegment(h.guardSegment(s))
}

func (h *host) AddCommand(c plugin.Command) {
	c.Preferred = h.guardBool(c.Preferred)
	h.Registration.AddCommand(c)
	h.m.keymap.Bind(c.ID, c.Keys...)
	h.m.keymap.SetRank(c.ID, int(c.Scope))
}

func (h *host) Documents() []plugin.Document {
	docs := h.m.workspace.Documents()
	out := make([]plugin.Document, len(docs))
	for i, d := range docs {
		out[i] = d
	}
	return out
}

func (h *host) ActiveDocument() plugin.Document {
	if doc := h.m.activeDoc(); doc != nil {
		return doc
	}
	return nil
}

func (h *host) OpenDocument(path string) (plugin.Document, error) {
	doc, err := h.m.openPath(h.m.absPath(path))
	if err != nil {
		return nil, err
	}
	return doc, nil
}

func (h *host) OpenDocumentAt(path string, pos buffer.Pos) (plugin.Document, error) {
	doc, err := h.m.openPathAt(h.m.absPath(path), pos)
	if err != nil {
		return nil, err
	}
	return doc, nil
}

func (h *host) NewDocument(content string) plugin.Document { return h.m.newDocument(content) }

func (h *host) OpenVirtualDocument(v plugin.VirtualDocument) plugin.Document {
	return h.m.openVirtual(v)
}

func (h *host) VirtualKey(d plugin.Document) string {
	if doc, ok := d.(interface{ Virtual() string }); ok {
		return doc.Virtual()
	}
	return ""
}

func (h *host) ActivateDocument(d plugin.Document) {
	if t := h.m.tabOf(d); t != nil {
		h.m.activateTab(h.m.tabIndex(t.doc))
	}
}

func (h *host) SaveDocument(d plugin.Document) error {
	t := h.m.tabOf(d)
	if t == nil {
		return errNotOpen
	}
	return h.m.saveTab(t, nil)
}

func (h *host) SaveDocumentAs(d plugin.Document, path string) error {
	t := h.m.tabOf(d)
	if t == nil {
		return errNotOpen
	}
	return h.m.saveTabAs(t, h.m.absPath(path))
}

func (h *host) PromptSaveAs(d plugin.Document) {
	if t := h.m.tabOf(d); t != nil {
		h.m.promptSaveAs(t, nil)
	}
}

func (h *host) ReloadDocument(d plugin.Document) error {
	t := h.m.tabOf(d)
	if t == nil {
		return errNotOpen
	}
	if h.m.viewHoldsAnEdit(t.doc) {
		h.m.post(h.m.checkExternalChanges)
		return errEditHeld
	}
	return h.m.workspace.Reload(t.doc)
}

func (h *host) CloseDocument(d plugin.Document) {
	if t := h.m.tabOf(d); t != nil {
		h.m.requestCloseTab(h.m.tabIndex(t.doc))
	}
}

func (h *host) RevealPosition(d plugin.Document, pos buffer.Pos) { h.m.revealPosition(d, pos) }

func (h *host) RevealRange(d plugin.Document, r buffer.Range) { h.m.revealRange(d, r) }

func (h *host) CursorScreenPosition() (x, y int, ok bool) { return h.m.cursorScreen() }

func (m *Model) cursorScreen() (x, y int, ok bool) {
	if ed := m.activeEditor(); ed != nil {
		return ed.CursorScreen()
	}
	return 0, 0, false
}

func (h *host) OpenView(d plugin.Document, viewID string, line int) error {
	return h.m.openView(d, viewID, line)
}

func (h *host) CloseView(d plugin.Document) { h.m.closeView(d) }

func (h *host) ActiveViewID(d plugin.Document) string {
	if t := h.m.tabOf(d); t != nil {
		return t.viewID
	}
	return ""
}

func (h *host) Views() []plugin.ViewSpec { return h.Registry.Views() }

func (h *host) RunCommand(id string) bool { return h.m.runCommand(id) }

func (h *host) RunChosenCommand(id string) bool {
	if h.m.editorCommandBehindPanel(id) {
		h.m.focus = focusTarget{}
	}
	return h.m.runFocusingShownPanel(id)
}

func (h *host) TreeBadges() map[string]plugin.TreeBadge { return h.Registry.TreeBadges() }

func (h *host) Commands() []plugin.Command { return h.Registry.Commands() }

func (h *host) CommandEnabled(id string) bool {
	return h.m.commandActive(id) || h.m.editorCommandBehindPanel(id)
}

func (h *host) CommandUnavailable(id string) string {
	if h.CommandEnabled(id) {
		return ""
	}
	if reason := h.Registry.CommandReason(id); reason != "" {
		return reason
	}
	if cmd, ok := h.Registry.Command(id); ok && cmd.Scope == plugin.ScopeEditor && h.m.activeEditor() == nil && h.Registry.CommandEnabled(id) {
		return "Open a file first"
	}
	return ""
}

func (h *host) CommandKeys(id string) string { return h.m.shownKeys(id) }

func (h *host) AllCommandKeys(id string) []string { return h.m.keymap.Bindings(id) }

func (h *host) SendableCommandKeys(id string) []string {
	var out []string
	for _, b := range h.m.keymap.Bindings(id) {
		if h.m.enhancedKeys || !keys.RequiresEnhancement(b) {
			out = append(out, b)
		}
	}
	return out
}

func (h *host) Quit() { h.m.requestQuit() }

func (h *host) OpenFolder(dir string) { h.m.openFolder(dir) }

func (h *host) ZenMode() bool { return h.m.zen }

func (h *host) SetZenMode(on bool) { h.m.zen = on }

func (h *host) OpenMenu(title string) { h.m.openMenu(title) }

func (h *host) TabCount() int { return len(h.m.tabs) }

func (h *host) ActiveTab() int { return h.m.active }

func (h *host) ActivateTab(index int) { h.m.activateTab(index) }

func (h *host) CloseTab(index int) { h.m.requestCloseTab(index) }

func (h *host) CloseTabs(indices []int) { h.m.requestCloseTabs(indices) }

func (h *host) ShowWelcome() { h.m.showWelcome() }

func (h *host) SetStatusMessage(text string) { h.m.setStatus(text) }

func (h *host) EditorAction(name string) bool { return h.m.editorAction(name) }

func (h *host) ShowPanel(id string) { h.m.showPanel(id) }

func (h *host) HidePanel(id string) { h.m.hidePanel(id) }

func (h *host) TogglePanel(id string) { h.m.togglePanel(id) }

func (h *host) PanelVisible(id string) bool { return h.m.panelVisible(id) }

func (h *host) FocusPanel(id string) { h.m.focusPanel(id) }

func (h *host) FocusEditor() { h.m.setFocus(focusTarget{}) }

func (h *host) ShowCompletion(c plugin.Completion) { h.m.showCompletion(h.Owner, c) }

func (h *host) RefreshCompletion() { h.m.requeryCompletion(h.Owner) }

func (h *host) HideCompletion() { h.m.hideCompletion(false) }

func (h *host) CompletionVisible() bool { return h.m.completion != nil }

func (h *host) ShowHover(d plugin.Document, pos buffer.Pos, hover plugin.Hover) {
	h.m.showHover(d, pos, hover)
}

func (h *host) Redraw() { h.m.post(h.m.registry.InvalidateDecorations) }

func (h *host) ScreenSize() (width, height int) { return h.m.width, h.m.height }

func (h *host) OpenOverlay(o plugin.Overlay) plugin.OverlayHandle {
	o.Component = guardedComponent{h: h, inner: o.Component}
	o.OnClose = h.guardFunc(o.OnClose)
	if measure := o.Measure; measure != nil {
		o.Measure = func(maxW, maxH int) (w, height int) {
			h.guard(func() { w, height = measure(maxW, maxH) })
			return w, height
		}
	}
	return h.m.openOverlay(h.Owner, o, o.Measure, !o.Modal || o.DismissOutside)
}

func (h *host) Pick(o plugin.PickOptions) plugin.Picker {
	if onQuery := o.OnQuery; onQuery != nil {
		o.OnQuery = func(query string, p plugin.Picker) { h.guard(func() { onQuery(query, p) }) }
	}
	if preview := o.Preview; preview != nil {
		o.Preview = func(item plugin.PickItem) (lines []string) {
			h.guard(func() { lines = preview(item) })
			return lines
		}
	}
	o.OnHighlight = guardItem(h, o.OnHighlight)
	o.OnAccept = guardItem(h, o.OnAccept)
	keys := make([]plugin.PickKey, len(o.Keys))
	for i, k := range o.Keys {
		keys[i] = plugin.PickKey{Key: k.Key, Run: guardItem(h, k.Run), Stay: k.Stay}
	}
	o.Keys = keys
	o.OnCancel = h.guardFunc(o.OnCancel)
	return h.m.pick(h.Owner, o)
}

func guardItem(h *host, fn func(plugin.PickItem)) func(plugin.PickItem) {
	if fn == nil {
		return nil
	}
	return func(item plugin.PickItem) { h.guard(func() { fn(item) }) }
}

func (h *host) Prompt(o plugin.PromptOptions) {
	if validate := o.Validate; validate != nil {
		o.Validate = func(value string) (problem string) {
			h.guard(func() { problem = validate(value) })
			return problem
		}
	}
	if complete := o.Complete; complete != nil {
		o.Complete = func(value string) (candidates []string) {
			h.guard(func() { candidates = complete(value) })
			return candidates
		}
	}
	if accept := o.OnAccept; accept != nil {
		o.OnAccept = func(value string) { h.guard(func() { accept(value) }) }
	}
	o.OnCancel = h.guardFunc(o.OnCancel)
	h.m.prompt(h.Owner, o)
}

func (h *host) Confirm(o plugin.ConfirmOptions) {
	if choice := o.OnChoice; choice != nil {
		o.OnChoice = func(index int) { h.guard(func() { choice(index) }) }
	}
	h.m.confirm(h.Owner, o)
}

func (h *host) PopupMenu(x, y int, items []plugin.MenuItem) { h.m.popupMenu(x, y, h.guardItems(items)) }

func (h *host) ShowContextMenu(ctx plugin.ContextInfo, x, y int) { h.m.openContextMenu(ctx, x, y) }

func (h *host) Toast(level plugin.ToastLevel, text string) {
	if level == plugin.ToastError && h.m.refusalPending() {
		return
	}
	h.m.toastFrom(widget.ToastOrigin{Source: h.Owner}, level, text)
}

func (h *host) DismissProblems() { h.m.toasts.DismissProblemsFrom(h.Owner, h.m.now()) }

func (h *host) DismissHints() { h.m.toasts.DismissHintsFrom(h.Owner, h.m.now()) }

func (h *host) ToastHere(level plugin.ToastLevel, text string) {
	h.m.toastFrom(widget.ToastOrigin{Source: h.Owner, Place: h.m.activated}, level, text)
}

func (h *host) ToastWithAction(level plugin.ToastLevel, text string, action plugin.ToastAction) {
	if action.Label == "" || action.Run == nil {
		h.Toast(level, text)
		return
	}
	owner, run := h.Owner, action.Run
	guarded := func() { h.m.registry.Guard(owner, run) }
	switch {
	case action.ClickOnly:
		h.m.toastClickOnlyFrom(owner, level, text, action.Label, guarded)
		return
	case action.Undoes:
		h.m.toastUndoFrom(owner, level, text, action.Label, guarded)
		return
	}
	h.m.toastWithActionFrom(owner, level, text, action.Label, guarded)
}

func (h *host) Busy(label string) (done func()) { return h.m.startBusy(h.Owner, label) }

func (h *host) HoldDiskChecks() (release func()) {
	h.m.diskWatch.holds++
	released := false
	return func() {
		if !released {
			released = true
			h.m.diskWatch.holds--
		}
	}
}

func (h *host) Vault() *vault.Vault { return h.m.workspace.Vault() }

func (h *host) VaultRoot() string { return h.m.workspace.Root() }

func (h *host) CodeProject() bool { return h.m.folderFacts().code }

func (h *host) RecordSetupGuide(state string) { h.m.recordSetupGuide(state) }

func (h *host) Memory() plugin.Options {
	return plugin.NewOptions(func(key string) (any, bool) { return h.m.session.Recalled(h.Owner, key) })
}

func (h *host) Remember(key string, value any) { h.m.remember(h.Owner, key, value) }

func (h *host) SharedRepository() bool { return h.m.workspace.SharedHistory(h.m.workspace.Root()) }

func (h *host) Settings() settings.Settings { return h.m.settings }

func (h *host) UpdateSettings(change func(s *settings.Settings)) error {
	return h.m.updateSettings(change)
}

func (h *host) option(key string) (any, bool) {
	p, ok := h.m.settings.Plugins[h.Owner]
	if !ok || p.Options == nil {
		return nil, false
	}
	v, ok := p.Options[key]
	return v, ok
}

func (h *host) Options() plugin.Options { return plugin.NewOptions(h.option) }

func (h *host) OptionsOf(owner string) plugin.Options {
	return plugin.NewOptions(func(key string) (any, bool) { return h.pluginOption(owner, key) })
}

func (h *host) pluginOption(owner, key string) (any, bool) {
	if p, ok := h.m.settings.Plugins[owner]; ok {
		if v, ok := p.Options[key]; ok {
			return v, true
		}
	}
	return h.Registry.DeclaredDefault(owner, key)
}

func (h *host) SetOption(key string, value any) error {
	owner := h.Owner
	return h.m.updateSettings(func(s *settings.Settings) {
		p, ok := s.Plugins[owner]
		if !ok {
			p = settings.Plugin{Enabled: true}
		}
		options := map[string]any{}
		for k, v := range p.Options {
			options[k] = v
		}
		options[key] = value
		p.Options = options
		s.Plugins[owner] = p
	})
}

func (h *host) Theme() *theme.Theme { return h.m.activeTheme() }

func (h *host) Themes() *theme.Registry { return h.m.themes }

func (h *host) ColorDepth() (draw.Depth, bool) { return h.m.renderedDepth() }

func (h *host) Graphics() plugin.GraphicsCaps { return h.m.gfx.caps }

func (h *host) CheckDerivedWrite(path string) error { return h.m.workspace.CheckDerivedWrite(path) }

func (h *host) RewriteNote(path string, change func(old []byte) []byte) error {
	return h.m.workspace.RewriteNote(path, change)
}

func (h *host) SetTheme(id string, persist bool) error { return h.m.setTheme(id, persist) }

func (h *host) PreviewTheme(t *theme.Theme) { h.m.previewTheme(h.Owner, t) }

func (h *host) Style(role theme.Role) draw.Style {
	return draw.FromTheme(h.m.activeTheme().Style(role))
}

func (h *host) Icons() icons.Set { return h.m.icons }

func (h *host) FS() ports.FS { return h.m.workspace.TrackedFS(h.m.opts.FS) }

func (h *host) Config() ports.ConfigStore { return h.m.opts.Store }

func (h *host) Files() []string { return h.m.workspace.Files() }

func (h *host) FilesAsync(done func(files []string)) {
	list := h.m.workspace.FreshFileLister()
	type listing struct {
		files []string
		wait  func() []string
	}
	h.Go(func() any {
		files, wait := list()
		return listing{files, wait}
	}, func(result any) {
		first := result.(listing)
		done(first.files)
		if first.wait == nil {
			return
		}
		h.Go(func() any { return first.wait() }, func(result any) {
			if files := result.([]string); !slices.Equal(files, first.files) {
				done(slices.Clone(files))
			}
		})
	})
}

func (h *host) ListDir(dir string) ([]plugin.FileEntry, error) { return h.DirLister()(dir) }

func (h *host) DirLister() func(dir string) ([]plugin.FileEntry, error) {
	list := h.m.workspace.DirLister()
	return func(dir string) ([]plugin.FileEntry, error) {
		entries, err := list(dir)
		out := make([]plugin.FileEntry, len(entries))
		for i, e := range entries {
			out[i] = plugin.FileEntry{Name: e.Name, Path: e.Path, IsDir: e.IsDir}
		}
		return out, err
	}
}

func (h *host) CreateFile(path string) error {
	err := h.m.workspace.CreateFile(h.m.absPath(path))
	h.m.registry.NotifyVault()
	return err
}

func (h *host) CreateNote(path string, data []byte) error {
	err := h.m.workspace.CreateNote(h.m.absPath(path), data)
	h.m.registry.NotifyVault()
	return err
}

func (h *host) CreateFolder(path string) error {
	return h.m.workspace.CreateFolder(h.m.absPath(path))
}

func (h *host) RenamePath(oldPath, newPath string) (int, error) {
	result, err := h.m.workspace.Rename(h.m.absPath(oldPath), h.m.absPath(newPath))
	var partly *app.LinksNotUpdatedError
	if err == nil || errors.As(err, &partly) {
		h.m.followRenamedFolder(h.m.absPath(oldPath), h.m.absPath(newPath))
	}
	h.m.warnHistoryStranded()
	h.m.registry.NotifyVault()
	return result.UpdatedLinks, err
}

func (h *host) DeletePath(path string) error {
	err := h.m.workspace.Delete(h.m.absPath(path))
	h.m.dropClosedTabs()
	h.m.registry.NotifyVault()
	return err
}

func (h *host) RelPath(path string) string { return h.m.workspace.Rel(path) }

func (h *host) RecentFiles() []string { return h.m.session.RecentFiles }

func (h *host) RecentFolders() []string { return h.m.session.RecentVaults }

func (h *host) Version() string { return h.m.opts.Version }

func (h *host) CopyText(text string) { h.m.copyText(text) }

func (h *host) ClipboardText() string { return h.m.clipboardText() }

func (h *host) ScreenText() string {
	frame := h.m.output.frames.current()
	if frame == nil {
		if h.m.width <= 0 || h.m.height <= 0 {
			return ""
		}
		frame = h.m.render()
	}
	return frame.PlainText()
}

func (h *host) StateDir() string { return h.m.opts.StateDir }

func (h *host) SettingsPath() string { return h.m.opts.SettingsPath }

func (h *host) Logf(format string, args ...any) {
	h.m.opts.Logf("["+h.Owner+"] "+format, args...)
}

func (h *host) Go(work func() any, done func(result any)) { h.m.runAsync(h.Owner, work, done) }

func (h *host) Post(fn func()) {
	h.m.post(func() { h.guard(fn) })
}

func (h *host) After(d time.Duration, fn func()) (cancel func()) {
	return h.m.scheduler.after(h.m, h.Owner, d, fn)
}

func (h *host) Debounce(d time.Duration, fn func()) (trigger func()) {
	var due time.Time
	armed := false
	var arm func(wait time.Duration)
	arm = func(wait time.Duration) {
		armed = true
		h.m.scheduler.after(h.m, h.Owner, wait, func() {
			if rest := due.Sub(h.m.now()); rest > 0 {
				h.m.rearmed = true
				arm(rest)
				return
			}
			armed = false
			fn()
		})
	}
	return func() {
		due = h.m.now().Add(d)
		if !armed {
			arm(d)
		}
	}
}

func (h *host) Throttle(d time.Duration, fn func()) (trigger func()) {
	armed := false
	return func() {
		if armed {
			return
		}
		armed = true
		h.m.scheduler.after(h.m, h.Owner, d, func() {
			armed = false
			fn()
		})
	}
}

func (h *host) Command(cmd tea.Cmd, done func(msg tea.Msg)) { h.m.runTeaCommand(h.Owner, cmd, done) }

func (m *Model) absPath(path string) string {
	if path == "" || filepath.IsAbs(path) {
		return filepath.ToSlash(filepath.Clean(path))
	}
	return filepath.ToSlash(filepath.Join(m.workspace.Root(), path))
}

func (m *Model) copyText(text string) {
	if text == "" {
		return
	}
	if err := m.opts.Clipboard.Write(text); err != nil {
		m.opts.Logf("clipboard write: %v", err)
	}
	m.queue(tea.SetClipboard(text))
	if fallback, ok := m.opts.Clipboard.(interface{ UsedFallback() bool }); ok && fallback.UsedFallback() {
		m.copyNote = true
		if !m.copyExplained {
			m.copyExplained = true
			m.setStatus(copyExplanation)
		}
	}
}

const (
	copyExplanation = "Copied via the terminal · no system clipboard"
	copySuffix      = " · via the terminal, no system clipboard"
)

func (m *Model) withCopyNote(text string) string {
	if !m.copyNote || text == copyExplanation || !strings.HasPrefix(text, "Copied") {
		return text
	}
	m.copyNote = false
	return text + copySuffix
}

func (m *Model) clipboardText() string {
	text, err := m.opts.Clipboard.Read()
	if err != nil {
		m.opts.Logf("clipboard read: %v", err)
	}
	return text
}

func (m *Model) openView(d plugin.Document, viewID string, line int) error {
	t := m.tabOf(d)
	if t == nil {
		return errNotOpen
	}
	spec, owner, ok := m.registry.View(viewID)
	if !ok {
		return errUnknownView
	}
	var view plugin.DocumentView
	m.registry.Guard(owner, func() {
		if spec.Available == nil || spec.Available(t.doc, line) {
			view = spec.Open(t.doc, line)
		}
	})
	if view == nil {
		return errViewUnavailable
	}
	m.closeView(d)
	t.view, t.viewID, t.viewOwner = view, viewID, owner
	m.activateTab(m.tabIndex(t.doc))
	return nil
}

func (m *Model) closeView(d plugin.Document) {
	t := m.tabOf(d)
	if t == nil || t.view == nil {
		return
	}
	if closer, ok := t.view.(plugin.Closer); ok {
		m.registry.Guard(t.viewOwner, closer.Close)
	}
	t.clearView()
	t.ed.RevealCursor()
}
