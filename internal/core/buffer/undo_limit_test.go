package buffer

import (
	"strings"
	"testing"
)

func TestUndoHistoryDropsTheOldestStepsPastItsByteLimit(t *testing.T) {
	saved := undoLimit
	undoLimit = 10 << 10
	defer func() { undoLimit = saved }()
	b := New(Options{})
	chunk := strings.Repeat("x", 1<<10)
	for i := 0; i < 40; i++ {
		b.BreakUndo()
		b.InsertText(chunk + "\n")
	}
	if b.undoBytes > undoLimit || len(b.undo) >= 40 || len(b.undo) == 0 {
		t.Fatalf("history holds %d steps, %d bytes", len(b.undo), b.undoBytes)
	}
	steps := 0
	for b.Undo() {
		steps++
	}
	if steps != len(b.redo) || b.LineCount() < 2 {
		t.Fatalf("undid %d steps, %d lines left", steps, b.LineCount())
	}
	for b.Redo() {
	}
	if b.LineCount() != 41 {
		t.Fatalf("redo restored %d lines", b.LineCount())
	}
}

func TestASnapshotKeepsItsTextWhileTheBufferChanges(t *testing.T) {
	b := NewFromBytes([]byte(byteOrderMark+"one\r\ntwo\r\n"), Options{})
	snap := b.Snapshot()
	want := string(b.Bytes())
	b.InsertText("changed ")
	b.SelectAll()
	b.InsertText("gone")
	if got := string(snap.Bytes()); got != want {
		t.Fatalf("snapshot = %q, want %q", got, want)
	}
}

func TestUndoingPastTheTrimmedHistoryStaysModified(t *testing.T) {
	saved := undoLimit
	undoLimit = 10 << 10
	defer func() { undoLimit = saved }()
	b := NewFromBytes([]byte("start\n"), Options{})
	chunk := strings.Repeat("x", 1<<10)
	for i := 0; i < 40; i++ {
		b.BreakUndo()
		b.InsertText(chunk + "\n")
	}
	for b.Undo() {
	}
	if string(b.Bytes()) == "start\n" {
		t.Fatal("precondition: the trimmed steps should be out of reach")
	}
	if !b.Modified() {
		t.Fatal("a buffer that differs from the file reads as saved")
	}
	b.MarkSaved()
	b.InsertText("y")
	b.Undo()
	if b.Modified() {
		t.Fatal("undoing back to the saved text after trimming reads as modified")
	}
}
