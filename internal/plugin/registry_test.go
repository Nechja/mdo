package plugin

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

func menuTitles(items []MenuItem) string {
	parts := make([]string, len(items))
	for i, item := range items {
		switch {
		case item.Separator:
			parts[i] = "-"
		case item.Command != "":
			parts[i] = item.Command
		default:
			parts[i] = item.Title
		}
	}
	return strings.Join(parts, " ")
}

func TestMenuItemsAreOrderedByGroupThenRegistrationWithSeparators(t *testing.T) {
	r := NewRegistry()
	r.AddMenuItems("b", MenuFile, 90, CommandItem("quit"))
	r.AddMenuItems("a", MenuFile, 10, CommandItem("new"), CommandItem("open"))
	r.AddMenuItems("b", MenuFile, 20, CommandItem("save"))
	r.AddMenuItems("b", MenuFile, 10, ActionItem("Recent", func() {}))
	r.AddMenuItems("c", MenuFile, 20)
	r.AddMenuItems("c", MenuFile, 50)
	r.AddMenuItems("c", MenuEdit, 10, CommandItem("undo"))
	if got, want := menuTitles(r.MenuItems(MenuFile)), "new open Recent - save - quit"; got != want {
		t.Fatalf("File menu = %q, want %q", got, want)
	}
	if got := menuTitles(r.MenuItems(MenuEdit)); got != "undo" {
		t.Fatalf("Edit menu = %q", got)
	}
	if got := r.MenuItems(MenuView); len(got) != 0 {
		t.Fatalf("View menu = %q", menuTitles(got))
	}
}

func TestMenuTitlesHideEmptyMenusAndPlacePluginMenusBeforeHelp(t *testing.T) {
	r := NewRegistry()
	r.AddMenuItems("core", MenuHelp, 10, CommandItem("about"))
	r.AddMenuItems("deck", "Slides", 10, CommandItem("present"))
	r.AddMenuItems("core", MenuView, 10, CommandItem("zen"))
	r.AddMenuItems("core", MenuFile, 10, CommandItem("new"))
	r.AddMenuItems("sheet", "Table", 10, CommandItem("sum"))
	r.AddMenuItems("deck", "Slides", 20, CommandItem("next"))
	r.AddMenuItems("ghost", "Ghost", 10)
	want := []string{MenuFile, MenuView, "Slides", "Table", MenuHelp}
	if got := r.MenuTitles(); !slices.Equal(got, want) {
		t.Fatalf("MenuTitles = %v, want %v", got, want)
	}
	if got := StandardMenus[len(StandardMenus)-1]; got != MenuHelp {
		t.Fatalf("MenuTitles must not disturb StandardMenus, last = %q", got)
	}
	r.Disable("deck")
	want = []string{MenuFile, MenuView, "Table", MenuHelp}
	if got := r.MenuTitles(); !slices.Equal(got, want) {
		t.Fatalf("after disabling the owner of Slides: %v, want %v", got, want)
	}
}

func TestMenuTitlesWithoutHelpItemsDropHelp(t *testing.T) {
	r := NewRegistry()
	r.AddMenuItems("deck", "Slides", 10, CommandItem("present"))
	if got := r.MenuTitles(); !slices.Equal(got, []string{"Slides"}) {
		t.Fatalf("MenuTitles = %v", got)
	}
}

func segmentIDs(segments []OwnedSegment) string {
	ids := make([]string, len(segments))
	for i, s := range segments {
		ids[i] = s.Owner + ":" + s.Segment.ID
	}
	return strings.Join(ids, " ")
}

func TestStatusSegmentsAreOrderedByPriorityPerSide(t *testing.T) {
	r := NewRegistry()
	r.AddStatusSegment("core", StatusSegment{ID: "theme", Side: SideRight, Priority: 10})
	r.AddStatusSegment("core", StatusSegment{ID: "cursor", Side: SideRight, Priority: 70})
	r.AddStatusSegment("core", StatusSegment{ID: "file", Side: SideLeft, Priority: 100})
	r.AddStatusSegment("words", StatusSegment{ID: "count", Side: SideRight, Priority: 50})
	r.AddStatusSegment("git", StatusSegment{ID: "branch", Side: SideRight, Priority: 50})
	r.AddStatusSegment("git", StatusSegment{ID: "state", Side: SideLeft, Priority: 100})
	if got, want := segmentIDs(r.StatusSegments(SideRight)), "core:cursor words:count git:branch core:theme"; got != want {
		t.Fatalf("right = %q, want %q", got, want)
	}
	if got, want := segmentIDs(r.StatusSegments(SideLeft)), "core:file git:state"; got != want {
		t.Fatalf("left = %q, want %q", got, want)
	}
}

