package editor

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

func largeEditorDoc(lines int) string {
	var b strings.Builder
	b.Grow(lines * 72)
	for i := range lines {
		switch i % 12 {
		case 0:
			fmt.Fprintf(&b, "## Heading %d\n", i/12+1)
		case 1:
			b.WriteString("Some **bold** and *italic* text with `inline code` and [[Wiki Link]] references.\n")
		case 2:
			b.WriteString("```go\n")
		case 3:
			b.WriteString("func example(x int) int { return x * 2 }\n")
		case 4:
			b.WriteString("```\n")
		default:
			fmt.Fprintf(&b, "Paragraph line %04d with enough words to test wrapping and viewport rendering smoothly.\n", i)
		}
	}
	return b.String()
}

func BenchmarkEditorRenderLargeDoc(b *testing.B) {
	buf := buffer.NewFromBytes([]byte(largeEditorDoc(2000)), buffer.Options{})
	md := markdown.NewCache(bufferLines{buf})
	buf.OnChange(func(ch buffer.Change) { md.Invalidate(ch.FirstLine, ch.OldLastLine, ch.NewLastLine) })
	e := New(buf, md)
	cfg := DefaultConfig()
	cfg.Wrap = true
	e.SetConfig(cfg)
	th := theme.NewRegistry().GetOrDefault("")
	ic := icons.New(icons.KindUnicode)
	f := &draw.Frame{}
	bg := draw.FromTheme(th.Style(theme.EditorBG))

	b.ReportAllocs()
	for b.Loop() {
		f.Reset(120, 40, th, ic, bg)
		e.Draw(f.Canvas(), true)
	}
}

func BenchmarkEditorScrollLargeDoc(b *testing.B) {
	buf := buffer.NewFromBytes([]byte(largeEditorDoc(2000)), buffer.Options{})
	md := markdown.NewCache(bufferLines{buf})
	buf.OnChange(func(ch buffer.Change) { md.Invalidate(ch.FirstLine, ch.OldLastLine, ch.NewLastLine) })
	e := New(buf, md)
	e.SetConfig(DefaultConfig())
	th := theme.NewRegistry().GetOrDefault("")
	ic := icons.New(icons.KindUnicode)
	f := &draw.Frame{}
	bg := draw.FromTheme(th.Style(theme.EditorBG))

	b.ReportAllocs()
	step := 0
	for b.Loop() {
		if step%100 < 50 {
			e.Exec(CursorDown)
		} else {
			e.Exec(CursorUp)
		}
		step++
		f.Reset(120, 40, th, ic, bg)
		e.Draw(f.Canvas(), true)
	}
}
