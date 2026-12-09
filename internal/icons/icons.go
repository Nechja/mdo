package icons

import (
	"path/filepath"
	"strings"

	"mdoffice/internal/core/layout"
)

type Name int

const (
	App Name = iota
	File
	Markdown
	Folder
	FolderOpen
	ChevronRight
	ChevronDown
	Dirty
	Close
	Check
	Radio
	Search
	Warning
	Error
	Info
	Success
	Submenu
	Ellipsis
	Write
	Sheet
	Deck
	Pixels
	Link
	Tag
	Outline
	Settings
	Palette
	Clock
	Spinner
	ScrollLeft
	ScrollRight
	ScrollUp
	ScrollDown
	Bullet
	Image
	Code
	Data
	Text
	Splitter
	Keyboard
	Plugin
	Explorer
	BorderHorizontal
	BorderVertical
	CornerTopLeft
	CornerTopRight
	CornerBottomLeft
	CornerBottomRight
	JunctionTop
	ScrollThumb
	Stripe
	Block
	Overline
	MiddleDot
	VisibleTab
	Times
	Dash
	ArrowUp
	ArrowDown
	ArrowLeft
	ArrowRight
	More
	GitBranch
	Diagram
	ToolPencil
	ToolEraser
	ToolLine
	ToolRectangle
	ToolEllipse
	ToolFill
	ToolPicker
	ToolSelect
	ToolPan
	UpperHalf
	LowerHalf
	Separator
	Anchor
	PenDown
	nameCount
)

const (
	KindNerd    = "nerd"
	KindUnicode = "unicode"
	KindASCII   = "ascii"
)

type Set struct {
	kind   string
	glyphs [nameCount]string
}

var unicodeGlyphs = [nameCount]string{
	App: "◆", File: "▫", Markdown: "▪", Folder: "▸", FolderOpen: "▾",
	ChevronRight: "›", ChevronDown: "⌄", Dirty: "●", Close: "×", Check: "✓", Radio: "•",
	Search: "⌕", Warning: "▲", Error: "✖", Info: "ℹ", Success: "✓", Submenu: "›", Ellipsis: "…",
	Write: "¶", Sheet: "▦", Deck: "▭", Pixels: "▚", Link: "↗", Tag: "#", Outline: "≡",
	Settings: "⚙", Palette: "◐", Clock: "◷", Spinner: "◌", ScrollLeft: "‹", ScrollRight: "›", ScrollUp: "▲", ScrollDown: "▼",
	Bullet: "•", Image: "▣", Code: "λ", Data: "≣", Text: "≡", Splitter: "│", Keyboard: "⌨", Plugin: "◈", Explorer: "▤",
	BorderHorizontal: "─", BorderVertical: "│", CornerTopLeft: "╭", CornerTopRight: "╮", CornerBottomLeft: "╰", CornerBottomRight: "╯",
	JunctionTop: "┬", ScrollThumb: "▐", Stripe: "▌", Block: "█", Overline: "▔", MiddleDot: "·", VisibleTab: "→", Times: "×", Dash: "—",
	ArrowUp: "↑", ArrowDown: "↓", ArrowLeft: "←", ArrowRight: "→", More: "»",
	GitBranch: "⎇", Diagram: "◇",
	ToolPencil: "✎", ToolEraser: "⌫", ToolLine: "╱", ToolRectangle: "▭", ToolEllipse: "○", ToolFill: "▧", ToolPicker: "⌖", ToolSelect: "⬚", ToolPan: "✥",
	UpperHalf: "▀", LowerHalf: "▄", Separator: "·", Anchor: "●", PenDown: "▼",
}

var asciiGlyphs = [nameCount]string{
	App: "*", File: "-", Markdown: "#", Folder: "+", FolderOpen: "-",
	ChevronRight: ">", ChevronDown: "v", Dirty: "*", Close: "x", Check: "x", Radio: "o",
	Search: "?", Warning: "!", Error: "X", Info: "i", Success: "+", Submenu: ">", Ellipsis: "~",
	Write: "W", Sheet: "M", Deck: "D", Pixels: "P", Link: "@", Tag: "#", Outline: "=",
	Settings: "%", Palette: "&", Clock: "o", Spinner: "~", ScrollLeft: "<", ScrollRight: ">", ScrollUp: "^", ScrollDown: "v",
	Bullet: "*", Image: "I", Code: "$", Data: "=", Text: "=", Splitter: "|", Keyboard: "K", Plugin: "+", Explorer: "=",
	BorderHorizontal: "-", BorderVertical: "|", CornerTopLeft: "+", CornerTopRight: "+", CornerBottomLeft: "+", CornerBottomRight: "+",
	JunctionTop: "+", ScrollThumb: "#", Stripe: "|", Block: "#", Overline: "-", MiddleDot: ".", VisibleTab: ">", Times: "x", Dash: "-",
	ArrowUp: "Up", ArrowDown: "Down", ArrowLeft: "Left", ArrowRight: "Right", More: ">>",
	GitBranch: "Y", Diagram: "<>",
	ToolPencil: "*", ToolEraser: "x", ToolLine: "/", ToolRectangle: "#", ToolEllipse: "o", ToolFill: "%", ToolPicker: "?", ToolSelect: ":", ToolPan: "+",
	UpperHalf: "upper", LowerHalf: "lower", Separator: "-", Anchor: "#", PenDown: "v",
}

