package widget

import "slices"

type NavAction uint8

const (
	NavNone NavAction = iota
	NavUp
	NavDown
	NavLeft
	NavRight
	NavPageUp
	NavPageDown
	NavHome
	NavEnd
)

type NavKeys struct {
	Up       []string
	Down     []string
	Left     []string
	Right    []string
	PageUp   []string
	PageDown []string
	Home     []string
	End      []string
}

func (n NavKeys) Action(key string) NavAction {
	switch {
	case slices.Contains(n.Up, key):
		return NavUp
	case slices.Contains(n.Down, key):
		return NavDown
	case slices.Contains(n.Left, key):
		return NavLeft
	case slices.Contains(n.Right, key):
		return NavRight
	case slices.Contains(n.PageUp, key):
		return NavPageUp
	case slices.Contains(n.PageDown, key):
		return NavPageDown
	case slices.Contains(n.Home, key):
		return NavHome
	case slices.Contains(n.End, key):
		return NavEnd
	}
	return NavNone
}

func (n NavKeys) Matches(key string) bool {
	return n.Action(key) != NavNone
}
