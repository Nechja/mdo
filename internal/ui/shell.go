package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
	"mdoffice/internal/ui/widget"
)

type OpenTarget struct {
	Path      string
	Line, Col int
}

type Options struct {
	Workspace     *app.Workspace
	Store         ports.ConfigStore
	Settings      settings.Settings
	Themes        *theme.Registry
	ThemeOverride string
	Clipboard     ports.Clipboard
	FS            ports.FS
	Plugins       []plugin.Plugin
	Open          []OpenTarget
	Getenv        ports.Env
	Services      ports.Services
	Version       string
	VaultReason   string
	ConfigCreated bool
	FolderNotice  string
	StateDir      string
	SettingsPath  string
	Logf          func(format string, args ...any)
	Warnings      []string
	SessionKey    string
	DebugCommands bool
	DebugFaultIn  string
}

type Model struct {
	hoveredTab   int
	output       outputCache
	colorDepth   draw.Depth
	toastAvoid   draw.Rect
	caretRow     draw.Rect
	terminated   bool
	relaunch     string
	quitWaiting  int
	frameSeq     uint64
	perf         perfStats
	colorless    bool
	gfx          *graphics
	posts        postQueue
	opts         Options
	workspace    *app.Workspace
	registry     *plugin.Registry
	keymap       *keys.Keymap
	settings     settings.Settings
	themes       *theme.Registry
	theme        *theme.Theme
	preview      *theme.Theme
	previewOwner string
	icons        icons.Set
	session      settings.Session

	width, height int
	ready         bool
	enhancedKeys  bool
	focused       bool
	quitting      bool
	zen           bool

	tabs      []*tab
	active    int
	activated *tab
	tabScroll int
	switcher  switcherCache

	focus         focusTarget
	docks         [3]dockState
	menuBar       *widget.MenuBar
	context       *contextMenu
	overlays      []*overlay
	overlaySeq    int
	toasts        *widget.Toasts
	completion    *completionState
	hover         *hoverState
	pendingKeys   []string
	status        statusMessage
	copyNote      bool
	copyExplained bool
	busy          []busyTask
	busySeq       int
	spinnerTick   int

	zones     draw.Zones
	clicks    clickTracker
	scheduler scheduler
	program   *tea.Program
	cmds      []tea.Cmd

	lastCursor      cursorSnapshot
	lastEdit        time.Time
	lastInput       time.Time
	unprompted      bool
	waitingDialogs  []func()
	lastKey         time.Time
	autosave        autosaveState
	hotExitArmed    bool
	recoveryWarned  bool
	historyWarned   bool
	strandWarned    error
	outsideHinted   bool
	shared          map[string]any
	vaultRefresh    vaultRefresh
	dirty           bool
	viewed          bool
	rearmed         bool
	lastView        tea.View
	sessionSaved    string
	sessionWriter   backgroundWriter
	ticking         bool
	themeAnim       themeAnimState
	recovery        recoveryState
	shellFailure    *plugin.Failure
	diskWatch       diskWatchState
	closeAsking     bool
	closeQueue      []*tab
	layout          frameLayout
	hosts           map[string]*host
	welcome         welcomeState
	menuSync        menuSyncState
	cachedDensity   densityMetrics
	densityReady    bool
	startingUp      bool
	memoryAdopted   bool
	settingsUnsaved bool
	replayPress     bool
	primary         primarySelection
	recentTabs      []*tab
	lastSaveFolder  string
	closedTabs      []closedTab
	viewRect        draw.Rect
	panelRects      [3]draw.Rect
	sidebarMadeRoom bool
	setupGuideAsked bool
}

type menuSyncState struct {
	viewTitle     string
	keymapGen     uint64
	synced        bool
	syncGen       uint64
	editorFocused bool
}

type autosaveState struct {
	armed      bool
	errors     map[int]string
	unwritable map[string]bool
}

type diskWatchState struct {
	externalPrompts map[int]bool
	heldPrompts     map[int]bool
	holds           int
	conflicts       map[*app.Document]*openConflict
}

type recoveryState struct {
	paths  []string
	offers []recoveryOffer
	asking bool
}

type cursorSnapshot struct {
	docID int
	sel   buffer.Selection
}

type focusKind int

const (
	focusEditor focusKind = iota
	focusPanel
)

type focusTarget struct {
	kind  focusKind
	panel string
}

type statusMessage struct {
	text    string
	set     time.Time
	expires time.Time
}

const statusGrace = time.Second

type busyTask struct {
	id    int
	owner string
	label string
}

const shellOwner = "shell"

