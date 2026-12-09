package editor

type Action int

const (
	CursorLeft Action = iota
	CursorRight
	CursorUp
	CursorDown
	CursorWordLeft
	CursorWordRight
	CursorLineStart
	CursorLineEnd
	CursorDocStart
	CursorDocEnd
	CursorPageUp
	CursorPageDown
	SelectLeft
	SelectRight
	SelectUp
	SelectDown
	SelectWordLeft
	SelectWordRight
	SelectLineStart
	SelectLineEnd
	SelectDocStart
	SelectDocEnd
	SelectPageUp
	SelectPageDown
	SelectAll
	SelectLine
	SelectWord
	ClearSelection
	Backspace
	Delete
	DeleteWordLeft
	DeleteWordRight
	DeleteLine
	Newline
	Indent
	Outdent
	MoveLineUp
	MoveLineDown
	DuplicateLine
	Undo
	Redo
	ScrollLineUp
	ScrollLineDown
	ToggleComment
	Fold
	Unfold
	FoldAll
	UnfoldAll

	actionCount
)

var actionNames = [actionCount]string{
	CursorLeft:      "cursor-left",
	CursorRight:     "cursor-right",
	CursorUp:        "cursor-up",
	CursorDown:      "cursor-down",
	CursorWordLeft:  "cursor-word-left",
	CursorWordRight: "cursor-word-right",
	CursorLineStart: "cursor-line-start",
	CursorLineEnd:   "cursor-line-end",
	CursorDocStart:  "cursor-doc-start",
	CursorDocEnd:    "cursor-doc-end",
	CursorPageUp:    "cursor-page-up",
	CursorPageDown:  "cursor-page-down",
	SelectLeft:      "select-left",
	SelectRight:     "select-right",
	SelectUp:        "select-up",
	SelectDown:      "select-down",
	SelectWordLeft:  "select-word-left",
	SelectWordRight: "select-word-right",
	SelectLineStart: "select-line-start",
	SelectLineEnd:   "select-line-end",
	SelectDocStart:  "select-doc-start",
	SelectDocEnd:    "select-doc-end",
	SelectPageUp:    "select-page-up",
	SelectPageDown:  "select-page-down",
	SelectAll:       "select-all",
	SelectLine:      "select-line",
	SelectWord:      "select-word",
	ClearSelection:  "clear-selection",
	Backspace:       "backspace",
	Delete:          "delete",
	DeleteWordLeft:  "delete-word-left",
	DeleteWordRight: "delete-word-right",
	DeleteLine:      "delete-line",
	Newline:         "newline",
	Indent:          "indent",
	Outdent:         "outdent",
	MoveLineUp:      "move-line-up",
	MoveLineDown:    "move-line-down",
	DuplicateLine:   "duplicate-line",
	Undo:            "undo",
	Redo:            "redo",
	ScrollLineUp:    "scroll-line-up",
	ScrollLineDown:  "scroll-line-down",
	ToggleComment:   "toggle-comment",
	Fold:            "fold",
	Unfold:          "unfold",
	FoldAll:         "fold-all",
	UnfoldAll:       "unfold-all",
}

func (a Action) String() string {
	if a < 0 || a >= actionCount {
		return "unknown"
	}
	return actionNames[a]
}

func Actions() []Action {
	all := make([]Action, actionCount)
	for i := range all {
		all[i] = Action(i)
	}
	return all
}
