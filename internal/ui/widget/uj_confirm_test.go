package widget

import (
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJConfirmWidensRatherThanWrapOneWord(t *testing.T) {
	message := "Daily notes in Daily/ (DD-MM-YYYY), templates in Templates/"
	c := NewConfirm(plugin.ConfirmOptions{Message: message}, nil)
	if w, h := c.Measure(140, 40); w < len(message)+2 || h != 3 {
		t.Fatalf("a message a little over the usual width wraps: %dx%d", w, h)
	}
	if w, h := c.Measure(50, 40); w != 50 || h != 4 {
		t.Fatalf("a narrow terminal still wraps: %dx%d", w, h)
	}
}

func TestUJConfirmKeepsLongMessagesReadable(t *testing.T) {
	message := "This is a long confirmation message that goes on for a while, and it keeps going on well past the width of a single line, so it needs to wrap over several lines anyway whatever the width is."
	c := NewConfirm(plugin.ConfirmOptions{Message: message}, nil)
	if w, _ := c.Measure(200, 40); w > confirmWideText+2 {
		t.Fatalf("confirm grew to %d columns", w)
	}
}
