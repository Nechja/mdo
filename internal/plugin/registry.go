package plugin

import (
	"fmt"
	"path"
	"runtime/debug"
	"slices"
	"sort"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

type owned[T any] struct {
	owner string
	order int
	value T
}

type MenuGroup struct {
	Menu  string
	Group int
	Items []MenuItem
}

type IdleListener struct {
	Delay time.Duration
	Run   func()
}

type Failure struct {
	Plugin string
	Value  any
	Stack  string
}

func (f Failure) Error() string { return fmt.Sprintf("plugin %s panicked: %v", f.Plugin, f.Value) }

type Registry struct {
	plugins  []Plugin
	disabled map[string]bool
	failed   map[string]bool
	faults   map[string]bool
	sequence int
	onFail   func(Failure)

	commands        []owned[Command]
	commandIndex    map[string]int
	menus           []owned[MenuGroup]
	contextMenus    []owned[contextMenu]
	decorators      []owned[Decorator]
	interceptors    []owned[KeyInterceptor]
	pastes          []owned[PasteInterceptor]
	textInputs      []owned[TextInputObserver]
	hovers          []owned[HoverProvider]
	clicks          []owned[ClickHandler]
	documents       []owned[DocumentListener]
	cursors         []owned[CursorListener]
	themes          []owned[func(*theme.Theme)]
	settings        []owned[func(settings.Settings)]
	panels          []owned[Panel]
	views           []owned[ViewSpec]
	segments        []owned[StatusSegment]
	idles           []owned[IdleListener]
	vaults          []owned[func()]
	focuses         []owned[func(bool)]
	quitHooks       []owned[QuitHook]
	deactivateHooks map[string][]func()
	gutterClicks    []owned[GutterClickHandler]
	treeBadges      []owned[TreeDecorator]
	menuShown       []owned[menuCondition]
	folds           []owned[FoldProvider]
	docOptions      []owned[DocumentOptionsProvider]
	crumbs          []owned[BreadcrumbProvider]
	options         []PluginOptions

	decorationEpoch uint64
	drawing         int
	decorations     map[int]*docDecorations
	decoratedEpoch  uint64
}

type decorationKey struct {
	buf     *buffer.Buffer
	md      *markdown.Cache
	version uint64
	sel     buffer.Selection
	path    string
}

type docDecorations struct {
	key   decorationKey
	lines map[int]LineDecorations
}

const maxDecoratedDocs = 16

type contextMenu struct {
	target   ContextTarget
	provider ContextMenuProvider
}

func NewRegistry() *Registry {
	return &Registry{disabled: map[string]bool{}, failed: map[string]bool{}, faults: map[string]bool{}, commandIndex: map[string]int{}}
}

func (r *Registry) OnFailure(fn func(Failure)) { r.onFail = fn }

func (r *Registry) InvalidateDecorations() { r.decorationEpoch++ }

func (r *Registry) BeginDraw() { r.drawing++ }

func (r *Registry) EndDraw() { r.drawing = max(r.drawing-1, 0) }

func (r *Registry) Guard(owner string, fn func()) (ok bool) {
	if r.drawing == 0 {
		defer r.InvalidateDecorations()
	}
	return r.guard(owner, fn)
}

func (r *Registry) guard(owner string, fn func()) (ok bool) {
	if r.disabled[owner] {
		return false
	}
	defer func() {
		if v := recover(); v != nil {
			ok = false
			r.fail(Failure{Plugin: owner, Value: v, Stack: string(debug.Stack())})
		}
	}()
	if r.faults[owner] {
		delete(r.faults, owner)
		panic(InjectedFault)
	}
	fn()
	return true
}

const InjectedFault = "injected fault"

func (r *Registry) InjectFault(owner string) bool {
	if r.disabled[owner] || !r.Active(owner) {
		return false
	}
	r.faults[owner] = true
	return true
}

func (r *Registry) Active(owner string) bool {
	for _, p := range r.plugins {
		if p.Manifest().ID == owner {
			return !r.disabled[owner]
		}
	}
	return false
}

func (r *Registry) fail(f Failure) {
	if r.failed[f.Plugin] {
		return
	}
	r.failed[f.Plugin] = true
	r.InvalidateDecorations()
	r.Disable(f.Plugin)
	if r.onFail != nil {
		r.onFail(f)
	}
}

func (r *Registry) Disable(owner string) {
	r.disabled[owner] = true
	r.runDeactivateHooks(owner)
	r.commands = slices.DeleteFunc(r.commands, func(c owned[Command]) bool { return c.owner == owner })
	r.reindexCommands()
	r.menus = withoutOwner(r.menus, owner)
	r.contextMenus = withoutOwner(r.contextMenus, owner)
	r.decorators = slices.DeleteFunc(slices.Clone(r.decorators), func(o owned[Decorator]) bool { return o.owner == owner })
	r.InvalidateDecorations()
	r.interceptors = withoutOwner(r.interceptors, owner)
	r.pastes = withoutOwner(r.pastes, owner)
	r.textInputs = withoutOwner(r.textInputs, owner)
	r.hovers = withoutOwner(r.hovers, owner)
	r.clicks = withoutOwner(r.clicks, owner)
	r.documents = withoutOwner(r.documents, owner)
	r.cursors = withoutOwner(r.cursors, owner)
	r.themes = withoutOwner(r.themes, owner)
	r.settings = withoutOwner(r.settings, owner)
	r.panels = withoutOwner(r.panels, owner)
	r.views = withoutOwner(r.views, owner)
	r.segments = withoutOwner(r.segments, owner)
	r.idles = withoutOwner(r.idles, owner)
	r.vaults = withoutOwner(r.vaults, owner)
	r.focuses = withoutOwner(r.focuses, owner)
	r.quitHooks = withoutOwner(r.quitHooks, owner)
	r.gutterClicks = withoutOwner(r.gutterClicks, owner)
	r.treeBadges = withoutOwner(r.treeBadges, owner)
	r.menuShown = withoutOwner(r.menuShown, owner)
	r.folds = withoutOwner(r.folds, owner)
	r.docOptions = withoutOwner(r.docOptions, owner)
	r.crumbs = withoutOwner(r.crumbs, owner)
}

func withoutOwner[T any](list []owned[T], owner string) []owned[T] {
	return slices.DeleteFunc(list, func(o owned[T]) bool { return o.owner == owner })
}

func (r *Registry) Disabled(owner string) bool { return r.disabled[owner] }

func (r *Registry) Failed(owner string) bool { return r.failed[owner] }

func (r *Registry) Plugins() []Plugin { return slices.Clone(r.plugins) }

func (r *Registry) Activate(p Plugin, host Host) bool {
	id := p.Manifest().ID
	replaced := false
	for i, existing := range r.plugins {
		if existing.Manifest().ID == id {
			r.plugins[i] = p
			replaced = true
			break
		}
	}
	if !replaced {
		r.plugins = append(r.plugins, p)
	}
	delete(r.disabled, id)
	delete(r.failed, id)
	defer r.InvalidateDecorations()
	return r.Guard(id, func() { p.Activate(host) })
}

func (r *Registry) next() int {
	r.sequence++
	return r.sequence
}

func add[T any](r *Registry, list *[]owned[T], owner string, order int, value T) {
	*list = append(*list, owned[T]{owner: owner, order: order, value: value})
	r.InvalidateDecorations()
	_ = r.next()
}

func (r *Registry) reindexCommands() {
	r.commandIndex = map[string]int{}
	for i, c := range r.commands {
		r.commandIndex[c.value.ID] = i
	}
}

func (r *Registry) AddCommand(owner string, c Command) {
	if i, exists := r.commandIndex[c.ID]; exists {
		r.commands[i] = owned[Command]{owner: owner, value: c}
		return
	}
	r.commandIndex[c.ID] = len(r.commands)
	r.commands = append(r.commands, owned[Command]{owner: owner, value: c})
}

func (r *Registry) Command(id string) (Command, bool) {
	i, ok := r.commandIndex[id]
	if !ok {
		return Command{}, false
	}
	return r.commands[i].value, true
}

func (r *Registry) Commands() []Command {
	out := make([]Command, len(r.commands))
	for i, c := range r.commands {
		out[i] = c.value
	}
	return out
}

func (r *Registry) CommandEnabled(id string) bool {
	i, ok := r.commandIndex[id]
	if !ok {
		return false
	}
	c := r.commands[i]
	if c.value.Enabled == nil {
		return true
	}
	enabled := false
	r.Guard(c.owner, func() { enabled = c.value.Enabled() })
	return enabled
}

func (r *Registry) CommandReason(id string) string {
	i, ok := r.commandIndex[id]
	if !ok || r.commands[i].value.Reason == nil {
		return ""
	}
	c := r.commands[i]
	reason := ""
	r.Guard(c.owner, func() { reason = c.value.Reason() })
	return reason
}

func (r *Registry) CommandChecked(id string) bool {
	i, ok := r.commandIndex[id]
	if !ok || r.commands[i].value.Checked == nil {
		return false
	}
	c := r.commands[i]
	checked := false
	r.Guard(c.owner, func() { checked = c.value.Checked() })
	return checked
}

func (r *Registry) RunCommand(id string) bool {
	i, ok := r.commandIndex[id]
	if !ok {
		return false
	}
	c := r.commands[i]
	if c.value.Run == nil || !r.CommandEnabled(id) {
		return false
	}
	return r.Guard(c.owner, c.value.Run)
}

func (r *Registry) AddMenuItems(owner, menu string, group int, items ...MenuItem) {
	r.menus = append(r.menus, owned[MenuGroup]{owner: owner, order: r.next(), value: MenuGroup{Menu: menu, Group: group, Items: items}})
}

type menuCondition struct {
	menu    string
	visible func() bool
}

func (r *Registry) ShowMenuWhen(owner, menu string, visible func() bool) {
	add(r, &r.menuShown, owner, r.next(), menuCondition{menu: menu, visible: visible})
}

func (r *Registry) menuHidden(menu string) bool {
	for _, c := range r.menuShown {
		if c.value.menu != menu {
			continue
		}
		shown := false
		r.Guard(c.owner, func() { shown = c.value.visible() })
		if !shown {
			return true
		}
	}
	return false
}

func (r *Registry) MenuTitles() []string {
	titles := slices.Clone(StandardMenus)
	help := titles[len(titles)-1]
	titles = titles[:len(titles)-1]
	type mention struct {
		order int
		menu  string
	}
	var mentions []mention
	for _, m := range r.menus {
		mentions = append(mentions, mention{m.order, m.value.Menu})
	}
	for _, c := range r.menuShown {
		mentions = append(mentions, mention{c.order, c.value.menu})
	}
	slices.SortStableFunc(mentions, func(a, b mention) int { return a.order - b.order })
	for _, m := range mentions {
		if !slices.Contains(titles, m.menu) && m.menu != help {
			titles = append(titles, m.menu)
		}
	}
	titles = append(titles, help)
	return slices.DeleteFunc(titles, func(t string) bool { return len(r.MenuGroups(t)) == 0 || r.menuHidden(t) })
}

func (r *Registry) MenuGroups(menu string) []MenuGroup {
	var groups []owned[MenuGroup]
	for _, m := range r.menus {
		if m.value.Menu == menu && len(m.value.Items) > 0 {
			groups = append(groups, m)
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].value.Group != groups[j].value.Group {
			return groups[i].value.Group < groups[j].value.Group
		}
		return groups[i].order < groups[j].order
	})
	out := make([]MenuGroup, len(groups))
	for i, g := range groups {
		out[i] = g.value
	}
	return out
}

