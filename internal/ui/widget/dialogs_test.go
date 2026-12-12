package widget

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func commandItems() []plugin.PickItem {
	return []plugin.PickItem{
		{Label: "Open File", Section: "File"},
		{Label: "Toggle Sidebar", Section: "View"},
		{Label: "Save File", Section: "File"},
		{Label: "Zoom", Section: "View", FilterText: "magnify zoom"},
		{Label: "About"},
	}
}

func labels(rows []Row) string {
	parts := make([]string, len(rows))
	for i, row := range rows {
		parts[i] = row.Label
		if row.Header {
			parts[i] = "[" + row.Label + "]"
		}
	}
	return strings.Join(parts, ",")
}

func typeInto(target interface {
	HandleKey(plugin.KeyEvent) bool
}, text string) {
	for _, r := range text {
		target.HandleKey(typed(string(r)))
	}
}

func TestPickerGroupsSectionsUntilFilteringThenRanksFlat(t *testing.T) {
	p := NewPicker(plugin.PickOptions{Items: commandItems()}, nil)
	if got := labels(p.List().Rows()); got != "[File],Open File,Save File,[View],Toggle Sidebar,Zoom,About" {
		t.Fatalf("sectioned rows: %s", got)
	}
	if item, _ := p.HighlightedItem(); item.Label != "Open File" {
		t.Fatalf("initial highlight %q", item.Label)
	}
	typeInto(p, "file")
	if got := labels(p.List().Rows()); got != "Open File,Save File" {
		t.Fatalf("filtered rows: %s", got)
	}
	typeInto(p, " sa")
	if got := labels(p.List().Rows()); got != "Save File" {
		t.Fatalf("two-term filter: %s", got)
	}
	for range len("file sa") {
		p.HandleKey(key("backspace"))
	}
	typeInto(p, "magn")
	rows := p.List().Rows()
	if labels(rows) != "Zoom" || len(rows[0].Positions) != 0 {
		t.Fatalf("FilterText match must not highlight the label: %s %v", labels(rows), rows[0].Positions)
	}
	p.HandleKey(key("ctrl+u"))
	typeInto(p, "sf")
	rows = p.List().Rows()
	if rows[0].Label != "Save File" || fmt.Sprint(rows[0].Positions) != "[0 5]" {
		t.Fatalf("ranking/positions: %s %v", labels(rows), rows[0].Positions)
	}
	p.HandleKey(key("ctrl+u"))
	if !strings.HasPrefix(labels(p.List().Rows()), "[File],Open File") {
		t.Fatalf("clearing the query should restore sections: %s", labels(p.List().Rows()))
	}
}

func TestPickerPrefersWholeWordsAndBoostedItems(t *testing.T) {
	items := []plugin.PickItem{
		{Label: "Deck: Duplicate Slide"},
		{Label: "Mathlines: Duplicate Sheet", Boost: 16},
		{Label: "Mathlines: Move Row Down"},
		{Label: "View: Next Theme"},
		{Label: "Theme: New Theme…"},
		{Label: "Mathlines: Import CSV/TSV as a New Document…"},
		{Label: "File: New File"},
		{Label: "Files: Expand All Folders"},
		{Label: "Links: Find Note…"},
		{Label: "projects/Budget.md"},
		{Label: "b.md"},
	}
	for query, want := range map[string]string{
		"duplicate": "Mathlines: Duplicate Sheet",
		"dup":       "Mathlines: Duplicate Sheet",
		"theme":     "View: Next Theme",
		"new":       "File: New File",
		"find":      "Links: Find Note…",
		"b.md":      "b.md",
		"csv/tsv":   "Mathlines: Import CSV/TSV as a New Document…",
	} {
		p := NewPicker(plugin.PickOptions{Items: items}, nil)
		typeInto(p, query)
		if item, _ := p.HighlightedItem(); item.Label != want {
			t.Errorf("%q ranks %s first, want %q", query, labels(p.List().Rows()), want)
		}
	}
}