func TestKeyInterceptorsRunByPriorityAndConsumeStopsPropagation(t *testing.T) {
	r := NewRegistry()
	var calls []string
	interceptor := func(name string, consume bool) KeyInterceptor {
		return func(Document, KeyEvent) bool {
			calls = append(calls, name)
			return consume
		}
	}
	r.AddKeyInterceptor("a", 0, interceptor("low", true))
	r.AddKeyInterceptor("b", 100, interceptor("high", false))
	r.AddKeyInterceptor("c", 50, interceptor("mid-first", false))
	r.AddKeyInterceptor("d", 50, interceptor("mid-second", false))
	r.AddKeyInterceptor("e", -5, interceptor("never", true))
	if !r.InterceptKey(nil, KeyEvent{Key: "enter"}) {
		t.Fatal("a consuming interceptor must report the key as handled")
	}
	if got, want := strings.Join(calls, " "), "high mid-first mid-second low"; got != want {
		t.Fatalf("call order = %q, want %q", got, want)
	}
	r.Disable("a")
	r.Disable("e")
	calls = nil
	if r.InterceptKey(nil, KeyEvent{Key: "enter"}) {
		t.Fatal("no interceptor consumed the key")
	}
	if got, want := strings.Join(calls, " "), "high mid-first mid-second"; got != want {
		t.Fatalf("call order without consumers = %q, want %q", got, want)
	}
}

func TestPanelsAreOrderedByOrderThenRegistrationPerDock(t *testing.T) {
	r := NewRegistry()
	r.AddPanel("outline", Panel{ID: "outline", Dock: DockRight, Order: 10})
	r.AddPanel("search", Panel{ID: "search", Dock: DockLeft, Order: 20})
	r.AddPanel("core", Panel{ID: "files", Dock: DockLeft, Order: 0})
	r.AddPanel("tags", Panel{ID: "tags", Dock: DockLeft, Order: 20})
	r.AddPanel("links", Panel{ID: "links", Dock: DockRight, Order: 5})
	ids := func(dock Dock) string {
		var out []string
		for _, p := range r.Panels(dock) {
			out = append(out, p.ID)
		}
		return strings.Join(out, " ")
	}
	if got := ids(DockLeft); got != "files search tags" {
		t.Fatalf("left dock = %q", got)
	}
	if got := ids(DockRight); got != "links outline" {
		t.Fatalf("right dock = %q", got)
	}
	if got := ids(DockBottom); got != "" {
		t.Fatalf("bottom dock = %q", got)
	}
	if owner := r.PanelOwner("tags"); owner != "tags" {
		t.Fatalf("PanelOwner = %q", owner)
	}
	r.Disable("search")
	if got := ids(DockLeft); got != "files tags" {
		t.Fatalf("left dock after disable = %q", got)
	}
	if _, ok := r.Panel("search"); ok || r.PanelOwner("search") != "" {
		t.Fatal("a disabled plugin's panel must be gone")
	}
}

type nullComponent struct{}

func (nullComponent) Draw(draw.Canvas, bool)      {}
func (nullComponent) HandleKey(KeyEvent) bool     { return false }
func (nullComponent) HandleMouse(MouseEvent) bool { return false }