func (r *Registry) MenuItems(menu string) []MenuItem {
	var items []MenuItem
	last, started := 0, false
	for _, g := range r.MenuGroups(menu) {
		if started && g.Group != last {
			items = append(items, Separator())
		}
		items = append(items, g.Items...)
		last, started = g.Group, true
	}
	return items
}

func (r *Registry) AddContextMenu(owner string, target ContextTarget, provider ContextMenuProvider) {
	add(r, &r.contextMenus, owner, 0, contextMenu{target: target, provider: provider})
}

func (r *Registry) ContextMenu(ctx ContextInfo) []MenuItem {
	var primary, regular [][]MenuItem
	for _, c := range slices.Clone(r.contextMenus) {
		if c.value.target != ctx.Target {
			continue
		}
		var contributed []MenuItem
		r.Guard(c.owner, func() { contributed = c.value.provider(ctx) })
		if len(contributed) == 0 {
			continue
		}
		if hasPrimaryItem(contributed) {
			primary = append(primary, contributed)
		} else {
			regular = append(regular, contributed)
		}
	}
	var items []MenuItem
	for _, group := range append(primary, regular...) {
		if len(items) > 0 {
			items = append(items, Separator())
		}
		items = append(items, group...)
	}
	return items
}

func hasPrimaryItem(items []MenuItem) bool {
	for _, item := range items {
		if item.Primary {
			return true
		}
	}
	return false
}

