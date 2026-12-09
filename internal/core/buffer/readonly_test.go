package buffer

import (
	"errors"
	"testing"
)

func TestAReadOnlyBufferRefusesEveryEdit(t *testing.T) {
	b := NewFromBytes([]byte("one\ntwo\n"), Options{})
	b.Type("x")
	b.SetReadOnly(true)
	attempts := []func(){
		func() { b.Type("y") },
		func() { b.Backspace() },
		func() { b.DeleteLines() },
		func() { b.Newline() },
		func() { b.InsertText("paste") },
		func() { b.Undo() },
		func() { b.MoveLinesDown() },
		func() { b.SetLineEnding(CRLF) },
		func() {
			if err := b.ApplyEdits([]Edit{{Range{Pos{0, 0}, Pos{0, 1}}, "z"}}); !errors.Is(err, ErrReadOnly) {
				t.Errorf("ApplyEdits error %v", err)
			}
		},
	}
	for i, try := range attempts {
		before := b.Refused()
		try()
		if b.Refused() != before+1 {
			t.Errorf("attempt %d was not counted as refused", i)
		}
	}
	if got := b.Text(); got != "xone\ntwo\n" {
		t.Fatalf("a read-only buffer changed: %q", got)
	}
	b.MoveTo(Pos{1, 1}, false)
	if b.Cursor() != (Pos{1, 1}) {
		t.Fatal("moving the cursor was refused")
	}
	b.SetReadOnly(false)
	b.Undo()
	if got := b.Text(); got != "one\ntwo\n" {
		t.Fatalf("undo after leaving read-only: %q", got)
	}
}
