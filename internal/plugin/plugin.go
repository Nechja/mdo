package plugin

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/core/voice"
	"mdoffice/internal/icons"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/draw"
)

type Manifest struct {
	ID                string
	Name              string
	Description       string
	DisabledByDefault bool
	Remembers         []string
}

type Plugin interface {
	Manifest() Manifest
	Activate(h Host)
}

type Host interface {
	Registrar
	Documents
	Workbench
	Dialogs
	Environment
	Scheduler
}

type Registrar interface {
	DeclareOptions(options ...OptionSpec)
	AddPasteInterceptor(p PasteInterceptor)
	AddCommand(c Command)
	AddMenuItems(menu string, group int, items ...MenuItem)
	AddContextMenu(target ContextTarget, provider ContextMenuProvider)
	AddDecorator(d Decorator)
	AddKeyInterceptor(priority int, k KeyInterceptor)
	AddTextInputObserver(o TextInputObserver)
	AddHoverProvider(p HoverProvider)
	AddClickHandler(c ClickHandler)
	AddDocumentListener(l DocumentListener)
	AddCursorListener(l CursorListener)
	AddThemeListener(l func(t *theme.Theme))
	AddSettingsListener(l func(s settings.Settings))
	AddPanel(p Panel)
	AddView(v ViewSpec)
	AddStatusSegment(s StatusSegment)
	AddIdleListener(delay time.Duration, l func())
	AddVaultListener(l func())
	AddFocusListener(l func(focused bool))
	AddQuitHook(h QuitHook)
	AddDeactivateHook(h func())
	AddGutterClickHandler(h GutterClickHandler)
	AddTreeDecorator(d TreeDecorator)
	ShowMenuWhen(menu string, visible func() bool)
	AddFoldProvider(p FoldProvider)
	AddDocumentOptions(p DocumentOptionsProvider)
	AddBreadcrumbProvider(p BreadcrumbProvider)
}

type Documents interface {
	Documents() []Document
	ActiveDocument() Document
	OpenDocument(path string) (Document, error)
	OpenDocumentAt(path string, pos buffer.Pos) (Document, error)
	NewDocument(content string) Document
	OpenVirtualDocument(v VirtualDocument) Document
	VirtualKey(d Document) string
	ActivateDocument(d Document)
	SaveDocument(d Document) error
	SaveDocumentAs(d Document, path string) error
	PromptSaveAs(d Document)
	ReloadDocument(d Document) error
	CloseDocument(d Document)
	RevealPosition(d Document, pos buffer.Pos)
	RevealRange(d Document, r buffer.Range)
	CursorScreenPosition() (x, y int, ok bool)
	OpenView(d Document, viewID string, line int) error
	CloseView(d Document)
	ActiveViewID(d Document) string
	Views() []ViewSpec
	KeepVersion(path string, data []byte, reason history.Reason) error
	LocalVersions(path string) []history.Version
	ReadLocalVersion(path string, v history.Version) ([]byte, error)
	KeepsVersions() bool
	LocalHistoryDir() string
	ClearLocalVersions(folder string) int
	SessionStarted() time.Time
}

type Workbench interface {
	TreeBadges() map[string]TreeBadge
	RunCommand(id string) bool
	RunChosenCommand(id string) bool
	Commands() []Command
	CommandEnabled(id string) bool
	CommandUnavailable(id string) string
	CommandKeys(id string) string
	AllCommandKeys(id string) []string
	SendableCommandKeys(id string) []string
	Quit()
	OpenFolder(dir string)
	ZenMode() bool
	SetZenMode(on bool)
	OpenMenu(title string)
	TabCount() int
	ActiveTab() int
	ActivateTab(index int)
	CloseTab(index int)
	CloseTabs(indices []int)
	ShowWelcome()
	SetStatusMessage(text string)
	EditorAction(name string) bool
	ShowPanel(id string)
	HidePanel(id string)
	TogglePanel(id string)
	PanelVisible(id string) bool
	FocusPanel(id string)
	FocusEditor()
	ShowCompletion(c Completion)
	RefreshCompletion()
	HideCompletion()
	CompletionVisible() bool
	ShowHover(d Document, pos buffer.Pos, h Hover)
	Redraw()
	ScreenSize() (width, height int)
}