func TestPickerUnfilteredKeepsOwnerOrderAndSections(t *testing.T) {
	p := NewPicker(plugin.PickOptions{Items: commandItems(), Unfiltered: true, Query: "zzz"}, nil)
	if got := labels(p.List().Rows()); got != "[File],Open File,Save File,[View],Toggle Sidebar,Zoom,About" {
		t.Fatalf("rows: %s", got)
	}
}

func TestPickerHeightStaysStableWhileFiltering(t *testing.T) {
	p := NewPicker(plugin.PickOptions{Items: commandItems()}, nil)
	if _, h := p.Measure(200, 100); h != 9 {
		t.Fatalf("initial height %d", h)
	}
	typeInto(p, "zoom")
	if w, h := p.Measure(200, 100); h != 9 || w != 72 {
		t.Fatalf("size while filtering %dx%d", w, h)
	}
	if _, h := p.Measure(200, 5); h != 5 {
		t.Fatalf("height not capped by maxH: %d", h)
	}
	many := make([]plugin.PickItem, 40)
	p.SetItems(many)
	p.HandleKey(key("ctrl+u"))
	if _, h := p.Measure(200, 100); h != 16 {
		t.Fatalf("height with many items %d, want 2+14", h)
	}
	empty := NewPicker(plugin.PickOptions{Preview: func(plugin.PickItem) []string { return nil }}, nil)
	if w, h := empty.Measure(200, 100); w != 110 || h != 3 {
		t.Fatalf("empty picker with preview %dx%d", w, h)
	}
	empty.SetItems([]plugin.PickItem{{Label: "one"}})
	if _, h := empty.Measure(200, 100); h != 16 {
		t.Fatalf("a picker with a preview keeps room to show it: height %d, want 2+14", h)
	}
}

func TestPickerOnQueryLoadsItemsAsynchronously(t *testing.T) {
	var queries []string
	var handle plugin.Picker
	var highlights []string
	p := NewPicker(plugin.PickOptions{
		Query:      "ab",
		Unfiltered: true,
		OnQuery: func(q string, picker plugin.Picker) {
			queries = append(queries, q)
			handle = picker
		},
		OnHighlight: func(item plugin.PickItem) { highlights = append(highlights, item.Label) },
	}, nil)
	if fmt.Sprint(queries) != "[ab]" || handle.Query() != "ab" {
		t.Fatalf("OnQuery at creation: %v", queries)
	}
	handle.SetItems([]plugin.PickItem{{Label: "first"}, {Label: "second"}})
	typeInto(p, "c")
	p.HandleKey(key("down"))
	handle.SetItems([]plugin.PickItem{{Label: "third"}, {Label: "fourth"}, {Label: "fifth"}})
	if fmt.Sprint(queries) != "[ab abc]" {
		t.Fatalf("queries %v", queries)
	}
	if got := fmt.Sprint(highlights); got != "[first second fourth]" {
		t.Fatalf("highlights %s", got)
	}
	f := newFrame(72, 6)
	handle.SetBusy(true)
	p.Draw(f.Canvas(), true)
	if first := strings.Split(f.PlainText(), "\n")[0]; !strings.HasPrefix(first, " ? abc") || !strings.HasSuffix(first, "Loading~") {
		t.Fatalf("input row %q", first)
	}
}

func TestPickerAcceptClosesBeforeCallbackAndEscCancels(t *testing.T) {
	var events []string
	opts := plugin.PickOptions{
		Items:    commandItems(),
		OnAccept: func(item plugin.PickItem) { events = append(events, "accept:"+item.Label) },
		OnCancel: func() { events = append(events, "cancel") },
	}
	p := NewPicker(opts, func() { events = append(events, "close") })
	p.HandleKey(key("down"))
	p.HandleKey(key("up"))
	p.HandleKey(key("up"))
	if !p.HandleKey(key("tab")) {
		t.Fatal("tab should be swallowed")
	}
	p.HandleKey(key("enter"))
	if got := strings.Join(events, ","); got != "close,accept:About" {
		t.Fatalf("accept events %s", got)
	}
	events = nil
	p = NewPicker(opts, func() { events = append(events, "close") })
	typeInto(p, "qqqq")
	p.HandleKey(key("enter"))
	if len(events) != 0 {
		t.Fatalf("enter without a match did %v", events)
	}
	f := newFrame(40, 4)
	p.Draw(f.Canvas(), true)
	if !strings.Contains(f.PlainText(), "No matches") {
		t.Fatalf("empty text missing:\n%s", f.PlainText())
	}
	p.HandleKey(key("esc"))
	p.Close()
	p.HandleKey(key("esc"))
	if got := strings.Join(events, ","); got != "close,cancel" {
		t.Fatalf("cancel events %s", got)
	}
}

