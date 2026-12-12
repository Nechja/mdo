package ui

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

func TestFitStatusDropsWholeSegmentsFromTheLowestPriorityAndOnlyShrinksTheFile(t *testing.T) {
	file := statusDemand{width: 20, shrinkable: true}
	cursor, words, theme, indent := statusDemand{width: 13}, statusDemand{width: 9}, statusDemand{width: 16}, statusDemand{width: 11}
	byPriority := []statusDemand{file, cursor, words, theme, indent}
	for _, tc := range []struct {
		name    string
		budget  int
		message int
		wantMsg int
		want    []int
	}{
		{"everything fits", 120, 0, 0, []int{20, 13, 9, 16, 11}},
		{"exact fit", 69, 0, 0, []int{20, 13, 9, 16, 11}},
		{"one short drops the lowest only", 68, 0, 0, []int{20, 13, 9, 16, 0}},
		{"a segment that does not fit also drops every fixed segment below it", 57, 0, 0, []int{20, 13, 9, 0, 0}},
		{"essentials", 41, 0, 0, []int{20, 13, 0, 0, 0}},
		{"cursor and file", 33, 0, 0, []int{20, 13, 0, 0, 0}},
		{"a short file name keeps its room before the cursor does", 32, 0, 0, []int{20, 0, 0, 0, 0}},
		{"alone the file is cut to the bar", 18, 0, 0, []int{18, 0, 0, 0, 0}},
		{"a file too narrow to read is dropped", 6, 0, 0, []int{0, 0, 0, 0, 0}},
		{"a message takes room from low priorities, not from the file", 80, 14, 14, []int{20, 13, 9, 16, 0}},
		{"a long message is cut before the cursor goes", 40, 60, 27, []int{0, 13, 0, 0, 0}},
	} {
		if tc.name == "everything fits" {
			long := []statusDemand{{width: 49, shrinkable: true}, cursor, words}
			if _, got := fitStatus(40, 0, long); !reflect.DeepEqual(got, []int{27, 13, 0}) {
				t.Errorf("a long file name is shortened to keep the cursor: %v", got)
			}
		}
		msg, got := fitStatus(tc.budget, tc.message, byPriority)
		if msg != tc.wantMsg || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: budget %d message %d: got message %d widths %v, want %d %v", tc.name, tc.budget, tc.message, msg, got, tc.wantMsg, tc.want)
		}
		total := msg
		for _, w := range got {
			total += w
		}
		if total > tc.budget {
			t.Errorf("%s: %d cells used of %d", tc.name, total, tc.budget)
		}
	}
}

func TestFitDockTabsKeepsTheActiveTabReadableAndMarksOverflow(t *testing.T) {
	full, compact := []int{9, 11, 10}, []int{3, 3, 3}
	const mark = 3
	type modes = []dockTabMode
	for _, tc := range []struct {
		name      string
		available int
		active    int
		want      modes
		overflow  bool
	}{
		{"all labels", 30, 0, modes{dockTabFull, dockTabFull, dockTabFull}, false},
		{"last one becomes an icon", 25, 0, modes{dockTabFull, dockTabFull, dockTabCompact}, false},
		{"the active one keeps its label", 25, 2, modes{dockTabFull, dockTabCompact, dockTabFull}, false},
		{"icons around the active label", 17, 1, modes{dockTabCompact, dockTabFull, dockTabCompact}, false},
		{"no room for every icon: overflow mark", 16, 1, modes{dockTabHidden, dockTabFull, dockTabHidden}, true},
		{"only the active one and the mark", 14, 2, modes{dockTabHidden, dockTabHidden, dockTabFull}, true},
	} {
		got, overflow := fitDockTabs(tc.available, full, compact, tc.active, mark)
		if !reflect.DeepEqual(got, tc.want) || overflow != tc.overflow {
			t.Errorf("%s: got %v overflow=%v, want %v overflow=%v", tc.name, got, overflow, tc.want, tc.overflow)
		}
	}
}

func TestDistinctFileNameAddsOnlyAsMuchFolderAsNeeded(t *testing.T) {
	for _, tc := range []struct {
		path      string
		namesakes []string
		want      string
	}{
		{"/v/notes.md", nil, "notes.md"},
		{"/v/projects/notes.md", []string{"/v/journal/notes.md"}, "projects/notes.md"},
		{"/v/notes.md", []string{"/v/journal/notes.md"}, "v/notes.md"},
		{"/v/a/x/notes.md", []string{"/v/b/x/notes.md"}, "a/x/notes.md"},
		{"/v/a/x/notes.md", []string{"/v/b/x/notes.md", "/v/a/y/notes.md"}, "a/x/notes.md"},
		{"/x/notes.md", []string{"/v/a/x/notes.md"}, "/x/notes.md"},
	} {
		if got := distinctFileName(tc.path, tc.namesakes); got != tc.want {
			t.Errorf("distinctFileName(%q, %v) = %q, want %q", tc.path, tc.namesakes, got, tc.want)
		}
	}
}