func (r *Registry) AddDecorator(owner string, d Decorator) { add(r, &r.decorators, owner, 0, d) }

func (r *Registry) Decorate(d Document, line int) LineDecorations {
	if d == nil || d.Buffer() == nil {
		return r.decorate(d, line)
	}
	lines := r.decoratedLines(d)
	if got, ok := lines[line]; ok {
		return got
	}
	epoch := r.decorationEpoch
	all := r.decorate(d, line)
	if r.decorationEpoch == epoch {
		lines[line] = all
	}
	return all
}

func (r *Registry) decoratedLines(d Document) map[int]LineDecorations {
	if r.decorations == nil || r.decoratedEpoch != r.decorationEpoch || len(r.decorations) > maxDecoratedDocs {
		r.decorations = map[int]*docDecorations{}
		r.decoratedEpoch = r.decorationEpoch
	}
	buf := d.Buffer()
	key := decorationKey{buf: buf, md: d.Markdown(), version: buf.Version(), sel: buf.Selection(), path: d.Path()}
	cached := r.decorations[d.ID()]
	if cached == nil || cached.key != key {
		cached = &docDecorations{key: key, lines: map[int]LineDecorations{}}
		r.decorations[d.ID()] = cached
	}
	return cached.lines
}

func (r *Registry) decorate(d Document, line int) LineDecorations {
	var all LineDecorations
	for _, dec := range r.decorators {
		r.guard(dec.owner, func() {
			got := dec.value(d, line)
			for i := range got.Blocks {
				got.Blocks[i] = r.guardBlock(dec.owner, got.Blocks[i])
			}
			all.Merge(got)
		})
	}
	return all
}

