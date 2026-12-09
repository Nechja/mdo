package testplugin

import (
	"fmt"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type loggedEvent struct {
	text  string
	count int
}

type eventLog struct {
	entries    []loggedEvent
	changes    int
	lastChange string
}

func (l *eventLog) add(format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if n := len(l.entries); n > 0 && l.entries[n-1].text == text {
		l.entries[n-1].count++
		return
	}
	l.entries = append(l.entries, loggedEvent{text: text, count: 1})
}

func (l *eventLog) addChange(format string, args ...any) {
	l.changes++
	l.lastChange = fmt.Sprintf(format, args...)
}

func (l *eventLog) clear() { *l = eventLog{} }

func (l *eventLog) changeSummary() string {
	if l.changes == 0 {
		return "no changes yet"
	}
	return fmt.Sprintf("%d changes, last: %s", l.changes, l.lastChange)
}

func (e loggedEvent) String() string {
	if e.count > 1 {
		return fmt.Sprintf("%s ×%d", e.text, e.count)
	}
	return e.text
}

func (l *eventLog) Draw(c draw.Canvas, focused bool) {
	text := c.StyleOn(theme.Text, theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	c.TextTruncated(1, 0, c.Width()-2, l.changeSummary(), muted)
	first := max(0, len(l.entries)-(c.Height()-1))
	for y, entry := range l.entries[first:] {
		c.TextTruncated(1, y+1, c.Width()-2, entry.String(), text)
	}
}

func (l *eventLog) HandleKey(e plugin.KeyEvent) bool {
	if e.Text == "c" {
		l.clear()
		return true
	}
	return false
}

func (l *eventLog) HandleMouse(plugin.MouseEvent) bool { return false }