func TestTabsWithTheSameBaseNameShowTheirFolderInTabBarAndTitle(t *testing.T) {
	h := newHarness(t, map[string]string{"projects/notes.md": "p", "journal/notes.md": "j", "solo.md": "s"})
	for _, name := range []string{"projects/notes.md", "journal/notes.md", "solo.md"} {
		if _, err := h.m.openPath(filepath.Join(h.root, name)); err != nil {
			t.Fatal(err)
		}
	}
	h.m.activateTab(0)
	tabs := strings.Split(h.screen(), "\n")[1]
	for _, want := range []string{"projects/notes.md", "journal/notes.md", " solo.md "} {
		if !strings.Contains(tabs, want) {
			t.Fatalf("tab bar %q lacks %q", tabs, want)
		}
	}
	if got := h.m.windowTitle(); !strings.HasPrefix(got, "projects/notes.md ") {
		t.Fatalf("window title = %q", got)
	}
	h.m.removeTab(1)
	if tabs := strings.Split(h.screen(), "\n")[1]; strings.Contains(tabs, "projects/") {
		t.Fatalf("once the namesake is closed the plain name returns: %q", tabs)
	}
}

type listeningPlugin struct {
	host     plugin.Host
	notified int
}

func (p *listeningPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: "listener", Name: "Listener"}
}

func (p *listeningPlugin) Activate(h plugin.Host) {
	p.host = h
	h.AddSettingsListener(func(settings.Settings) { p.notified++ })
	for i, dock := range []plugin.Dock{plugin.DockLeft, plugin.DockLeft, plugin.DockRight, plugin.DockBottom} {
		id := []string{"listener.files", "listener.outline", "listener.right", "listener.bottom"}[i]
		h.AddPanel(plugin.Panel{ID: id, Title: strings.TrimPrefix(id, "listener."), Dock: dock, Order: i, Component: &probeComponent{}})
	}
}

func TestTogglingPanelsPersistsTheLayoutWithoutNotifyingSettingsListeners(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, nil, p)
	p.notified = 0
	for i := 0; i < 25; i++ {
		p.host.TogglePanel("listener.right")
		p.host.TogglePanel("listener.bottom")
		p.host.FocusPanel("listener.outline")
		p.host.TogglePanel("listener.files")
		h.m.View()
	}
	p.host.ShowPanel("listener.right")
	p.host.ShowPanel("listener.outline")
	p.host.HidePanel("listener.bottom")
	h.m.docks[plugin.DockRight].size = 41
	h.m.persistDocks()
	if p.notified != 0 {
		t.Fatalf("dock changes fired the settings listener %d times", p.notified)
	}
	stored, _ := h.store.LoadSettings()
	restarted := New(Options{
		Workspace: h.m.workspace, Store: h.store, Settings: stored, Themes: h.m.themes, Clipboard: h.m.opts.Clipboard,
		FS: h.m.opts.FS, Plugins: []plugin.Plugin{&listeningPlugin{}}, StateDir: h.m.opts.StateDir, Version: "test",
	})
	restarted.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	if !restarted.panelVisible("listener.outline") || !restarted.panelVisible("listener.right") || restarted.panelVisible("listener.bottom") {
		t.Fatalf("docks after restart = %+v", restarted.docks)
	}
	if got := restarted.computeLayout().right.W; got != 41 {
		t.Fatalf("right dock width after restart = %d", got)
	}
	if err := p.host.UpdateSettings(func(s *settings.Settings) { s.Editor.TabWidth = 8 }); err != nil || p.notified != 1 {
		t.Fatalf("a real settings change still notifies once: notified = %d err = %v", p.notified, err)
	}
}

func TestToastsAreDrawnAboveModalDialogsAndMenus(t *testing.T) {
	p := newProbe()
	h, _ := openHarness(t, "text", p)
	toastVisible := func(what string) {
		t.Helper()
		if screen := h.screen(); !strings.Contains(screen, "Disk is almost full") {
			t.Fatalf("%s hides the toast:\n%s", what, screen)
		}
	}
	big := p.host.OpenOverlay(plugin.Overlay{Component: &probeComponent{}, Title: "Big", Modal: true, Width: 100, Height: 30})
	p.host.Toast(plugin.ToastWarn, "Disk is almost full")
	if !h.m.modalOpen() {
		t.Fatal("the modal overlay did not open")
	}
	toastVisible("a full-screen modal overlay")
	big.Close()
	var wide []plugin.MenuItem
	for i := 0; i < 26; i++ {
		wide = append(wide, plugin.ActionItem(strings.Repeat("menu entry ", 8), func() {}))
	}
	p.host.PopupMenu(40, 2, wide)
	h.m.View()
	if !h.m.menusOpen() {
		t.Fatal("the popup menu did not open")
	}
	toastVisible("an open menu")
}