func (r *Registry) guardBlock(owner string, b Block) Block {
	if rows := b.Rows; rows != nil {
		b.Rows = func(width int) int {
			n := b.Height
			r.guard(owner, func() { n = rows(width) })
			return n
		}
	}
	if paint := b.Draw; paint != nil {
		b.Draw = func(c draw.Canvas, firstRow int) { r.guard(owner, func() { paint(c, firstRow) }) }
	}
	if mouse := b.Mouse; mouse != nil {
		b.Mouse = func(e MouseEvent, row int) bool {
			handled := false
			r.Guard(owner, func() { handled = mouse(e, row) })
			return handled
		}
	}
	return b
}

func (r *Registry) AddFoldProvider(owner string, p FoldProvider) { add(r, &r.folds, owner, 0, p) }

func (r *Registry) AddDocumentOptions(owner string, p DocumentOptionsProvider) {
	add(r, &r.docOptions, owner, 0, p)
}

func (r *Registry) DocumentOptions(d Document) DocumentOptions {
	var all DocumentOptions
	for _, p := range r.docOptions {
		r.Guard(p.owner, func() {
			if o, ok := p.value(d); ok {
				all.NoWrap = all.NoWrap || o.NoWrap
				all.LineNumbers = all.LineNumbers || o.LineNumbers
				all.IndentGuides = all.IndentGuides || o.IndentGuides
				all.StickyScroll = all.StickyScroll || o.StickyScroll
			}
		})
	}
	return all
}

func (r *Registry) AddBreadcrumbProvider(owner string, p BreadcrumbProvider) {
	add(r, &r.crumbs, owner, 0, p)
}

func (r *Registry) Breadcrumbs(d Document, pos buffer.Pos) []Crumb {
	var all []Crumb
	for _, p := range r.crumbs {
		r.Guard(p.owner, func() {
			for _, c := range p.value(d, pos) {
				if run := c.Run; run != nil {
					owner := p.owner
					c.Run = func() { r.Guard(owner, run) }
				}
				all = append(all, c)
			}
		})
	}
	return all
}

func (r *Registry) HasFoldProviders() bool { return len(r.folds) > 0 }

func (r *Registry) Folds(d Document) []FoldRange {
	var all []FoldRange
	for _, p := range slices.Clone(r.folds) {
		r.Guard(p.owner, func() {
			for _, f := range p.value(d) {
				if f.End > f.Start && f.Start >= 0 {
					all = append(all, f)
				}
			}
		})
	}
	slices.SortStableFunc(all, func(a, b FoldRange) int { return a.Start - b.Start })
	return slices.CompactFunc(all, func(a, b FoldRange) bool { return a.Start == b.Start })
}

func (r *Registry) HasDecorators() bool { return len(r.decorators) > 0 }

func (r *Registry) AddKeyInterceptor(owner string, priority int, k KeyInterceptor) {
	r.interceptors = append(r.interceptors, owned[KeyInterceptor]{owner: owner, order: priority, value: k})
	sort.SliceStable(r.interceptors, func(i, j int) bool { return r.interceptors[i].order > r.interceptors[j].order })
}