type Dialogs interface {
	OpenOverlay(o Overlay) OverlayHandle
	OpenCompare(r CompareRequest) OverlayHandle
	Pick(o PickOptions) Picker
	Prompt(o PromptOptions)
	Confirm(o ConfirmOptions)
	PopupMenu(x, y int, items []MenuItem)
	ShowContextMenu(ctx ContextInfo, x, y int)
	Toast(level ToastLevel, text string)
	ToastHere(level ToastLevel, text string)
	ToastWithAction(level ToastLevel, text string, action ToastAction)
	Busy(label string) (done func())
	HoldDiskChecks() (release func())
}

type VaultEnv interface {
	Vault() *vault.Vault
	VaultRoot() string
	CodeProject() bool
	SharedRepository() bool
	VaultFiles() ports.VaultFiles
	Files() []string
	FilesAsync(done func(files []string))
	ListDir(dir string) ([]FileEntry, error)
	DirLister() func(dir string) ([]FileEntry, error)
	CreateFile(path string) error
	CreateNote(path string, data []byte) error
	CheckDerivedWrite(path string) error
	RewriteNote(path string, change func(old []byte) []byte) error
	CreateFolder(path string) error
	RenamePath(oldPath, newPath string) (updatedLinks int, err error)
	DeletePath(path string) error
	RelPath(path string) string
	RecentFiles() []string
	RecentFolders() []string
}

type SettingsEnv interface {
	RecordSetupGuide(state string)
	Memory() Options
	Remember(key string, value any)
	Settings() settings.Settings
	UpdateSettings(change func(s *settings.Settings)) error
	Options() Options
	OptionsOf(plugin string) Options
	DeclaredOptions() []PluginOptions
	PluginStatuses() []PluginStatus
	SetOption(key string, value any) error
	Config() ports.ConfigStore
	StateDir() string
	SettingsPath() string
}

type AppearanceEnv interface {
	Theme() *theme.Theme
	Themes() *theme.Registry
	SetTheme(id string, persist bool) error
	PreviewTheme(t *theme.Theme)
	Style(role theme.Role) draw.Style
	ColorDepth() (depth draw.Depth, monochrome bool)
	Graphics() GraphicsCaps
	Icons() icons.Set
	EnhancedKeyboard() bool
}

type SystemEnv interface {
	FS() ports.FS
	Opener() ports.Opener
	Printer() ports.Printer
	Updates() ports.Updates
	Executable() string
	Getenv(key string) string
	Shared(key string, create func() any) any
	Version() string
	CopyText(text string)
	ClipboardText() string
	ScreenText() string
	ScreenSnapshot() voice.ScreenSnapshot
	Logf(format string, args ...any)
}

type Environment interface {
	VaultEnv
	SettingsEnv
	AppearanceEnv
	SystemEnv
}

type Scheduler interface {
	Go(work func() any, done func(result any))
	Post(fn func())
	After(d time.Duration, fn func()) (cancel func())
	Debounce(d time.Duration, fn func()) (trigger func())
	Throttle(d time.Duration, fn func()) (trigger func())
	Command(cmd tea.Cmd, done func(msg tea.Msg))
}

func Async[T any](h Scheduler, work func() (T, error), done func(T, error)) {
	type outcome struct {
		value T
		err   error
	}
	h.Go(func() any {
		v, err := work()
		return outcome{v, err}
	}, func(result any) {
		o := result.(outcome)
		done(o.value, o.err)
	})
}

type FileEntry struct {
	Name  string
	Path  string
	IsDir bool
}

type Document interface {
	ID() int
	Path() string
	Name() string
	Untitled() bool
	Modified() bool
	Buffer() *buffer.Buffer
	Markdown() *markdown.Cache
	Apply(edits []buffer.Edit) error
	ReplaceLines(first, last int, lines []string) error
}

type KeyEvent struct {
	Key   string
	Text  string
	Press tea.KeyPressMsg
}

type MouseEvent = draw.MouseEvent

type Component interface {
	Draw(c draw.Canvas, focused bool)
	HandleKey(e KeyEvent) bool
	HandleMouse(e MouseEvent) bool
}

type Paster interface {
	HandlePaste(text string) bool
}

type KeyMenu interface {
	KeyMenu() (x, y int, items []MenuItem)
}

type Copier interface {
	CopyText(cut bool) (text string, ok bool)
}

type FocusAware interface {
	FocusChanged(focused bool)
}

type Closer interface {
	Close()
}

type FullScreen interface {
	FullScreen() bool
}

type Canceller interface {
	Cancel()
}