func TestNarrowWindowShowsARequestedDockAsADrawerBesideTheEditor(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": "text"}, p)
	if _, err := h.m.openPath(filepath.Join(h.root, "note.md")); err != nil {
		t.Fatal(err)
	}
	l := h.resize(60, 16)
	if !l.left.Empty() || l.document.W != 60 {
		t.Fatalf("no dock is laid out at 60 columns: %+v", l)
	}
	p.host.TogglePanel("listener.right")
	l = h.resize(60, 16)
	if l.right.Empty() || l.right.Right() != 60 || rectsOverlap(l.right, l.document) || l.document.Right() != l.right.X || l.document.W < minEditorWidth {
		t.Fatalf("the right dock opens as a drawer and the document is laid out in the columns it leaves: right = %+v document = %+v", l.right, l.document)
	}
	for _, size := range [][2]int{{50, 12}, {40, 10}} {
		if l := h.resize(size[0], size[1]); l.right.Empty() || l.document.W < min(minEditorWidth, size[0]/2) || rectsOverlap(l.right, l.document) {
			t.Fatalf("at %dx%d the drawer leaves the document no room: right = %+v document = %+v", size[0], size[1], l.right, l.document)
		}
	}
	l = h.resize(60, 16)
	if panel, ok := h.m.focusedPanel(); !ok || panel.ID != "listener.right" {
		t.Fatal("the drawer takes the focus")
	}
	p.host.FocusPanel("listener.files")
	l = h.resize(60, 16)
	if l.left.Empty() || !l.right.Empty() {
		t.Fatalf("only one drawer at a time: left = %+v right = %+v", l.left, l.right)
	}
	h.press(tea.KeyEscape)
	if l = h.m.computeLayout(); !l.left.Empty() || h.m.focus.kind != focusEditor {
		t.Fatalf("esc closes the drawer: %+v", l)
	}
	p.host.FocusPanel("listener.files")
	h.m.View()
	h.click(55, 8)
	if l = h.m.computeLayout(); !l.left.Empty() || h.m.focus.kind != focusEditor {
		t.Fatalf("a click outside closes the drawer: %+v", l)
	}
	h.resize(60, 8)
	p.host.TogglePanel("listener.bottom")
	if l = h.m.computeLayout(); l.bottom.Empty() || l.document.H != 5 {
		t.Fatalf("a short window shows the bottom dock as a drawer: bottom = %+v document = %+v", l.bottom, l.document)
	}
	p.host.TogglePanel("listener.bottom")
	if l = h.m.computeLayout(); !l.bottom.Empty() {
		t.Fatalf("toggling again closes the bottom drawer: %+v", l.bottom)
	}
	if l = h.resize(120, 30); l.left.W == 0 || l.right.W != 0 || !l.bottom.Empty() || rectsOverlap(l.left, l.editor) {
		t.Fatalf("with room again the sidebar that was on sits beside the editor, the drawers that were only peeked at stay away: %+v", l)
	}
	h.resize(60, 16)
	p.host.TogglePanel("listener.right")
	if l = h.resize(120, 30); l.right.W == 0 || rectsOverlap(l.right, l.editor) || h.m.docks[plugin.DockRight].drawer {
		t.Fatalf("a drawer that is open when the window widens becomes a dock: %+v", l)
	}
	h.resize(60, 16)
	p.host.TogglePanel("listener.right")
	p.host.TogglePanel("listener.right")
	if l = h.resize(120, 30); l.right.W != 0 {
		t.Fatalf("a drawer toggled shut hides its dock for good: %+v", l)
	}
}

