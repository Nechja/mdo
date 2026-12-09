package widget

import (
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func newFrame(w, h int) *draw.Frame {
	return draw.NewFrame(w, h, theme.Builtins()[0], icons.New("ascii"))
}

func key(name string) plugin.KeyEvent { return plugin.KeyEvent{Key: name} }

func typed(text string) plugin.KeyEvent { return plugin.KeyEvent{Key: text, Text: text} }

func zonesOf(f *draw.Frame) *draw.Zones {
	var zones draw.Zones
	f.CommitZones(&zones)
	return &zones
}

func press(z *draw.Zones, x, y, clicks int) bool {
	return z.Dispatch(draw.MouseEvent{X: x, Y: y, Action: draw.MousePress, Button: draw.ButtonLeft, Clicks: clicks})
}

func hover(z *draw.Zones, x, y int) bool {
	return z.Dispatch(draw.MouseEvent{X: x, Y: y, Action: draw.MouseHover})
}

func rowOf(t *testing.T, f *draw.Frame, needle string) (x, y int) {
	t.Helper()
	for y, line := range strings.Split(f.PlainText(), "\n") {
		if i := strings.Index(line, needle); i >= 0 {
			return draw.TextWidth(line[:i]), y
		}
	}
	t.Fatalf("%q not rendered in:\n%s", needle, f.PlainText())
	return 0, 0
}

func TestWrapTextBreaksCJKBetweenWideCharactersWithinWidth(t *testing.T) {
	lines := WrapText("日本語のテキスト abc", 7)
	want := []string{"日本語", "のテキ", "スト", "abc"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q want %q", lines, want)
	}
}

func TestWrapTextWordsLongWordsAndParagraphs(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  string
	}{
		{"the quick brown fox", 10, "the quick|brown fox"},
		{"supercalifragilistic", 8, "supercal|ifragili|stic"},
		{"a\n\nb  c", 10, "a||b  c"},
		{"trailing   ", 20, "trailing"},
		{"go abcdefghij", 5, "go|abcde|fghij"},
		{"", 5, ""},
		{"éééé", 2, "éé|éé"},
	}
	for _, tc := range cases {
		if got := strings.Join(WrapText(tc.in, tc.width), "|"); got != tc.want {
			t.Errorf("WrapText(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
	}
	for _, width := range []int{-3, 0, 1, 2, 3} {
		for _, line := range WrapText("日本 mixed 👨‍👩‍👧 text", width) {
			if w := draw.TextWidth(line); w > max(2, width) {
				t.Errorf("width %d: line %q is %d cells", width, line, w)
			}
		}
	}
}

func TestNothingPanicsOnTinyCanvases(t *testing.T) {
	entries := []MenuEntry{
		{Title: "One", Enabled: true, Checkable: true, Checked: true, Shortcut: "ctrl+1"},
		{Separator: true},
		{Title: "More", Enabled: true, Submenu: func() []MenuEntry { return []MenuEntry{{Title: "日本語", Enabled: true}} }},
	}
	items := []plugin.PickItem{{Label: "日本語 item", Detail: "detail", Hint: "hint", Section: "S", HasIcon: true, Icon: icons.File}}
	for _, w := range []int{0, 1, 2, 3, 4, 7, 80} {
		for _, h := range []int{0, 1, 2, 3, 4, 24} {
			f := newFrame(w, h)
			c := f.Canvas()
			input := NewInput()
			input.Prefix = "? "
			input.SetValue("日本語 wide text that scrolls")
			input.Draw(c, true)
			picker := NewPicker(plugin.PickOptions{Items: items, Preview: func(plugin.PickItem) []string { return []string{"日本語"} }}, nil)
			picker.SetBusy(true)
			picker.Measure(w, h)
			picker.Draw(c, true)
			prompt := NewPrompt(plugin.PromptOptions{Label: "A label 日本語 that wraps", Initial: "x"}, nil)
			prompt.Measure(w, h)
			prompt.Draw(c, true)
			confirm := NewConfirm(plugin.ConfirmOptions{Message: "Message 日本語 that wraps over lines"}, nil)
			confirm.Measure(w, h)
			confirm.Draw(c, true)
			menu := NewMenu(entries, nil)
			menu.HandleKey(key("end"))
			menu.HandleKey(key("right"))
			menu.Measure(w, h)
			menu.DrawAt(c, w-1, h-1)
			bar := NewMenuBar()
			bar.SetMenus([]string{"File", "Edit"}, func(string) []MenuEntry { return entries })
			bar.Open(1)
			bar.DrawTitles(c, 0)
			bar.DrawDropdown(c)
			toasts := NewToasts()
			toasts.Push(plugin.ToastWarn, "A long toast 日本語 message that wraps and wraps and wraps", testEpoch)
			toasts.Draw(c, testEpoch, false, draw.Rect{})
			completion := NewCompletionList()
			completion.SetItems([]plugin.CompletionItem{{Label: "日本語", Detail: "d", HasIcon: true, Icon: icons.Link}})
			completion.Measure(w, h)
			completion.Draw(c)
			hoverInfo := plugin.Hover{Title: "Title", Lines: []string{"some 日本語 lines", "more"}}
			MeasureTooltip(hoverInfo, w, h)
			DrawTooltip(c, hoverInfo)
			zones := zonesOf(f)
			for y := range h {
				for x := range w {
					hover(zones, x, y)
					zones.Dispatch(draw.MouseEvent{X: x, Y: y, Action: draw.MouseWheel, WheelY: 1})
				}
			}
		}
	}
}