var nerdGlyphs = [nameCount]string{
	App: "", File: "", Markdown: "", Folder: "", FolderOpen: "",
	ChevronRight: "", ChevronDown: "", Dirty: "", Close: "", Check: "", Radio: "",
	Search: "", Warning: "", Error: "", Info: "", Success: "", Submenu: "", Ellipsis: "…",
	Write: "", Sheet: "", Deck: "", Pixels: "", Link: "", Tag: "", Outline: "",
	Settings: "", Palette: "", Clock: "", Spinner: "", ScrollLeft: "", ScrollRight: "", ScrollUp: "", ScrollDown: "",
	Bullet: "", Image: "", Code: "", Data: "", Text: "", Splitter: "│", Keyboard: "", Plugin: "", Explorer: "",
	BorderHorizontal: "─", BorderVertical: "│", CornerTopLeft: "╭", CornerTopRight: "╮", CornerBottomLeft: "╰", CornerBottomRight: "╯",
	JunctionTop: "┬", ScrollThumb: "▐", Stripe: "▌", Block: "█", Overline: "▔", MiddleDot: "·", VisibleTab: "→", Times: "×", Dash: "—",
	ArrowUp: "↑", ArrowDown: "↓", ArrowLeft: "←", ArrowRight: "→", More: "»",
	GitBranch: "", Diagram: "",
	ToolPencil: "\uf040", ToolEraser: "\uf12d", ToolLine: "\uf068", ToolRectangle: "\uf096", ToolEllipse: "\uf10c", ToolFill: "\uf043", ToolPicker: "\uf1fb", ToolSelect: "\uf247", ToolPan: "\uf256",
	UpperHalf: "▀", LowerHalf: "▄", Separator: "·", Anchor: "●", PenDown: "▼",
}

func New(kind string) Set {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case KindNerd:
		return Set{kind: KindNerd, glyphs: nerdGlyphs}
	case KindASCII:
		return Set{kind: KindASCII, glyphs: asciiGlyphs}
	}
	return Set{kind: KindUnicode, glyphs: unicodeGlyphs}
}

func Resolve(setting string, getenv func(string) string) Set {
	if env := strings.TrimSpace(getenv("MDO_ICONS")); env != "" {
		return New(env)
	}
	return New(setting)
}

func (s Set) Kind() string { return s.kind }

func (s Set) Glyph(n Name) string {
	if n < 0 || n >= nameCount {
		return ""
	}
	return s.glyphs[n]
}

var asciiLabels = strings.NewReplacer(
	"…", "...", "—", "-", "–", "-", "×", "x", "·", ".", "•", "*",
	"→", "->", "←", "<-", "↑", "^", "↓", "v", "↔", "<->",
	"“", "\"", "”", "\"", "‘", "'", "’", "'",
)

func (s Set) Label(text string) string {
	if s.kind != KindASCII {
		return text
	}
	return asciiLabels.Replace(text)
}

func (s Set) Width(n Name) int { return layout.TextWidth(s.Glyph(n)) }

func (s Set) Padded(n Name) string { return s.Glyph(n) + " " }

func (s Set) ForFile(path string) Name {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".mdx":
		return Markdown
	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".bmp":
		return Image
	case ".go", ".py", ".js", ".ts", ".rs", ".c", ".h", ".cpp", ".java", ".sh", ".rb", ".lua", ".html", ".css":
		return Code
	case ".json", ".toml", ".yaml", ".yml", ".csv", ".xml", ".ini":
		return Data
	case ".txt", ".log", "":
		return Text
	}
	return File
}

func (s Set) SpinnerFrame(tick int) string {
	frames := spinnerFrames[s.kind]
	if tick < 0 {
		tick = -tick
	}
	return frames[tick%len(frames)]
}

var spinnerFrames = map[string][]string{
	KindUnicode: {"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	KindNerd:    {"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"},
	KindASCII:   {"|", "/", "-", "\\"},
}
