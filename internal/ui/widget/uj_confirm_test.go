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

func TestUJConfirmWidthIsTheNarrowestWithTheFewestLines(t *testing.T) {
	messages := []string{
		"Delete notes.md?",
		"Use Daily/ (4 notes, MM-DD-YYYY)?\nNo day in these names is past the 12th, so they could also be DD-MM-YYYY.",
		"Replace the file on disk with your version? The version on disk is kept in history.",
		"This repository has 1 commit by you (Initial commit). Back up into it?",
		"Ein ziemlich langer Satz mit Umlauten: Größenänderung übernehmen und die Datei überschreiben?",
		"short words a b c d e f g h i j k l m n o p q r s t u v w x y z a b c d e f g h i j k l m n o p q r s t u v w x y z",
	}
	for _, message := range messages {
		for _, room := range []int{40, 60, 70, 100, 200} {
			got := confirmTextWidth(message, room)
			fewest := len(WrapText(message, got))
			for width := confirmNarrowText; width <= min(confirmWideText, room); width++ {
				n := len(WrapText(message, width))
				if n < fewest || n == fewest && width < got {
					t.Errorf("%q in %d columns: chose %d (%d lines) but %d gives %d lines", message, room, got, fewest, width, n)
					break
				}
			}
		}
	}
}