func TestNextAndPreviousPanelCycleTheTabsOfTheFocusedDock(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, nil, p)
	h.resize(120, 30)
	p.host.FocusPanel("listener.files")
	h.key(tea.KeyPgDown, tea.ModAlt, "")
	if panel, ok := h.m.focusedPanel(); !ok || panel.ID != "listener.outline" {
		t.Fatalf("alt+pgdown moves to the next panel of the focused dock, focus = %+v", h.m.focus)
	}
	h.key(tea.KeyPgDown, tea.ModAlt, "")
	if panel, ok := h.m.focusedPanel(); !ok || panel.ID != "listener.files" {
		t.Fatalf("the cycle wraps, focus = %+v", h.m.focus)
	}
	h.key(tea.KeyPgUp, tea.ModAlt, "")
	if !h.m.panelVisible("listener.outline") {
		t.Fatal("alt+pgup moves to the previous panel")
	}
	h.press(tea.KeyEscape)
	h.key(tea.KeyPgDown, tea.ModAlt, "")
	if !h.m.panelVisible("listener.files") || h.m.focus.kind != focusEditor {
		t.Fatalf("from the editor the left dock cycles without stealing the focus: %+v", h.m.focus)
	}
	h.resize(60, 16)
	h.key(tea.KeyPgDown, tea.ModAlt, "")
	h.key(tea.KeyPgDown, tea.ModAlt, "")
	if panel, ok := h.m.focusedPanel(); !ok || panel.ID != "listener.outline" {
		t.Fatalf("in a narrow window the drawer opens on the current panel and then cycles, focus = %+v", h.m.focus)
	}
}

func TestDockHeaderNeverDropsATabSilently(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, nil, p)
	h.resize(120, 30)
	header := func() string { return strings.Split(h.screen(), "\n")[2] }
	if got := header(); !strings.Contains(got, " files ") || !strings.Contains(got, " outline ") {
		t.Fatalf("header = %q", got)
	}
	h.m.docks[plugin.DockLeft].size = 20
	h.m.dirty = true
	p.host.FocusPanel("listener.outline")
	h.m.View()
	if got := header(); !strings.HasPrefix(got, "  ◆   ◆ outline ") {
		t.Fatalf("a narrow dock abbreviates inactive tabs instead of dropping them: %q", got)
	}
	h.click(2, 2)
	if !h.m.panelVisible("listener.files") {
		t.Fatal("clicking an abbreviated tab switches to it")
	}
	h.m.docks[plugin.DockLeft].size = 12
	h.m.dirty = true
	h.m.View()
	got := header()
	mark := runeIndex(got, "»")
	if mark < 0 || mark > 10 || !strings.Contains(got, "◆ fil") {
		t.Fatalf("a dock too narrow even for icons shows an overflow mark: %q", got)
	}
	h.click(mark, 2)
	if h.m.context == nil || !strings.Contains(h.screen(), "outline") {
		t.Fatalf("the overflow mark opens a menu of every panel in the dock:\n%s", h.screen())
	}
}

func TestAsciiIconSetDrawsFramesWithoutAnyNonASCIICell(t *testing.T) {
	p := &listeningPlugin{}
	h := newHarness(t, map[string]string{"note.md": strings.Repeat("line of text\n", 200)}, p)
	h.m.opts.Getenv = func(key string) string {
		if key == "MDO_ICONS" {
			return icons.KindASCII
		}
		return ""
	}
	h.m.applySettings()
	t.Cleanup(func() { h.m.useIcons(icons.New(icons.KindUnicode)) })
	if _, err := h.m.openPath(filepath.Join(h.root, "note.md")); err != nil {
		t.Fatal(err)
	}
	p.host.ShowPanel("listener.right")
	p.host.ShowPanel("listener.bottom")
	p.host.Confirm(plugin.ConfirmOptions{Title: "Delete…", Message: "Really — sure?"})
	p.host.Toast(plugin.ToastInfo, "Saved…")
	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 16}, {20, 5}} {
		h.resize(size[0], size[1])
		for y, line := range strings.Split(h.screen(), "\n") {
			for _, r := range line {
				if r > 127 {
					t.Fatalf("%dx%d row %d has non-ASCII %q: %q", size[0], size[1], y, r, line)
				}
			}
		}
	}
}

func TestFitStatusAsksAWidthAdaptiveSegmentForTheRoomLeft(t *testing.T) {
	asked := 0
	stats := statusDemand{width: 40, fit: func(room int) int {
		asked = room
		if room >= 12 {
			return 12
		}
		return 0
	}}
	cursor := statusDemand{width: 13}
	if _, got := fitStatus(30, 0, []statusDemand{cursor, stats}); !reflect.DeepEqual(got, []int{13, 12}) || asked != 17 {
		t.Fatalf("the stats segment is offered the 17 columns left and takes 12: %v asked %d", got, asked)
	}
	if _, got := fitStatus(24, 0, []statusDemand{cursor, stats}); !reflect.DeepEqual(got, []int{13, 0}) {
		t.Fatalf("a segment with no text short enough is dropped: %v", got)
	}
	wide := statusDemand{width: 30}
	if _, got := fitStatus(30, 0, []statusDemand{cursor, wide, stats, {width: 4}}); !reflect.DeepEqual(got, []int{13, 0, 12, 0}) {
		t.Fatalf("after a drop only a width-adaptive segment still takes the room left, fixed ones keep priority order: %v", got)
	}
}