func contributeEverything(r *Registry, owner string, onCall func(what string)) {
	b := Registration{Owner: owner, Registry: r}
	b.AddCommand(Command{ID: owner + ".run", Title: owner, Keys: []string{"ctrl+j"}, Run: func() { onCall("command") }})
	b.AddMenuItems(MenuTools, 10, CommandItem(owner+".run"))
	b.AddMenuItems(strings.ToUpper(owner), 10, CommandItem(owner+".run"))
	b.AddContextMenu(ContextEditor, func(ContextInfo) []MenuItem {
		onCall("context")
		return []MenuItem{CommandItem(owner + ".run")}
	})
	b.AddDecorator(func(Document, int) LineDecorations {
		onCall("decorator")
		return LineDecorations{Gutter: []GutterMark{{Glyph: owner}}}
	})
	b.AddKeyInterceptor(0, func(Document, KeyEvent) bool { onCall("key"); return false })
	b.AddTextInputObserver(func(Document, string) { onCall("text") })
	b.AddHoverProvider(func(Document, buffer.Pos) (Hover, bool) { onCall("hover"); return Hover{}, false })
	b.AddClickHandler(func(ClickEvent) bool { onCall("click"); return false })
	b.AddDocumentListener(func(DocumentEvent) { onCall("document") })
	b.AddCursorListener(func(Document) { onCall("cursor") })
	b.AddThemeListener(func(*theme.Theme) { onCall("theme") })
	b.AddSettingsListener(func(settings.Settings) { onCall("settings") })
	b.AddPanel(Panel{ID: owner + ".panel", Dock: DockLeft, Component: nullComponent{}})
	b.AddView(ViewSpec{ID: owner + ".view"})
	b.AddStatusSegment(StatusSegment{ID: owner + ".segment", Side: SideRight})
	b.AddIdleListener(0, func() { onCall("idle") })
}

func exerciseEverything(r *Registry) {
	r.ContextMenu(ContextInfo{Target: ContextEditor})
	r.Decorate(nil, 0)
	r.InterceptKey(nil, KeyEvent{Key: "x"})
	r.NotifyTextInput(nil, "x")
	r.Hover(nil, buffer.Pos{})
	r.HandleClick(ClickEvent{})
	r.NotifyDocument(DocumentEvent{})
	r.NotifyCursor(nil)
	r.NotifyTheme(nil)
	r.NotifySettings(settings.Settings{})
}

var listenerKinds = []string{"context", "decorator", "key", "text", "hover", "click", "document", "cursor", "theme", "settings"}

func assertOwnerGone(t *testing.T, r *Registry, owner string) {
	t.Helper()
	if _, ok := r.Command(owner + ".run"); ok {
		t.Errorf("%s: command survived", owner)
	}
	if r.RunCommand(owner+".run") || r.CommandEnabled(owner+".run") {
		t.Errorf("%s: command still runnable", owner)
	}
	for _, c := range r.Commands() {
		if strings.HasPrefix(c.ID, owner+".") {
			t.Errorf("%s: command %s still listed", owner, c.ID)
		}
	}
	if slices.Contains(r.MenuTitles(), strings.ToUpper(owner)) {
		t.Errorf("%s: its own menu survived", owner)
	}
	for _, item := range r.MenuItems(MenuTools) {
		if item.Command == owner+".run" {
			t.Errorf("%s: menu item survived", owner)
		}
	}
	for _, item := range r.ContextMenu(ContextInfo{Target: ContextEditor}) {
		if item.Command == owner+".run" {
			t.Errorf("%s: context menu item survived", owner)
		}
	}
	for _, mark := range r.Decorate(nil, 0).Gutter {
		if mark.Glyph == owner {
			t.Errorf("%s: decorator survived", owner)
		}
	}
	if _, ok := r.Panel(owner + ".panel"); ok {
		t.Errorf("%s: panel survived", owner)
	}
	if _, _, ok := r.View(owner + ".view"); ok {
		t.Errorf("%s: view survived", owner)
	}
	for _, s := range r.StatusSegments(SideRight) {
		if s.Owner == owner {
			t.Errorf("%s: status segment survived", owner)
		}
	}
	for _, l := range r.IdleListeners() {
		if l.Owner == owner {
			t.Errorf("%s: idle listener survived", owner)
		}
	}
}

func assertOwnerWorks(t *testing.T, r *Registry, owner string, calls map[string]int) {
	t.Helper()
	clear(calls)
	exerciseEverything(r)
	for _, kind := range listenerKinds {
		if calls[owner+"/"+kind] != 1 {
			t.Errorf("%s: %s contribution called %d times, want 1", owner, kind, calls[owner+"/"+kind])
		}
	}
	if !r.RunCommand(owner+".run") || calls[owner+"/command"] != 1 {
		t.Errorf("%s: command did not run", owner)
	}
	if _, ok := r.Panel(owner + ".panel"); !ok {
		t.Errorf("%s: panel missing", owner)
	}
	if _, viewOwner, ok := r.View(owner + ".view"); !ok || viewOwner != owner {
		t.Errorf("%s: view missing", owner)
	}
	if !slices.Contains(r.MenuTitles(), strings.ToUpper(owner)) {
		t.Errorf("%s: menu missing", owner)
	}
}