func (r *Registry) InterceptKey(d Document, e KeyEvent) bool {
	for _, k := range slices.Clone(r.interceptors) {
		consumed := false
		r.Guard(k.owner, func() { consumed = k.value(d, e) })
		if consumed {
			return true
		}
	}
	return false
}

func (r *Registry) AddTextInputObserver(owner string, o TextInputObserver) {
	add(r, &r.textInputs, owner, 0, o)
}

func (r *Registry) NotifyTextInput(d Document, text string) {
	for _, o := range slices.Clone(r.textInputs) {
		r.Guard(o.owner, func() { o.value(d, text) })
	}
}

func (r *Registry) AddHoverProvider(owner string, p HoverProvider) { add(r, &r.hovers, owner, 0, p) }

func (r *Registry) Hover(d Document, pos buffer.Pos) (Hover, bool) {
	for _, p := range slices.Clone(r.hovers) {
		var hover Hover
		found := false
		r.Guard(p.owner, func() { hover, found = p.value(d, pos) })
		if found {
			return hover, true
		}
	}
	return Hover{}, false
}

func (r *Registry) AddClickHandler(owner string, c ClickHandler) { add(r, &r.clicks, owner, 0, c) }

func (r *Registry) HandleClick(e ClickEvent) bool {
	for _, c := range slices.Clone(r.clicks) {
		consumed := false
		r.Guard(c.owner, func() { consumed = c.value(e) })
		if consumed {
			return true
		}
	}
	return false
}

func (r *Registry) AddDocumentListener(owner string, l DocumentListener) {
	add(r, &r.documents, owner, 0, l)
}

func (r *Registry) NotifyDocument(e DocumentEvent) {
	defer r.InvalidateDecorations()
	for _, l := range slices.Clone(r.documents) {
		r.Guard(l.owner, func() { l.value(e) })
	}
}

func (r *Registry) AddCursorListener(owner string, l CursorListener) { add(r, &r.cursors, owner, 0, l) }

func (r *Registry) NotifyCursor(d Document) {
	defer r.InvalidateDecorations()
	for _, l := range slices.Clone(r.cursors) {
		r.Guard(l.owner, func() { l.value(d) })
	}
}

func (r *Registry) AddThemeListener(owner string, l func(*theme.Theme)) {
	add(r, &r.themes, owner, 0, l)
}

func (r *Registry) NotifyTheme(t *theme.Theme) {
	defer r.InvalidateDecorations()
	for _, l := range slices.Clone(r.themes) {
		r.Guard(l.owner, func() { l.value(t) })
	}
}

func (r *Registry) AddSettingsListener(owner string, l func(settings.Settings)) {
	add(r, &r.settings, owner, 0, l)
}

func (r *Registry) NotifySettings(s settings.Settings) {
	defer r.InvalidateDecorations()
	for _, l := range slices.Clone(r.settings) {
		r.Guard(l.owner, func() { l.value(s) })
	}
}

func (r *Registry) AddPanel(owner string, p Panel) {
	r.panels = append(r.panels, owned[Panel]{owner: owner, order: r.next(), value: p})
}

func (r *Registry) Panels(dock Dock) []Panel {
	var docked []owned[Panel]
	for _, p := range r.panels {
		if p.value.Dock == dock {
			docked = append(docked, p)
		}
	}
	sort.SliceStable(docked, func(i, j int) bool {
		if docked[i].value.Order != docked[j].value.Order {
			return docked[i].value.Order < docked[j].value.Order
		}
		return docked[i].order < docked[j].order
	})
	out := make([]Panel, len(docked))
	for i, p := range docked {
		out[i] = p.value
	}
	return out
}

func (r *Registry) Panel(id string) (Panel, bool) {
	for _, p := range r.panels {
		if p.value.ID == id {
			return p.value, true
		}
	}
	return Panel{}, false
}

func (r *Registry) PanelOwner(id string) string {
	for _, p := range r.panels {
		if p.value.ID == id {
			return p.owner
		}
	}
	return ""
}

func (r *Registry) AddView(owner string, v ViewSpec) { add(r, &r.views, owner, 0, v) }

func (r *Registry) Views() []ViewSpec {
	out := make([]ViewSpec, len(r.views))
	for i, v := range r.views {
		out[i] = v.value
	}
	return out
}

func (r *Registry) View(id string) (spec ViewSpec, owner string, ok bool) {
	for _, v := range r.views {
		if v.value.ID == id {
			return v.value, v.owner, true
		}
	}
	return ViewSpec{}, "", false
}

