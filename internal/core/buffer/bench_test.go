package buffer

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func largeMarkdownBytes(lines int) []byte {
	var b strings.Builder
	b.Grow(lines * 64)
	for i := range lines {
		switch i % 10 {
		case 0:
			fmt.Fprintf(&b, "## Section %d\n", i/10+1)
		case 1:
			b.WriteString("A paragraph with **bold**, *italic*, `code`, and a [link](https://example.com).\n")
		case 2:
			b.WriteString("- [ ] Task item mentioning TODO and performance metrics\n")
		default:
			fmt.Fprintf(&b, "Line %04d: The quick brown fox jumps over the lazy dog in markdown.\n", i)
		}
	}
	return []byte(b.String())
}

func BenchmarkInsertLargeDoc(b *testing.B) {
	src := largeMarkdownBytes(5000)
	buf := NewFromBytes(src, Options{})
	buf.MoveTo(Pos{Line: 2500, Col: 10}, false)
	b.ReportAllocs()
	for b.Loop() {
		buf.InsertText("x")
		buf.Backspace()
	}
}

func BenchmarkFindAllLargeDoc(b *testing.B) {
	buf := NewFromBytes(largeMarkdownBytes(5000), Options{})
	q, err := Compile("TODO", FindOptions{})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = buf.FindAll(q)
	}
}

func BenchmarkUndoRedoLargeDoc(b *testing.B) {
	buf := NewFromBytes(largeMarkdownBytes(2000), Options{})
	buf.MoveTo(Pos{Line: 1000, Col: 0}, false)
	b.ReportAllocs()
	for b.Loop() {
		buf.BreakUndo()
		buf.InsertText("edited line content\n")
		buf.Undo()
		buf.Redo()
		buf.Undo()
	}
}

func TestMemBufferEditChurnBounded(t *testing.T) {
	saved := undoLimit
	undoLimit = 64 << 10
	defer func() { undoLimit = saved }()

	buf := NewFromBytes(largeMarkdownBytes(500), Options{})
	chunk := strings.Repeat("abcdefghij", 100) + "\n"

	// Warm up.
	for range 20 {
		buf.BreakUndo()
		buf.InsertText(chunk)
		buf.SelectAll()
		buf.InsertText("base\n")
	}

	runtime.GC()
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	for range 300 {
		buf.BreakUndo()
		buf.InsertText(chunk)
		buf.SelectAll()
		buf.InsertText("base\n")
	}

	runtime.GC()
	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	if buf.undoBytes > undoLimit {
		t.Fatalf("undoBytes = %d, exceeds undoLimit %d", buf.undoBytes, undoLimit)
	}
	// 300 iterations * 1KB = 300KB+ churn; live heap growth must stay well below 2MB.
	const maxGrowth = 2 << 20
	if after.HeapAlloc > before.HeapAlloc && after.HeapAlloc-before.HeapAlloc > maxGrowth {
		t.Fatalf("live heap grew by %d bytes after 300 edit cycles (before=%d, after=%d)",
			after.HeapAlloc-before.HeapAlloc, before.HeapAlloc, after.HeapAlloc)
	}
}