func TestGuardPanicDisablesOnlyTheOwnerAndRemovesAllItsContributions(t *testing.T) {
	r := NewRegistry()
	var failures []Failure
	r.OnFailure(func(f Failure) { failures = append(failures, f) })
	calls := map[string]int{}
	for _, owner := range []string{"good", "bad", "other"} {
		contributeEverything(r, owner, func(what string) { calls[owner+"/"+what]++ })
	}
	r.AddCommand("bad", Command{ID: "bad.crash", Run: func() { panic("boom") }})
	for _, owner := range []string{"good", "bad", "other"} {
		assertOwnerWorks(t, r, owner, calls)
	}
	if r.RunCommand("bad.crash") {
		t.Fatal("a panicking command must report failure")
	}
	if len(failures) != 1 || failures[0].Plugin != "bad" || failures[0].Value != "boom" || !strings.Contains(failures[0].Stack, "registry_test.go") {
		t.Fatalf("failures = %+v", failures)
	}
	if !strings.Contains(failures[0].Error(), "bad") || !strings.Contains(failures[0].Error(), "boom") {
		t.Fatalf("Failure.Error = %q", failures[0].Error())
	}
	if !r.Disabled("bad") || !r.Failed("bad") {
		t.Fatal("the panicking plugin must be disabled and marked failed")
	}
	if r.Disabled("good") || r.Failed("good") || r.Disabled("other") {
		t.Fatal("other plugins must not be affected")
	}
	assertOwnerGone(t, r, "bad")
	assertOwnerWorks(t, r, "good", calls)
	assertOwnerWorks(t, r, "other", calls)
	for key := range calls {
		if strings.HasPrefix(key, "bad/") {
			t.Errorf("disabled plugin was still called: %s", key)
		}
	}
	ran := false
	if r.Guard("bad", func() { ran = true }) || ran {
		t.Fatal("Guard must not run code of a disabled plugin")
	}
	if len(failures) != 1 {
		t.Fatalf("OnFailure called %d times", len(failures))
	}
}

func TestGuardReportsFailureOnceEvenWhenPanickingRepeatedly(t *testing.T) {
	r := NewRegistry()
	count := 0
	r.OnFailure(func(Failure) { count++ })
	r.AddDecorator("bad", func(Document, int) LineDecorations { panic("first") })
	r.AddDecorator("bad", func(Document, int) LineDecorations { panic("second") })
	r.AddDocumentListener("bad", func(DocumentEvent) { panic("third") })
	r.AddDecorator("good", func(Document, int) LineDecorations {
		return LineDecorations{Gutter: []GutterMark{{Glyph: "ok"}}}
	})
	decorations := r.Decorate(nil, 0)
	r.NotifyDocument(DocumentEvent{})
	r.Decorate(nil, 1)
	if count != 1 {
		t.Fatalf("OnFailure called %d times, want exactly 1", count)
	}
	if len(decorations.Gutter) != 1 || decorations.Gutter[0].Glyph != "ok" {
		t.Fatalf("the healthy decorator must still contribute in the pass where another one panicked, got %+v", decorations)
	}
}

func TestGuardPanicInsideFailureOfNestedOwnerKeepsOuterOwnerAlive(t *testing.T) {
	r := NewRegistry()
	var failed []string
	r.OnFailure(func(f Failure) { failed = append(failed, f.Plugin) })
	r.AddDocumentListener("inner", func(DocumentEvent) { panic("inner broke") })
	outerFinished := false
	r.AddCommand("outer", Command{ID: "outer.run", Run: func() {
		r.NotifyDocument(DocumentEvent{})
		outerFinished = true
	}})
	if !r.RunCommand("outer.run") || !outerFinished {
		t.Fatal("a panic in another plugin's listener must not abort the calling plugin's command")
	}
	if !slices.Equal(failed, []string{"inner"}) || r.Disabled("outer") {
		t.Fatalf("failed = %v, outer disabled = %v", failed, r.Disabled("outer"))
	}
}