func New(o Options) *Model {
	o.Services = withDefaults(o.Services)
	if o.Getenv == nil {
		o.Getenv = func(string) string { return "" }
	}
	if o.Logf == nil {
		o.Logf = func(string, ...any) {}
	}
	m := &Model{
		opts:          o,
		workspace:     o.Workspace,
		registry:      plugin.NewRegistry(),
		keymap:        keys.NewKeymap(),
		settings:      o.Settings,
		themes:        o.Themes,
		menuBar:       widget.NewMenuBar(),
		toasts:        widget.NewToasts(),
		focused:       true,
		hosts:         map[string]*host{},
		active:        -1,
		hoveredTab:    -1,
		gfx:           newGraphics(),
		themeAnim:     themeAnimState{start: time.Now()},
		sessionWriter: backgroundWriter{onPanic: func(r any) { o.Logf("session write panic: %v", r) }},
	}
	if f, ok := o.FS.(outsideLinkFollower); ok {
		f.FollowOutsideLinks(m.settings.Vault.FollowOutsideSymlinks)
	}
	m.syncHidden()
	m.useIcons(icons.Resolve(m.settings.UI.Icons, o.Getenv))
	m.applyDensity()
	m.theme = m.resolveInitialTheme()
	session, err := o.Store.LoadSession()
	if err != nil {
		o.Logf("load session: %v", err)
	}
	m.session = session
	m.adoptRememberedOptions()
	m.docks[plugin.DockLeft] = dockState{visible: m.settings.Sidebar.Visible, size: m.settings.Sidebar.Width}
	m.docks[plugin.DockRight] = dockState{size: m.settings.UI.RightPanelWidth}
	m.docks[plugin.DockBottom] = dockState{size: m.settings.UI.BottomPanelHeight}
	m.registry.OnFailure(m.pluginFailed)
	m.menuBar.OnRun = func(run func()) { m.guardShell(run) }
	m.workspace.OnEvent(m.workspaceEvent)
	m.registerEditorCommands()
	m.registerDockCommands()
	m.activatePlugins()
	m.restoreDocks()
	m.applyKeybindings()
	m.openInitialTabs()
	m.sessionSaved = m.sessionSignature()
	for _, w := range o.Warnings {
		m.toast(plugin.ToastWarn, w)
	}
	m.showFolderNotice()
	return m
}

func (m *Model) SetProgram(p *tea.Program) { m.program = p }

func (m *Model) RecoveryFiles() []string { return m.recovery.paths }

func (m *Model) RecoveryError() error { return m.workspace.RecoveryError() }

func (m *Model) resolveInitialTheme() *theme.Theme {
	if id := m.opts.ThemeOverride; id != "" {
		if t, ok := m.themes.Get(theme.NormalizeID(id)); ok {
			return t
		}
	}
	return m.themes.GetOrDefault(m.settings.Theme)
}

func (m *Model) activeTheme() *theme.Theme {
	if m.preview != nil {
		return m.preview
	}
	return m.theme
}

func (m *Model) activatePlugins() {
	for _, p := range m.opts.Plugins {
		manifest := p.Manifest()
		if !m.settings.PluginEnabled(manifest.ID, !manifest.DisabledByDefault) {
			m.registry.Disable(manifest.ID)
			continue
		}
		m.registry.Activate(p, m.hostFor(manifest.ID))
	}
}

func (m *Model) raiseShellFailure() {
	if f := m.shellFailure; f != nil {
		m.shellFailure = nil
		panic(f.Value)
	}
}

func (m *Model) pluginFailed(f plugin.Failure) {
	m.opts.Logf("plugin %s panicked: %v\n%s", f.Plugin, f.Value, f.Stack)
	if f.Plugin == shellOwner {
		m.shellFailure = &f
		return
	}
	m.dropPluginState(f.Plugin)
	m.toast(plugin.ToastError, "Plugin "+m.pluginName(f.Plugin)+" crashed and was disabled")
	m.applyKeybindings()
}

func (m *Model) pluginName(id string) string {
	for _, p := range m.opts.Plugins {
		if p.Manifest().ID == id && p.Manifest().Name != "" {
			return p.Manifest().Name
		}
	}
	return id
}

func (m *Model) dropPluginState(owner string) {
	m.scheduler.cancelOwner(owner)
	for _, t := range m.tabs {
		if t.viewOwner == owner {
			t.clearView()
		}
	}
	kept := m.overlays[:0]
	for _, o := range m.overlays {
		if o.owner != owner {
			kept = append(kept, o)
		}
	}
	m.overlays = kept
	if m.completion != nil && m.completion.owner == owner {
		m.completion = nil
	}
	m.busy = slices.DeleteFunc(m.busy, func(b busyTask) bool { return b.owner == owner })
	if m.preview != nil && m.previewOwner == owner {
		m.previewTheme("", nil)
	}
	if m.focus.kind == focusPanel && m.registry.PanelOwner(m.focus.panel) == "" {
		m.focus = focusTarget{}
	}
}

func (m *Model) guardShell(fn func()) {
	if fn != nil {
		fn()
	}
}

