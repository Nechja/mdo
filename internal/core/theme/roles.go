package theme

import (
	"sort"
	"strings"
)

type Role int

const (
	AppBG Role = iota
	EditorBG
	Text
	TextMuted
	LineNumber
	LineNumberActive
	CurrentLine
	Selection
	Cursor
	FindMatch
	FindMatchActive
	MatchingBracket
	IndentGuide
	Whitespace
	ScrollbarTrack
	ScrollbarThumb
	Border
	BorderFocused
	MenuBar
	MenuItem
	MenuItemSelected
	MenuItemDisabled
	MenuShortcut
	TabBar
	TabActive
	TabInactive
	TabModified
	TabHover
	Sidebar
	SidebarItem
	SidebarItemSelected
	SidebarDirectory
	StatusBar
	StatusMode
	StatusAccent
	StatusMuted
	Dialog
	DialogBorder
	DialogTitle
	DialogShadow
	Dim
	Input
	InputPlaceholder
	PickerItem
	PickerItemSelected
	PickerMatch
	Button
	ButtonFocused
	ButtonDanger
	Tooltip
	ToastInfo
	ToastSuccess
	ToastWarn
	ToastError
	LinkHover

	MDHeading1
	MDHeading2
	MDHeading3
	MDHeading4
	MDHeading5
	MDHeading6
	MDHeadingMarker
	MDBold
	MDItalic
	MDBoldItalic
	MDStrikethrough
	MDHighlight
	MDInlineCode
	MDCodeBlock
	MDCodeFence
	MDCodeInfo
	MDBlockquoteMarker
	MDBlockquote
	MDCallout
	MDListMarker
	MDOrderedMarker
	MDTaskUnchecked
	MDTaskChecked
	MDTaskCheckedText
	MDLinkText
	MDLinkURL
	MDWikilink
	MDWikilinkBroken
	MDEmbed
	MDTag
	MDFootnote
	MDTablePipe
	MDTableHeader
	MDTableDelimiter
	MDHorizontalRule
	MDHTML
	MDFrontMatterKey
	MDFrontMatterValue
	MDFrontMatterFence
	MDMath
	MDEscape
	MDSyntaxMarker

	CodeKeyword
	CodeString
	CodeNumber
	CodeComment
	CodeFunction
	CodeType
	CodeOperator
	CodePunctuation
	CodeVariable
	CodePlain
	CodeConstant
	CodeBuiltin
	CodeTag
	CodeAttribute
	CodeProperty
	CodeEscape
	CodeRegex
	CodeInserted
	CodeDeleted
	CodeHeading

	DiagSpelling
	DiagGrammar
	DiagInfo
	DiagWarning
	DiagError
	GutterInfo
	GutterWarning
	GutterError

	GitAdded
	GitModified
	GitDeleted
	GitUntracked
	GitConflict
	GitIgnored

	roleCount
)