func TestGuardedPredicatesOfPanickingCommandDisableOwner(t *testing.T) {
	r := NewRegistry()
	failures := 0
	r.OnFailure(func(Failure) { failures++ })
	r.AddCommand("bad", Command{ID: "bad.enabled", Enabled: func() bool { panic("enabled") }, Run: func() {}})
	r.AddCommand("worse", Command{ID: "worse.checked", Checked: func() bool { panic("checked") }, Run: func() {}})
	if r.CommandEnabled("bad.enabled") {
		t.Fatal("a panicking Enabled reads as disabled")
	}
	if r.CommandChecked("worse.checked") {
		t.Fatal("a panicking Checked reads as unchecked")
	}
	if failures != 2 || !r.Disabled("bad") || !r.Disabled("worse") {
		t.Fatalf("failures = %d", failures)
	}
	if len(r.Commands()) != 0 {
		t.Fatalf("commands left: %d", len(r.Commands()))
	}
}

func TestDisableRemovesContributionsWithoutReportingFailure(t *testing.T) {
	r := NewRegistry()
	failures := 0
	r.OnFailure(func(Failure) { failures++ })
	calls := map[string]int{}
	for _, owner := range []string{"keep", "drop"} {
		contributeEverything(r, owner, func(what string) { calls[owner+"/"+what]++ })
	}
	r.Disable("drop")
	if failures != 0 || r.Failed("drop") || !r.Disabled("drop") {
		t.Fatalf("failures = %d failed = %v disabled = %v", failures, r.Failed("drop"), r.Disabled("drop"))
	}
	assertOwnerGone(t, r, "drop")
	assertOwnerWorks(t, r, "keep", calls)
}

type fakePlugin struct {
	id       string
	activate func(h Host)
}

func (p fakePlugin) Manifest() Manifest { return Manifest{ID: p.id} }
func (p fakePlugin) Activate(h Host)    { p.activate(h) }

func TestActivateReenablesAndGuardsActivation(t *testing.T) {
	r := NewRegistry()
	var failed []string
	r.OnFailure(func(f Failure) { failed = append(failed, f.Plugin) })
	r.Disable("late")
	ok := r.Activate(fakePlugin{id: "late", activate: func(Host) {
		r.AddCommand("late", Command{ID: "late.run", Run: func() {}})
	}}, nil)
	if !ok || r.Disabled("late") || !r.RunCommand("late.run") {
		t.Fatal("Activate must enable the plugin and keep what it registered")
	}
	ok = r.Activate(fakePlugin{id: "broken", activate: func(Host) {
		r.AddCommand("broken", Command{ID: "broken.run", Run: func() {}})
		r.AddStatusSegment("broken", StatusSegment{ID: "broken.segment"})
		panic("cannot start")
	}}, nil)
	if ok || !slices.Equal(failed, []string{"broken"}) {
		t.Fatalf("ok = %v failed = %v", ok, failed)
	}
	if _, exists := r.Command("broken.run"); exists || len(r.StatusSegments(SideLeft)) != 0 {
		t.Fatal("contributions registered before the activation panic must be removed")
	}
	if !r.RunCommand("late.run") {
		t.Fatal("other plugins keep working")
	}
	if len(r.Plugins()) != 2 {
		t.Fatalf("Plugins = %d", len(r.Plugins()))
	}
}

func TestCommandWithSameIDIsReplacedInPlace(t *testing.T) {
	r := NewRegistry()
	ran := ""
	r.AddCommand("core", Command{ID: "a", Title: "A", Run: func() { ran = "core a" }})
	r.AddCommand("core", Command{ID: "save", Title: "Save", Run: func() { ran = "core save" }})
	r.AddCommand("core", Command{ID: "z", Title: "Z", Run: func() { ran = "core z" }})
	r.AddCommand("vault", Command{ID: "save", Title: "Save Note", Run: func() { ran = "vault save" }})
	ids := func() string {
		var out []string
		for _, c := range r.Commands() {
			out = append(out, c.ID+"="+c.Title)
		}
		return strings.Join(out, " ")
	}
	if got, want := ids(), "a=A save=Save Note z=Z"; got != want {
		t.Fatalf("commands = %q, want %q", got, want)
	}
	if !r.RunCommand("save") || ran != "vault save" {
		t.Fatalf("ran = %q", ran)
	}
	r.Disable("core")
	if got := ids(); got != "save=Save Note" {
		t.Fatalf("the replacement belongs to its new owner, commands = %q", got)
	}
	if !r.RunCommand("save") {
		t.Fatal("replacement must survive disabling the original owner")
	}
	r.Disable("vault")
	if _, ok := r.Command("save"); ok || r.RunCommand("save") {
		t.Fatal("disabling the replacing owner removes the command")
	}
}

