package editor

import "testing"

func TestUJTripleClickThenTypingKeepsTheBlankLineAfterTheParagraph(t *testing.T) {
	r := newRig(t, "first para\n\nsecond para\n\nthird", 40, 8, plain)
	r.press(2, 2, 3)
	r.e.InsertText("replaced")
	if got := r.buf.Text(); got != "first para\n\nreplaced\n\nthird" {
		t.Fatalf("got %q", got)
	}
}
