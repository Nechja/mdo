package plugin

import (
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

type Scope int

const (
	ScopeGlobal Scope = iota
	ScopeEditor
	ScopeView
)

const AnyView = "*"

type Command struct {
	ID        string
	Title     string
	Category  string
	Keys      []string
	Keywords  []string
	Scope     Scope
	View      string
	Hidden    bool
	Enabled   func() bool
	Reason    func() string
	Checked   func() bool
	Preferred func() bool
	Run       func()
}

const (
	MenuFile        = "File"
	MenuEdit        = "Edit"
	MenuSelection   = "Selection"
	MenuView        = "View"
	MenuInsert      = "Insert"
	MenuFormat      = "Format"
	MenuTools       = "Tools"
	MenuGo          = "Go"
	MenuPreferences = "Preferences"
	MenuHelp        = "Help"
)

var StandardMenus = []string{MenuFile, MenuEdit, MenuView, MenuInsert, MenuFormat, MenuTools, MenuGo, MenuPreferences, MenuHelp}

type MenuItem struct {
	Command   string
	Title     string
	Shortcut  string
	Separator bool
	Radio     bool
	Primary   bool
	Run       func()
	Enabled   func() bool
	Checked   func() bool
	Visible   func() bool
	Submenu   []MenuItem
	Dynamic   func() []MenuItem
}

func CommandItem(id string) MenuItem { return MenuItem{Command: id} }

func Separator() MenuItem { return MenuItem{Separator: true} }

func Submenu(title string, items ...MenuItem) MenuItem {
	return MenuItem{Title: title, Submenu: items}
}

func DynamicSubmenu(title string, items func() []MenuItem) MenuItem {
	return MenuItem{Title: title, Dynamic: items}
}

func ActionItem(title string, run func()) MenuItem { return MenuItem{Title: title, Run: run} }

type ContextTarget int

const (
	ContextEditor ContextTarget = iota
	ContextTab
	ContextSidebar
)

type ContextInfo struct {
	Target ContextTarget
	Doc    Document
	Pos    buffer.Pos
	Path   string
	IsDir  bool
	Tags   []any
}

type ContextMenuProvider func(ctx ContextInfo) []MenuItem

const (
	LayerSearchScope  = -20
	LayerMarkup       = 0
	LayerSwatch       = 5
	LayerGrammar      = 10
	LayerSpelling     = 15
	LayerError        = 20
	LayerSearch       = 60
	LayerSearchActive = 70
)

type SpanDecoration struct {
	Start, End     int
	Role           theme.Role
	Style          *draw.Style
	Priority       int
	KeepForeground bool
	Tag            any
}

type InlineText struct {
	Col  int
	Text string
	Role theme.Role
}

type Annotation struct {
	Text   string
	Role   theme.Role
	Style  *draw.Style
	Joined bool
	Tag    any
}

type GutterMark struct {
	Glyph string
	Role  theme.Role
}

type LineDecorations struct {
	Spans     []SpanDecoration
	Inline    []InlineText
	EndOfLine []Annotation
	Gutter    []GutterMark
	Blocks    []Block
}

type Block struct {
	Height int
	Rows   func(width int) int
	Draw   func(c draw.Canvas, firstRow int)
	Mouse  func(e MouseEvent, row int) bool
}

func (d *LineDecorations) Merge(o LineDecorations) {
	d.Spans = append(d.Spans, o.Spans...)
	d.Inline = append(d.Inline, o.Inline...)
	d.EndOfLine = append(d.EndOfLine, o.EndOfLine...)
	d.Gutter = append(d.Gutter, o.Gutter...)
	d.Blocks = append(d.Blocks, o.Blocks...)
}

type GraphicsCaps struct {
	Kitty, Sixel          bool
	CellWidth, CellHeight int
}

type FoldRange struct {
	Start, End int
	Folded     bool
}

type FoldProvider func(d Document) []FoldRange

type Crumb struct {
	Text    string
	Icon    icons.Name
	HasIcon bool
	Run     func()
}

type BreadcrumbProvider func(d Document, pos buffer.Pos) []Crumb

type VirtualDocument struct {
	Key          string
	Name         string
	Content      string
	LanguageHint string
}

type DocumentOptions struct {
	NoWrap       bool
	LineNumbers  bool
	IndentGuides bool
	StickyScroll bool
}

type DocumentOptionsProvider func(d Document) (DocumentOptions, bool)

type Decorator func(d Document, line int) LineDecorations

type KeyInterceptor func(d Document, e KeyEvent) bool

type TextInputObserver func(d Document, text string)

type HoverSpan struct {
	Text    string
	Role    theme.Role
	HasRole bool
	Attr    draw.Attr
}

type HoverLine []HoverSpan

type Hover struct {
	Range buffer.Range
	Title string
	Lines []string
	Rich  []HoverLine
}

type HoverProvider func(d Document, pos buffer.Pos) (Hover, bool)

type ClickEvent struct {
	Doc              Document
	Pos              buffer.Pos
	Clicks           int
	Shift, Alt, Ctrl bool
	Tags             []any
}

type ClickHandler func(e ClickEvent) bool

type DocumentEventKind int

const (
	DocumentOpened DocumentEventKind = iota
	DocumentChanged
	DocumentSaved
	DocumentClosed
	DocumentActivated
	DocumentRenamed
)

type DocumentEvent struct {
	Kind      DocumentEventKind
	Doc       Document
	Change    buffer.Change
	Autosaved bool
}

type DocumentListener func(e DocumentEvent)

type CursorListener func(d Document)

type CompletionItem struct {
	Label     string
	Detail    string
	Insert    string
	Icon      icons.Name
	HasIcon   bool
	Positions []int
	Data      any
}

type Completion struct {
	Doc    Document
	Start  buffer.Pos
	Items  func(query string) []CompletionItem
	Accept func(item CompletionItem, query string)
	Cancel func()
}

type Dock int

const (
	DockLeft Dock = iota
	DockRight
	DockBottom
)

type Panel struct {
	ID        string
	Title     string
	Icon      icons.Name
	Dock      Dock
	Order     int
	Component Component
}

type ViewSpec struct {
	ID          string
	Name        string
	Description string
	Icon        icons.Name
	NewCommand  string
	OpenCommand string
	Hidden      bool
	Available   func(d Document, line int) bool
	Detected    func(d Document) bool
	Open        func(d Document, line int) DocumentView
}

type DocumentView interface {
	Component
	DocumentChanged(change buffer.Change)
}

type PendingEditor interface {
	HasPendingEdit() bool
}

type PendingCommitter interface {
	CommitPendingEdit() bool
}

type StatusProvider interface {
	StatusSegments() []StatusSegment
}

type MenuProvider interface {
	Menu() (title string, items []MenuItem)
}

type Side int

const (
	SideLeft Side = iota
	SideRight
)

type StatusSegment struct {
	ID         string
	Side       Side
	Priority   int
	Position   int
	Shrinkable bool
	Role       theme.Role
	HasRole    bool
	Reserve    string
	Text       func() string
	Compact    func() string
	Fit        func(width int) string
	OnClick    func()
	Zen        bool
}

func (s StatusSegment) Place() int {
	if s.Position != 0 {
		return s.Position
	}
	return s.Priority
}

type Anchor int

const (
	AnchorCenter Anchor = iota
	AnchorTop
	AnchorPoint
	AnchorCursor
	AnchorEditorTopRight
	AnchorEditorBottomRight
)

type Overlay struct {
	Component      Component
	Title          string
	Width          int
	Height         int
	Anchor         Anchor
	X, Y           int
	Modal          bool
	NoDim          bool
	Borderless     bool
	KeepOnEsc      bool
	DismissOutside bool
	OnClose        func()
	Measure        func(maxWidth, maxHeight int) (width, height int)
}

type OverlayHandle interface {
	Close()
	Resize(width, height int)
	Open() bool
}

type PickItem struct {
	Label      string
	Detail     string
	Hint       string
	Section    string
	Icon       icons.Name
	HasIcon    bool
	FilterText string
	Positions  []int
	Current    bool
	Dimmed     bool
	Boost      int
	Data       any
}

type PickAction struct {
	Label   string
	Detail  string
	Icon    icons.Name
	HasIcon bool
	Key     string
	Run     func()
}

type PickKey struct {
	Key  string
	Run  func(item PickItem)
	Stay bool
}

type PickOptions struct {
	Title       string
	Placeholder string
	Query       string
	Items       []PickItem
	Actions     []PickAction
	Keys        []PickKey
	OnQuery     func(query string, p Picker)
	Bonus       func(query string, item PickItem) int
	Normalize   func(query string) string
	Unfiltered  bool
	Preview     func(item PickItem) []string
	WrapPreview bool
	OnHighlight func(item PickItem)
	OnAccept    func(item PickItem)
	OnCancel    func()
	EmptyText   string
	NoDim       bool
}

type Picker interface {
	SetItems(items []PickItem)
	SetBusy(busy bool)
	Query() string
	Close()
}

type PromptOptions struct {
	Title       string
	Label       string
	Initial     string
	Placeholder string
	Validate    func(value string) string
	Complete    func(value string) []string
	OnAccept    func(value string)
	OnCancel    func()
}

type Button struct {
	Label   string
	Danger  bool
	Default bool
}

type ConfirmOptions struct {
	Title    string
	Message  string
	Buttons  []Button
	OnChoice func(index int)
}

const ConfirmCancelled = -1

type ToastLevel int

type ToastAction struct {
	Label     string
	Run       func()
	Undoes    bool
	ClickOnly bool
}

const (
	SharedRename      = "rename-request"
	CommandRenameNote = "links.rename-note"
)

type RenameRequest struct {
	From, To string
	Done     bool
	Err      error
}

func SharedRenameRequest(h Environment) *RenameRequest {
	return h.Shared(SharedRename, func() any { return &RenameRequest{} }).(*RenameRequest)
}

const (
	ToastInfo ToastLevel = iota
	ToastSuccess
	ToastWarn
	ToastError
)

type QuitHook func(done func())

type GutterClick struct {
	Doc    Document
	Line   int
	Marks  []GutterMark
	Button draw.MouseButton
	Clicks int
}

type GutterClickHandler func(c GutterClick) bool

type TreeBadge struct {
	Letter string
	Role   theme.Role
	Folder bool
}

type TreeDecorator func() map[string]TreeBadge
