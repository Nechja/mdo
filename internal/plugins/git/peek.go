package git

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const peekMaxLines = 12

type peek struct {
	p       *Plugin
	doc     plugin.Document
	ds      *docState
	hunk    gitstate.Hunk
	index   int
	count   int
	lines   []string
	top     int
	buttons *widget.Buttons
	handle  plugin.OverlayHandle
}

const (
	peekRevert = iota
	peekStage
	peekDiff
	peekClose
)

func (p *Plugin) peekAt(d plugin.Document, line int) {
	ds, h, ok := p.hunkFor(d, line)
	if !ok {
		return
	}
	hunks := ds.hunks
	index, _ := gitstate.HunkAt(hunks, line)
	k := &peek{p: p, doc: d, ds: ds, hunk: h, index: index, count: len(hunks)}
	k.lines, _ = plainLines(gitstate.OriginalLines(ds.baseLines, h))
	k.buttons = &widget.Buttons{
		Items:   []plugin.Button{{Label: "Revert Change", Danger: true}, {Label: "Stage Change"}, {Label: "Open Diff"}, {Label: "Close", Default: true}},
		OnPress: k.press,
	}
	k.buttons.SetFocused(peekClose)
	width, _ := p.h.ScreenSize()
	k.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: k, Title: k.title(), Anchor: plugin.AnchorCursor, DismissOutside: true,
		Measure: func(maxW, maxH int) (int, int) {
			w := max(k.buttons.Width()+4, 40)
			for _, l := range k.lines {
				w = max(w, draw.TextWidth(expandTabs(l))+6)
			}
			w = min(w, maxW, max(40, width-4))
			return w, min(maxH, min(len(k.lines), peekMaxLines)+4)
		},
	})
}

func (k *peek) title() string {
	what := "Modified"
	switch {
	case k.hunk.Added():
		what = "Added " + plural(k.hunk.NewCount, "line")
	case k.hunk.Deleted():
		what = "Deleted " + plural(k.hunk.OldCount, "line")
	default:
		what = "Changed " + plural(k.hunk.NewCount, "line") + " (was " + itoa(k.hunk.OldCount) + ")"
	}
	return "Change " + itoa(k.index+1) + " of " + itoa(k.count) + " · " + what
}

func (k *peek) press(i int) {
	k.handle.Close()
	switch i {
	case peekRevert:
		k.p.revertAt(k.doc, k.anchorLine())
	case peekStage:
		k.p.stageAt(k.doc, k.anchorLine())
	case peekDiff:
		k.p.openDiffFor(k.ds, false, k.hunk.NewStart)
	}
}

func (k *peek) anchorLine() int { return min(k.hunk.NewStart, k.doc.Buffer().LineCount()-1) }

func (k *peek) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "r":
		k.press(peekRevert)
	case "s":
		k.press(peekStage)
	case "d":
		k.press(peekDiff)
	case "up":
		k.top = max(0, k.top-1)
	case "down":
		k.top = min(max(0, len(k.lines)-peekMaxLines), k.top+1)
	case "alt+f5", "n":
		k.step(true)
	case "alt+shift+f5", "p":
		k.step(false)
	default:
		return k.buttons.HandleKey(e)
	}
	return true
}

func (k *peek) step(forward bool) {
	k.handle.Close()
	line := k.hunk.NewStart
	if forward {
		line += max(k.hunk.NewCount, 1) - 1
	}
	i, ok := gitstate.NextHunk(k.ds.hunks, line, forward)
	if !ok {
		return
	}
	target := min(k.ds.hunks[i].NewStart, k.doc.Buffer().LineCount()-1)
	k.p.h.RevealPosition(k.doc, buffer.Pos{Line: target})
	k.p.peekAt(k.doc, target)
}

func (k *peek) HandleMouse(plugin.MouseEvent) bool { return false }

func (k *peek) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	surface := c.Style(theme.Dialog)
	c.Clear(surface)
	deleted := c.StyleOn(theme.CodeDeleted, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	rows := max(0, h-2)
	if len(k.lines) == 0 {
		c.TextTruncated(1, 0, w-2, "Only new lines here: nothing was removed.", muted)
	}
	for y := 0; y < rows && k.top+y < len(k.lines); y++ {
		c.Text(1, y, "-", deleted)
		c.TextTruncated(3, y, w-4, expandTabs(k.lines[k.top+y]), deleted)
	}
	if extra := len(k.lines) - k.top - rows; extra > 0 && rows > 0 {
		c.TextTruncated(1, rows-1, w-2, "… "+plural(extra, "more line"), muted)
	}
	k.buttons.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused)
}

func expandTabs(s string) string { return strings.ReplaceAll(s, "\t", "    ") }