func TestPickerPreviewPaneNeedsWidth(t *testing.T) {
	calls := 0
	p := NewPicker(plugin.PickOptions{Items: commandItems(), Preview: func(item plugin.PickItem) []string {
		calls++
		return []string{"PREVIEW " + item.Label}
	}}, nil)
	wide := newFrame(100, 8)
	p.Draw(wide.Canvas(), true)
	p.Draw(wide.Canvas(), true)
	x, _ := rowOf(t, wide, "PREVIEW Open File")
	if x < 60 || calls != 1 {
		t.Fatalf("preview at x=%d after %d calls", x, calls)
	}
	p.HandleKey(key("down"))
	wide = newFrame(100, 8)
	p.Draw(wide.Canvas(), true)
	rowOf(t, wide, "PREVIEW Save File")
	narrow := newFrame(69, 8)
	p.Draw(narrow.Canvas(), true)
	if strings.Contains(narrow.PlainText(), "PREVIEW") {
		t.Fatal("preview shown below 70 columns")
	}
}

func TestPickerRendersIconsAndMatchHighlight(t *testing.T) {
	p := NewPicker(plugin.PickOptions{Items: []plugin.PickItem{{Label: "notes.md", HasIcon: true, Icon: icons.Markdown}, {Label: "plain"}}}, nil)
	typeInto(p, "nm")
	f := newFrame(40, 4)
	p.Draw(f.Canvas(), true)
	lines := strings.Split(f.PlainText(), "\n")
	if lines[2] != " # notes.md" {
		t.Fatalf("row %q", lines[2])
	}
	match := f.Canvas().Style(theme.PickerMatch).FG
	if f.CellAt(3, 2).Style.FG != match || f.CellAt(9, 2).Style.FG != match || f.CellAt(4, 2).Style.FG == match {
		t.Fatal("match highlight not on n and m")
	}
}

func TestPromptValidationBlocksAccept(t *testing.T) {
	var events []string
	p := NewPrompt(plugin.PromptOptions{
		Label:   "Name",
		Initial: "draft",
		Validate: func(v string) string {
			if strings.Contains(v, "/") {
				return "no slashes"
			}
			return ""
		},
		OnAccept: func(v string) { events = append(events, "accept:"+v) },
		OnCancel: func() { events = append(events, "cancel") },
	}, func() { events = append(events, "close") })
	typeInto(p, "a/b")
	if p.Value() != "a/b" {
		t.Fatalf("typing should replace the preselected initial value, got %q", p.Value())
	}
	p.HandleKey(key("enter"))
	if len(events) != 0 || p.Problem() != "no slashes" {
		t.Fatalf("invalid value accepted: %v problem=%q", events, p.Problem())
	}
	f := newFrame(40, 3)
	p.Draw(f.Canvas(), true)
	if got := f.PlainText(); got != "  Name\n  a/b\n  no slashes" {
		t.Fatalf("render:\n%s", got)
	}
	p.HandleKey(key("left"))
	p.HandleKey(key("backspace"))
	if p.Problem() != "" {
		t.Fatalf("problem not cleared after fixing: %q", p.Problem())
	}
	p.HandleKey(key("enter"))
	p.HandleKey(key("enter"))
	if got := strings.Join(events, ","); got != "close,accept:ab" {
		t.Fatalf("events %s", got)
	}
}

