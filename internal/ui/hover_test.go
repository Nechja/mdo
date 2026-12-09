package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

func hoverHarness(t *testing.T, width, height int) (*harness, *listeningPlugin, plugin.Document) {
	t.Helper()
	var lines []string
	for i := 1; i <= 200; i++ {
		lines = append(lines, fmt.Sprintf("line %d with a [[link]]", i))
	}
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"a.md": strings.Join(lines, "\n")}, p)
	d, err := h.m.openPath(filepath.Join(h.root, "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	h.send(tea.WindowSizeMsg{Width: width, Height: height})
	return h, p, d
}

func tallHover() plugin.Hover {
	var lines []string
	for i := 0; i < 12; i++ {
		lines = append(lines, fmt.Sprintf("detail %d", i))
	}
	return plugin.Hover{Title: "Link", Lines: lines, Range: buffer.Range{End: buffer.Pos{Col: 4}}}
}

func TestHoverIsDismissedByScrollingAndResizing(t *testing.T) {
	h, p, d := hoverHarness(t, 100, 30)
	p.host.ShowHover(d, buffer.Pos{}, tallHover())
	if h.m.hover == nil || !h.m.hover.shown {
		t.Fatal("the hover shows")
	}
	h.send(tea.MouseWheelMsg{X: 50, Y: 10, Button: tea.MouseWheelDown})
	if h.m.hover != nil {
		t.Fatal("the wheel dismisses the hover")
	}
	p.host.ShowHover(d, buffer.Pos{}, tallHover())
	h.m.activeEditor().ScrollBy(3)
	h.send(tea.FocusMsg{})
	if h.m.hover != nil {
		t.Fatal("a scrolled editor dismisses the hover")
	}
	h.m.activeEditor().SetScrollTop(0)
	p.host.ShowHover(d, buffer.Pos{}, tallHover())
	h.send(tea.WindowSizeMsg{Width: 90, Height: 30})
	if h.m.hover != nil {
		t.Fatal("a resize dismisses the hover")
	}
}

func TestHoverStaysInsideTheEditorInSmallWindows(t *testing.T) {
	for _, size := range [][3]int{{60, 16, 6}, {40, 10, 3}} {
		h, p, d := hoverHarness(t, size[0], size[1])
		p.host.ShowHover(d, buffer.Pos{Line: size[2]}, tallHover())
		if h.m.hover == nil {
			t.Fatalf("%v: the hover shows", size)
		}
		screen := strings.Split(h.screen(), "\n")
		for _, row := range screen[:2] {
			if strings.Contains(row, "detail") || strings.Contains(row, "Link") {
				t.Fatalf("%v: the hover covers the menu or tab bar:\n%s", size, h.screen())
			}
		}
		if !strings.Contains(h.screen(), "detail 0") {
			t.Fatalf("%v: the hover is not drawn:\n%s", size, h.screen())
		}
	}
}

func TestHoverIsRefusedWhileCompletionIsOpen(t *testing.T) {
	h, p, d := hoverHarness(t, 100, 30)
	h.m.completion = &completionState{}
	p.host.ShowHover(d, buffer.Pos{}, tallHover())
	if h.m.hover != nil {
		t.Fatal("no hover over an open completion list")
	}
}