var roleNames = [roleCount]string{
	AppBG:               "app",
	EditorBG:            "editor",
	Text:                "text",
	TextMuted:           "text.muted",
	LineNumber:          "line-number",
	LineNumberActive:    "line-number.active",
	CurrentLine:         "current-line",
	Selection:           "selection",
	Cursor:              "cursor",
	FindMatch:           "find.match",
	FindMatchActive:     "find.match.active",
	MatchingBracket:     "bracket.match",
	IndentGuide:         "indent-guide",
	Whitespace:          "whitespace",
	ScrollbarTrack:      "scrollbar.track",
	ScrollbarThumb:      "scrollbar.thumb",
	Border:              "border",
	BorderFocused:       "border.focused",
	MenuBar:             "menu.bar",
	MenuItem:            "menu.item",
	MenuItemSelected:    "menu.item.selected",
	MenuItemDisabled:    "menu.item.disabled",
	MenuShortcut:        "menu.shortcut",
	TabBar:              "tab.bar",
	TabActive:           "tab.active",
	TabInactive:         "tab.inactive",
	TabModified:         "tab.modified",
	TabHover:            "tab.hover",
	Sidebar:             "sidebar",
	SidebarItem:         "sidebar.item",
	SidebarItemSelected: "sidebar.item.selected",
	SidebarDirectory:    "sidebar.directory",
	StatusBar:           "status.bar",
	StatusMode:          "status.mode",
	StatusAccent:        "status.accent",
	StatusMuted:         "status.muted",
	Dialog:              "dialog",
	DialogBorder:        "dialog.border",
	DialogTitle:         "dialog.title",
	DialogShadow:        "dialog.shadow",
	Dim:                 "dim",
	Input:               "input",
	InputPlaceholder:    "input.placeholder",
	PickerItem:          "picker.item",
	PickerItemSelected:  "picker.item.selected",
	PickerMatch:         "picker.match",
	Button:              "button",
	ButtonFocused:       "button.focused",
	ButtonDanger:        "button.danger",
	Tooltip:             "tooltip",
	ToastInfo:           "toast.info",
	ToastSuccess:        "toast.success",
	ToastWarn:           "toast.warn",
	ToastError:          "toast.error",
	LinkHover:           "link.hover",

	MDHeading1:         "md.h1",
	MDHeading2:         "md.h2",
	MDHeading3:         "md.h3",
	MDHeading4:         "md.h4",
	MDHeading5:         "md.h5",
	MDHeading6:         "md.h6",
	MDHeadingMarker:    "md.heading-marker",
	MDBold:             "md.bold",
	MDItalic:           "md.italic",
	MDBoldItalic:       "md.bold-italic",
	MDStrikethrough:    "md.strikethrough",
	MDHighlight:        "md.highlight",
	MDInlineCode:       "md.code",
	MDCodeBlock:        "md.code-block",
	MDCodeFence:        "md.code-fence",
	MDCodeInfo:         "md.code-info",
	MDBlockquoteMarker: "md.quote-marker",
	MDBlockquote:       "md.quote",
	MDCallout:          "md.callout",
	MDListMarker:       "md.list-marker",
	MDOrderedMarker:    "md.ordered-marker",
	MDTaskUnchecked:    "md.task",
	MDTaskChecked:      "md.task.checked",
	MDTaskCheckedText:  "md.task.checked-text",
	MDLinkText:         "md.link",
	MDLinkURL:          "md.link-url",
	MDWikilink:         "md.wikilink",
	MDWikilinkBroken:   "md.wikilink.broken",
	MDEmbed:            "md.embed",
	MDTag:              "md.tag",
	MDFootnote:         "md.footnote",
	MDTablePipe:        "md.table.pipe",
	MDTableHeader:      "md.table.header",
	MDTableDelimiter:   "md.table.delimiter",
	MDHorizontalRule:   "md.hr",
	MDHTML:             "md.html",
	MDFrontMatterKey:   "md.frontmatter.key",
	MDFrontMatterValue: "md.frontmatter.value",
	MDFrontMatterFence: "md.frontmatter.fence",
	MDMath:             "md.math",
	MDEscape:           "md.escape",
	MDSyntaxMarker:     "md.marker",

	CodeKeyword:     "code.keyword",
	CodeString:      "code.string",
	CodeNumber:      "code.number",
	CodeComment:     "code.comment",
	CodeFunction:    "code.function",
	CodeType:        "code.type",
	CodeOperator:    "code.operator",
	CodePunctuation: "code.punctuation",
	CodeVariable:    "code.variable",
	CodePlain:       "code.plain",
	CodeConstant:    "code.constant",
	CodeBuiltin:     "code.builtin",
	CodeTag:         "code.tag",
	CodeAttribute:   "code.attribute",
	CodeProperty:    "code.property",
	CodeEscape:      "code.escape",
	CodeRegex:       "code.regex",
	CodeInserted:    "code.inserted",
	CodeDeleted:     "code.deleted",
	CodeHeading:     "code.heading",

	DiagSpelling:  "diag.spelling",
	DiagGrammar:   "diag.grammar",
	DiagInfo:      "diag.info",
	DiagWarning:   "diag.warning",
	DiagError:     "diag.error",
	GutterInfo:    "gutter.info",
	GutterWarning: "gutter.warning",
	GutterError:   "gutter.error",
	GitAdded:      "git.added",
	GitModified:   "git.modified",
	GitDeleted:    "git.deleted",
	GitUntracked:  "git.untracked",
	GitConflict:   "git.conflict",
	GitIgnored:    "git.ignored",
}

var rolesByName = func() map[string]Role {
	m := make(map[string]Role, roleCount)
	for r, n := range roleNames {
		m[n] = Role(r)
	}
	return m
}()

func (r Role) String() string {
	if r < 0 || r >= roleCount {
		return "role(?)"
	}
	return roleNames[r]
}

func Roles() []Role {
	out := make([]Role, roleCount)
	for i := range out {
		out[i] = Role(i)
	}
	return out
}

func RoleNames() []string {
	out := make([]string, roleCount)
	copy(out, roleNames[:])
	return out
}

func RoleByName(name string) (Role, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.NewReplacer("_", "-", " ", "-").Replace(n)
	r, ok := rolesByName[n]
	return r, ok
}

func HeadingRole(level int) Role {
	return MDHeading1 + Role(min(6, max(1, level))-1)
}

func suggestRole(name string) string {
	n := strings.ToLower(name)
	type cand struct {
		name string
		d    int
	}
	cs := make([]cand, 0, roleCount)
	for _, rn := range roleNames {
		cs = append(cs, cand{rn, editDistance(n, rn)})
	}
	sort.SliceStable(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
	if cs[0].d <= max(2, len(n)/3) {
		return cs[0].name
	}
	return ""
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}