func TestPromptCompletionExtendsToCommonPrefix(t *testing.T) {
	candidates := map[string][]string{
		"n":       {"notes/héllo.md", "notes/hélp.md", "notes/hé"},
		"notes/x": {"notes/xylophone.md"},
		"zz":      nil,
		"mid":     {"amid", "bmid"},
	}
	p := NewPrompt(plugin.PromptOptions{Complete: func(v string) []string { return candidates[v] }}, nil)
	typeInto(p, "n")
	p.HandleKey(key("tab"))
	if p.Value() != "notes/hé" || len(p.Candidates()) != 3 {
		t.Fatalf("common prefix: %q %v", p.Value(), p.Candidates())
	}
	f := newFrame(30, 2)
	p.Draw(f.Canvas(), true)
	if got := strings.Split(f.PlainText(), "\n")[1]; got != "  notes/héllo.md  notes/hél~" {
		t.Fatalf("candidate row %q", got)
	}
	typeInto(p, "!")
	if len(p.Candidates()) != 0 {
		t.Fatal("candidates should disappear after editing")
	}
	p.Input().SetValue("notes/x")
	p.HandleKey(key("tab"))
	if p.Value() != "notes/xylophone.md" || len(p.Candidates()) != 0 {
		t.Fatalf("single candidate: %q %v", p.Value(), p.Candidates())
	}
	p.Input().SetValue("zz")
	p.HandleKey(key("tab"))
	p.Input().SetValue("mid")
	p.HandleKey(key("tab"))
	if p.Value() != "mid" {
		t.Fatalf("value must not be replaced by an unrelated prefix: %q", p.Value())
	}
}

func TestCommonPrefixNeverSplitsARune(t *testing.T) {
	if got := commonPrefix([]string{"日本", "日木"}); got != "日" {
		t.Fatalf("got %q", got)
	}
	if got := commonPrefix([]string{"é", "è"}); got != "" {
		t.Fatalf("got %q", got)
	}
}

func confirmWith(buttons []plugin.Button, events *[]string) *Confirm {
	return NewConfirm(plugin.ConfirmOptions{
		Message:  "Save changes before closing?",
		Buttons:  buttons,
		OnChoice: func(i int) { *events = append(*events, fmt.Sprint("choice:", i)) },
	}, func() { *events = append(*events, "close") })
}

func TestConfirmDefaultButtonMnemonicsAndCancel(t *testing.T) {
	buttons := []plugin.Button{{Label: "Save"}, {Label: "Discard", Danger: true}, {Label: "Cancel", Default: true}}
	var events []string
	c := confirmWith(buttons, &events)
	if c.Buttons().Focused() != 2 {
		t.Fatalf("default focus %d", c.Buttons().Focused())
	}
	c.HandleKey(key("enter"))
	c.HandleKey(key("enter"))
	if got := strings.Join(events, ","); got != "close,choice:2" {
		t.Fatalf("enter on default: %s", got)
	}
	events = nil
	confirmWith(buttons, &events).HandleKey(typed("d"))
	confirmWith(buttons, &events).HandleKey(typed("s"))
	confirmWith(buttons, &events).HandleKey(key("esc"))
	if got := strings.Join(events, ","); got != "close,choice:0,close,choice:-1" {
		t.Fatalf("mnemonic then esc: %s", got)
	}
	events = nil
	c = confirmWith(nil, &events)
	f := newFrame(40, 4)
	w, h := c.Measure(40, 4)
	c.Draw(f.Canvas().Sub(draw.Rect{W: w, H: h}), true)
	if !strings.HasSuffix(strings.Split(f.PlainText(), "\n")[h-1], "  OK") {
		t.Fatalf("fallback button missing:\n%s", f.PlainText())
	}
	c.HandleKey(key("space"))
	if got := strings.Join(events, ","); got != "close,choice:0" {
		t.Fatalf("OK press: %s", got)
	}
}