func (r *Registry) AddStatusSegment(owner string, s StatusSegment) {
	r.segments = append(r.segments, owned[StatusSegment]{owner: owner, order: r.next(), value: s})
}

type OwnedSegment struct {
	Owner   string
	Segment StatusSegment
}

func (r *Registry) StatusSegments(side Side) []OwnedSegment {
	var list []owned[StatusSegment]
	for _, s := range r.segments {
		if s.value.Side == side {
			list = append(list, s)
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].value.Priority != list[j].value.Priority {
			return list[i].value.Priority > list[j].value.Priority
		}
		return list[i].order < list[j].order
	})
	out := make([]OwnedSegment, len(list))
	for i, s := range list {
		out[i] = OwnedSegment{Owner: s.owner, Segment: s.value}
	}
	return out
}

func (r *Registry) AddIdleListener(owner string, delay time.Duration, l func()) {
	add(r, &r.idles, owner, 0, IdleListener{Delay: delay, Run: l})
}

type OwnedIdle struct {
	Owner    string
	Listener IdleListener
}

func (r *Registry) IdleListeners() []OwnedIdle {
	out := make([]OwnedIdle, len(r.idles))
	for i, l := range r.idles {
		out[i] = OwnedIdle{Owner: l.owner, Listener: l.value}
	}
	return out
}

func (r *Registry) AddVaultListener(owner string, l func()) { add(r, &r.vaults, owner, 0, l) }

func (r *Registry) NotifyVault() {
	defer r.InvalidateDecorations()
	for _, l := range slices.Clone(r.vaults) {
		r.Guard(l.owner, l.value)
	}
}

func (r *Registry) AddFocusListener(owner string, l func(focused bool)) {
	add(r, &r.focuses, owner, 0, l)
}

func (r *Registry) NotifyFocus(focused bool) {
	defer r.InvalidateDecorations()
	for _, l := range slices.Clone(r.focuses) {
		r.Guard(l.owner, func() { l.value(focused) })
	}
}

func (r *Registry) AddQuitHook(owner string, h QuitHook) { add(r, &r.quitHooks, owner, 0, h) }

func (r *Registry) AddDeactivateHook(owner string, h func()) {
	if r.deactivateHooks == nil {
		r.deactivateHooks = map[string][]func(){}
	}
	r.deactivateHooks[owner] = append(r.deactivateHooks[owner], h)
}

func (r *Registry) runDeactivateHooks(owner string) {
	hooks := r.deactivateHooks[owner]
	delete(r.deactivateHooks, owner)
	for _, h := range hooks {
		func() {
			defer func() { recover() }()
			h()
		}()
	}
}

type OwnedQuitHook struct {
	Owner string
	Hook  QuitHook
}

func (r *Registry) QuitHooks() []OwnedQuitHook {
	out := make([]OwnedQuitHook, len(r.quitHooks))
	for i, h := range r.quitHooks {
		out[i] = OwnedQuitHook{Owner: h.owner, Hook: h.value}
	}
	return out
}

func (r *Registry) AddGutterClickHandler(owner string, h GutterClickHandler) {
	add(r, &r.gutterClicks, owner, 0, h)
}

func (r *Registry) HandleGutterClick(c GutterClick) bool {
	for _, h := range slices.Clone(r.gutterClicks) {
		handled := false
		r.Guard(h.owner, func() { handled = h.value(c) })
		if handled {
			return true
		}
	}
	return false
}

func (r *Registry) AddTreeDecorator(owner string, d TreeDecorator) {
	add(r, &r.treeBadges, owner, 0, d)
}

func (r *Registry) TreeBadges() map[string]TreeBadge {
	if len(r.treeBadges) == 0 {
		return nil
	}
	out := map[string]TreeBadge{}
	for _, d := range slices.Clone(r.treeBadges) {
		r.Guard(d.owner, func() {
			for p, b := range d.value() {
				if _, taken := out[p]; !taken {
					out[p] = b
				}
			}
		})
	}
	files := make([]string, 0, len(out))
	for p := range out {
		files = append(files, p)
	}
	slices.Sort(files)
	for _, p := range files {
		for dir := path.Dir(p); dir != "/" && dir != "." && dir != p; dir = path.Dir(dir) {
			if _, taken := out[dir]; taken {
				break
			}
			out[dir] = TreeBadge{Letter: "•", Role: out[p].Role, Folder: true}
		}
	}
	return out
}