func TestRunCommandHonoursEnabledAndMissingRun(t *testing.T) {
	r := NewRegistry()
	enabled, ran := false, 0
	r.AddCommand("p", Command{ID: "gated", Enabled: func() bool { return enabled }, Run: func() { ran++ }})
	r.AddCommand("p", Command{ID: "inert"})
	if r.RunCommand("gated") || ran != 0 {
		t.Fatal("a disabled command must not run")
	}
	enabled = true
	if !r.RunCommand("gated") || ran != 1 {
		t.Fatal("an enabled command runs")
	}
	if r.RunCommand("inert") || r.RunCommand("missing") {
		t.Fatal("commands without Run or unknown commands do not run")
	}
	if !r.CommandEnabled("inert") || r.CommandEnabled("missing") {
		t.Fatal("no predicate means enabled; unknown means disabled")
	}
}

func TestContextMenuMergesProvidersForTheTargetWithSeparators(t *testing.T) {
	r := NewRegistry()
	r.AddContextMenu("core", ContextEditor, func(ContextInfo) []MenuItem {
		return []MenuItem{CommandItem("cut"), CommandItem("copy")}
	})
	r.AddContextMenu("quiet", ContextEditor, func(ContextInfo) []MenuItem { return nil })
	r.AddContextMenu("tabs", ContextTab, func(ContextInfo) []MenuItem { return []MenuItem{CommandItem("close")} })
	r.AddContextMenu("spell", ContextEditor, func(ctx ContextInfo) []MenuItem {
		return []MenuItem{ActionItem("Fix "+ctx.Path, nil)}
	})
	if got, want := menuTitles(r.ContextMenu(ContextInfo{Target: ContextEditor, Path: "x"})), "cut copy - Fix x"; got != want {
		t.Fatalf("editor context = %q, want %q", got, want)
	}
	if got := menuTitles(r.ContextMenu(ContextInfo{Target: ContextTab})); got != "close" {
		t.Fatalf("tab context = %q", got)
	}
	if got := r.ContextMenu(ContextInfo{Target: ContextSidebar}); len(got) != 0 {
		t.Fatalf("sidebar context = %q", menuTitles(got))
	}
}

func TestFirstHoverProviderAndClickHandlerWin(t *testing.T) {
	r := NewRegistry()
	r.AddHoverProvider("a", func(Document, buffer.Pos) (Hover, bool) { return Hover{Title: "ignored"}, false })
	r.AddHoverProvider("b", func(Document, buffer.Pos) (Hover, bool) { return Hover{Title: "b"}, true })
	r.AddHoverProvider("c", func(Document, buffer.Pos) (Hover, bool) { return Hover{Title: "c"}, true })
	if h, ok := r.Hover(nil, buffer.Pos{}); !ok || h.Title != "b" {
		t.Fatalf("hover = %+v %v", h, ok)
	}
	var clicked []string
	r.AddClickHandler("a", func(ClickEvent) bool { clicked = append(clicked, "a"); return false })
	r.AddClickHandler("b", func(ClickEvent) bool { clicked = append(clicked, "b"); return true })
	r.AddClickHandler("c", func(ClickEvent) bool { clicked = append(clicked, "c"); return true })
	if !r.HandleClick(ClickEvent{}) || !slices.Equal(clicked, []string{"a", "b"}) {
		t.Fatalf("clicked = %v", clicked)
	}
}

func TestListenerDisablingItselfDuringNotificationDoesNotSkipOthers(t *testing.T) {
	r := NewRegistry()
	var seen []string
	r.AddDocumentListener("a", func(DocumentEvent) { seen = append(seen, "a") })
	r.AddDocumentListener("b", func(DocumentEvent) { panic("b") })
	r.AddDocumentListener("c", func(DocumentEvent) { seen = append(seen, "c") })
	r.AddDocumentListener("d", func(DocumentEvent) { seen = append(seen, "d") })
	r.NotifyDocument(DocumentEvent{})
	if !slices.Equal(seen, []string{"a", "c", "d"}) {
		t.Fatalf("first pass saw %v", seen)
	}
	seen = nil
	r.NotifyDocument(DocumentEvent{})
	if !slices.Equal(seen, []string{"a", "c", "d"}) {
		t.Fatalf("second pass saw %v", seen)
	}
}