func (m *Model) applyKeybindings() {
	fresh := keys.NewKeymap()
	for _, c := range m.registry.Commands() {
		fresh.Bind(c.ID, c.Keys...)
		fresh.SetRank(c.ID, int(c.Scope))
	}
	fresh.SetPreset(keys.PresetBindings(m.settings.Keymap))
	fresh.SetOverrides(m.settings.Keybindings)
	m.keymap = fresh
	m.applyWidgetNavKeys()
	m.menuSync.keymapGen++
	m.menuSync.synced = false
	m.syncMenuBar()
}

type navKeyTarget interface {
	SetNavKeys(widget.NavKeys)
}

func (m *Model) widgetNavKeys() widget.NavKeys {
	if m.keymap == nil {
		return widget.NavKeys{}
	}
	return widget.NavKeys{
		Up:       singleStepKeys(m.keymap.Bindings("editor.cursor-up")),
		Down:     singleStepKeys(m.keymap.Bindings("editor.cursor-down")),
		Left:     singleStepKeys(m.keymap.Bindings("editor.cursor-left")),
		Right:    singleStepKeys(m.keymap.Bindings("editor.cursor-right")),
		PageUp:   singleStepKeys(m.keymap.Bindings("editor.cursor-page-up")),
		PageDown: singleStepKeys(m.keymap.Bindings("editor.cursor-page-down")),
		Home:     singleStepKeys(m.keymap.Bindings("editor.cursor-doc-start")),
		End:      singleStepKeys(m.keymap.Bindings("editor.cursor-doc-end")),
	}
}

func singleStepKeys(bindings []string) []string {
	var out []string
	for _, b := range bindings {
		if b != "" && !strings.Contains(b, " ") {
			out = append(out, b)
		}
	}
	return out
}

func (m *Model) applyWidgetNavKeys() {
	nav := m.widgetNavKeys()
	if m.menuBar != nil {
		m.menuBar.SetNavKeys(nav)
	}
	if m.context != nil && m.context.menu != nil {
		m.context.menu.SetNavKeys(nav)
	}
	for _, o := range m.overlays {
		if target, ok := o.spec.Component.(navKeyTarget); ok {
			target.SetNavKeys(nav)
		}
	}
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(m.scanVaultCmd(), m.pollCmd(), m.startGraphics(), m.startThemeAnim())
}

func (m *Model) now() time.Time { return time.Now() }

func (m *Model) queue(cmd tea.Cmd) {
	if cmd != nil {
		m.cmds = append(m.cmds, cmd)
	}
}

func (m *Model) flush() tea.Cmd {
	if len(m.cmds) == 0 {
		return nil
	}
	cmds := m.cmds
	m.cmds = nil
	return tea.Batch(cmds...)
}

func (m *Model) toast(level plugin.ToastLevel, text string) {
	m.toastFrom(widget.ToastOrigin{Source: shellOwner}, level, text)
}

func (m *Model) toastFrom(origin widget.ToastOrigin, level plugin.ToastLevel, text string) {
	text = m.withCopyNote(text)
	m.toasts.PushFrom(origin, level, text, m.now())
	m.ensureTicking()
}

func (m *Model) toastWithAction(level plugin.ToastLevel, text, label string, run func()) {
	m.toastWithActionFrom(shellOwner, level, text, label, run)
}

func (m *Model) toastWithActionFrom(source string, level plugin.ToastLevel, text, label string, run func()) {
	m.toasts.PushActionFrom(widget.ToastOrigin{Source: source}, level, text, label, m.shownKeys(toastActionCommand), run, m.now())
	m.ensureTicking()
}

func (m *Model) toastUndoFrom(source string, level plugin.ToastLevel, text, label string, run func()) {
	m.toasts.PushUndoFrom(widget.ToastOrigin{Source: source}, level, text, label, m.shownKeys(toastActionCommand), run, m.now())
	m.ensureTicking()
}

func (m *Model) toastClickOnlyFrom(source string, level plugin.ToastLevel, text, label string, run func()) {
	m.toasts.PushClickOnlyFrom(widget.ToastOrigin{Source: source}, level, text, label, run, m.now())
	m.ensureTicking()
}

func (m *Model) runToastAction() bool { return m.toasts.RunLatestAction(m.now()) }

func (m *Model) setStatus(text string) {
	text = m.withCopyNote(text)
	m.dirty = true
	m.status = statusMessage{text: text, set: m.now(), expires: m.now().Add(4 * time.Second)}
	m.scheduler.after(m, shellOwner, 4100*time.Millisecond, func() {})
}

func (m *Model) clearStatus() {
	if m.status.text == "" {
		return
	}
	soon := m.status.set.Add(statusGrace)
	if !m.now().Before(soon) {
		m.status = statusMessage{}
		m.dirty = true
		return
	}
	if soon.Before(m.status.expires) {
		m.status.expires = soon
		m.scheduler.after(m, shellOwner, soon.Sub(m.now())+10*time.Millisecond, func() {})
	}
}

func (m *Model) Settings() settings.Settings { return m.settings }