func TestConfirmWrapsMessageAndButtonsAreClickable(t *testing.T) {
	var events []string
	c := NewConfirm(plugin.ConfirmOptions{
		Message:  strings.Repeat("word ", 30),
		Buttons:  []plugin.Button{{Label: "Yes"}, {Label: "No"}},
		OnChoice: func(i int) { events = append(events, fmt.Sprint(i)) },
	}, nil)
	w, h := c.Measure(30, 20)
	if w != 30 || h != 10 {
		t.Fatalf("measured %dx%d", w, h)
	}
	f := newFrame(w, h)
	c.Draw(f.Canvas(), true)
	for _, line := range strings.Split(f.PlainText(), "\n") {
		if draw.TextWidth(line) > w-2 {
			t.Fatalf("line overflows padding: %q", line)
		}
	}
	x, y := rowOf(t, f, "No")
	press(zonesOf(f), x, y, 1)
	if strings.Join(events, ",") != "1" || y != h-2 {
		t.Fatalf("click on No at row %d: %v", y, events)
	}
}

func TestTooltipWrapsAndTruncatesWithEllipsis(t *testing.T) {
	info := plugin.Hover{Title: "Title", Lines: []string{"alpha beta gamma delta", "epsilon"}}
	if w, h := MeasureTooltip(info, 14, 10); w != 13 || h != 4 {
		t.Fatalf("measured %dx%d", w, h)
	}
	f := newFrame(12, 3)
	DrawTooltip(f.Canvas(), info)
	if got := f.PlainText(); got != " Title\n alpha beta\n gamma~" {
		t.Fatalf("render:\n%s", got)
	}
	if f.CellAt(1, 0).Style.Attr&draw.Bold == 0 || f.CellAt(1, 1).Style.Attr&draw.Bold != 0 {
		t.Fatal("only the title should be bold")
	}
}

func TestCompletionListMeasuresScrollsAndAcceptsClicks(t *testing.T) {
	l := NewCompletionList()
	items := make([]plugin.CompletionItem, 25)
	for i := range items {
		items[i] = plugin.CompletionItem{Label: fmt.Sprintf("item-%02d", i), Detail: strings.Repeat("d", i*4)}
	}
	l.SetItems(items)
	w, h := l.Measure(200, 100)
	if w != 60 || h != 12 {
		t.Fatalf("measured %dx%d", w, h)
	}
	l.Move(-1)
	var accepted string
	l.OnAccept = func(item plugin.CompletionItem) { accepted = item.Label }
	f := newFrame(w, h)
	l.Draw(f.Canvas())
	x, y := rowOf(t, f, "item-24")
	if y != h-2 {
		t.Fatalf("wrapped selection drawn at row %d", y)
	}
	press(zonesOf(f), x, y-3, 1)
	if selected, _ := l.Selected(); accepted != "item-21" || selected.Label != "item-21" {
		t.Fatalf("clicked %q selected %q", accepted, selected.Label)
	}
	l.Move(4)
	if selected, _ := l.Selected(); selected.Label != "item-00" {
		t.Fatalf("wrap forward gave %q", selected.Label)
	}
}

func TestButtonsShrinkPaddingThenScrollToTheFocusedOne(t *testing.T) {
	buttons := Buttons{Items: []plugin.Button{{Label: "Save"}, {Label: "Don't Save"}, {Label: "Cancel"}}}
	row := func(width int) string {
		f := newFrame(width, 1)
		buttons.Draw(f.Canvas(), true)
		return f.PlainText()
	}
	if got := row(40); got != "      Save      Don't Save      Cancel" {
		t.Fatalf("wide: %q", got)
	}
	if got := row(30); got != " Save    Don't Save    Cancel" {
		t.Fatalf("one cell of padding when two do not fit: %q", got)
	}
	if got := row(25); got != " Save  Don't Save  Cancel" {
		t.Fatalf("no padding when one does not fit: %q", got)
	}
	if got := row(12); got != "Save  Don't~" {
		t.Fatalf("too narrow, focus on the first button: %q", got)
	}
	buttons.SetFocused(2)
	if got := row(12); !strings.HasSuffix(got, "Cancel") {
		t.Fatalf("too narrow, the focused last button must be visible: %q", got)
	}
	f := newFrame(24, 1)
	buttons.Draw(f.Canvas(), true)
	pressed := -1
	buttons.OnPress = func(i int) { pressed = i }
	if x, _ := rowOf(t, f, "Don't"); !press(zonesOf(f), x, 0, 1) || pressed != 1 {
		t.Fatalf("clicking a shrunken button presses it, got %d", pressed)
	}
}
