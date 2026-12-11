package git

import (
	"path"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type group int

const (
	groupConflicts group = iota
	groupStaged
	groupChanges
	groupUntracked
	groupCompare
)

var groupTitles = map[group]string{
	groupConflicts: "Resolve Conflicts",
	groupStaged:    "Staged Changes",
	groupChanges:   "Changes",
	groupUntracked: "Untracked",
}

type row struct {
	header bool
	group  group
	count  int
	entry  gitstate.Entry
	at     int
}

type panel struct {
	p          *Plugin
	message    *widget.Input
	amend      bool
	onMessage  bool
	rows       []row
	selected   int
	top        int
	height     int
	collapsed  map[group]bool
	output     []string
	focused    bool
	listY      int
	width      int
	hoverRow   int
	reveal     bool
	lastBranch string
	onButtons  bool
	button     int
}

type panelButton struct {
	label string
	run   func()
}

func (k *panel) buttons(r *repoState) []panelButton {
	var out []panelButton
	if k.messageShown() {
		out = append(out, panelButton{k.commitLabel(r), k.commit}, panelButton{"Amend", k.toggleAmend})
	}
	return append(out, panelButton{"Branch", k.p.branchPicker}, panelButton{"Sync", k.p.sync}, panelButton{"Pull", k.p.pull}, panelButton{"Push", k.p.push})
}

func (k *panel) focusedButton(label string) bool {
	if !k.onButtons || !k.focused {
		return false
	}
	all := k.buttons(k.repo())
	return k.button >= 0 && k.button < len(all) && all[k.button].label == label
}

func (k *panel) cycle(forward bool) {
	zone := 2
	switch {
	case k.typing():
		zone = 0
	case k.onButtons:
		zone = 1
	}
	step := 1
	if !forward {
		step = 2
	}
	for range 3 {
		zone = (zone + step) % 3
		if zone == 0 && !k.messageShown() || zone == 2 && len(k.rows) == 0 {
			continue
		}
		break
	}
	k.onMessage, k.onButtons = zone == 0, zone == 1
	if k.onButtons {
		k.button = 0
	}
	if zone == 2 {
		k.selected = max(k.selected, 0)
	}
}

func (k *panel) buttonKey(e plugin.KeyEvent) bool {
	all := k.buttons(k.repo())
	switch e.Key {
	case "left":
		k.button = max(0, k.button-1)
	case "right":
		k.button = min(len(all)-1, k.button+1)
	case "enter", "space", " ":
		if k.button >= 0 && k.button < len(all) {
			all[k.button].run()
		}
	case "up":
		k.onButtons, k.onMessage = false, k.messageShown()
	case "down":
		k.onButtons = false
	case "esc":
		k.onButtons = false
	default:
		return false
	}
	return true
}

const panelHeaderRows = 3

func newPanel(p *Plugin) *panel {
	k := &panel{p: p, message: widget.NewInput(), collapsed: map[group]bool{}, onMessage: true, hoverRow: -1}
	k.message.Placeholder = "Message (enter to commit)"
	return k
}

func (k *panel) repo() *repoState { return k.p.current() }

func (k *panel) refresh() {
	r := k.repo()
	keep, keepGroup := "", group(-1)
	if k.selected >= 0 && k.selected < len(k.rows) {
		keep, keepGroup = k.rows[k.selected].entry.Path, k.rows[k.selected].group
	}
	k.rows = nil
	if r == nil || !r.loaded || r.repo == nil || r.repo.Bare() {
		k.selected = -1
		return
	}
	k.addCompare(r)
	k.addGroup(groupConflicts, r.status.Conflicts())
	k.addGroup(groupStaged, r.status.Staged())
	k.addGroup(groupChanges, r.status.Unstaged())
	k.addGroup(groupUntracked, r.status.Untracked())
	k.selected = -1
	for i, rw := range k.rows {
		if !rw.header && rw.entry.Path == keep && rw.group == keepGroup {
			k.selected = i
		}
	}
	if k.selected < 0 && len(k.rows) > 0 {
		k.selected = 0
		for i, rw := range k.rows {
			if !rw.header && (rw.entry.Path == keep || keep == "") {
				k.selected = i
				break
			}
		}
	}
	k.reveal = true
}

func (k *panel) addGroup(g group, entries []gitstate.Entry) {
	if len(entries) == 0 {
		return
	}
	k.rows = append(k.rows, row{header: true, group: g, count: len(entries)})
	if k.collapsed[g] {
		return
	}
	for _, e := range entries {
		k.rows = append(k.rows, row{group: g, entry: e})
	}
}

func (k *panel) focusMessage() {
	k.onMessage, k.onButtons = true, false
	if k.p.registered {
		k.p.h.ShowPanel(panelID)
		k.p.h.FocusPanel(panelID)
	}
}

func (k *panel) committed() {
	k.message.Clear()
	k.amend = false
	k.output = nil
}

func (k *panel) showOutput(text string) {
	k.output = nil
	for _, l := range strings.Split(strings.TrimSpace(text), "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			k.output = append(k.output, l)
		}
	}
	if len(k.output) > 6 {
		k.output = k.output[len(k.output)-6:]
	}
}

func (k *panel) FocusChanged(focused bool) { k.focused = focused }

func (k *panel) messageShown() bool { return !k.p.comparing() }

func (k *panel) typing() bool { return k.onMessage && k.messageShown() }

func (k *panel) HandlePaste(text string) bool {
	if k.typing() {
		return k.message.HandlePaste(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", " "), "\n", " "))
	}
	return false
}

func (k *panel) commit() {
	r, ok := k.p.requireWorkTree()
	if !ok {
		return
	}
	k.p.commit(r, k.message.Value(), k.amend)
}

func (k *panel) toggleAmend() {
	r := k.repo()
	k.amend = !k.amend
	if k.amend && strings.TrimSpace(k.message.Value()) == "" && r != nil && r.repo != nil {
		k.message.SetValue(firstLine(r.repo.LastMessage(contextBackground())))
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func (k *panel) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "ctrl+enter", "alt+enter":
		if !k.messageShown() {
			k.p.commitCommand(k.amend)
			return true
		}
		k.commit()
		return true
	case "tab", "shift+tab":
		k.cycle(e.Key == "tab")
		return true
	}
	if k.onButtons {
		return k.buttonKey(e)
	}
	if k.typing() {
		switch e.Key {
		case "enter":
			k.commit()
		case "down":
			if len(k.rows) > 0 {
				k.onMessage = false
				k.selected = max(k.selected, 0)
			}
		case "esc":
			if k.message.Value() == "" && len(k.output) == 0 {
				return false
			}
			if len(k.output) > 0 {
				k.output = nil
			} else {
				k.message.Clear()
			}
		default:
			return k.message.HandleKey(e)
		}
		return true
	}
	if k.compareKey(e) {
		return true
	}
	page := max(1, k.height-1)
	switch e.Key {
	case "up":
		if k.selected <= 0 && k.messageShown() {
			k.onMessage = true
			return true
		}
		k.move(-1)
	case "down":
		k.move(1)
	case "pgup":
		k.move(-page)
	case "pgdown":
		k.move(page)
	case "home", "ctrl+home":
		k.move(-len(k.rows))
	case "end", "ctrl+end":
		k.move(len(k.rows))
	case "enter":
		k.activate(k.selected)
	case "space", " ", "s", "+", "-", "u":
		k.stageToggle(k.selected)
	case "d", "delete":
		k.discard(k.selected)
	case "o":
		k.openFile(k.selected)
	case "left":
		k.collapse(k.selected, true)
	case "right":
		k.collapse(k.selected, false)
	case "esc":
		return false
	default:
		return false
	}
	return true
}

func (k *panel) move(delta int) {
	if len(k.rows) == 0 {
		return
	}
	k.selected = min(max(0, k.selected+delta), len(k.rows)-1)
	k.reveal = true
}

func (k *panel) rowAt(i int) (row, bool) {
	if i < 0 || i >= len(k.rows) {
		return row{}, false
	}
	return k.rows[i], true
}

func (k *panel) collapse(i int, collapsed bool) {
	rw, ok := k.rowAt(i)
	if !ok {
		return
	}
	if !rw.header {
		if collapsed {
			for j := i; j >= 0; j-- {
				if k.rows[j].header {
					k.selected = j
					break
				}
			}
		}
		return
	}
	k.collapsed[rw.group] = collapsed
	k.refresh()
	for j, r := range k.rows {
		if r.header && r.group == rw.group {
			k.selected = j
		}
	}
}

func (k *panel) activate(i int) {
	rw, ok := k.rowAt(i)
	if !ok {
		return
	}
	if rw.header {
		k.collapse(i, !k.collapsed[rw.group])
		return
	}
	r := k.repo()
	if rw.group == groupCompare {
		k.p.openFromList(k.p.compareList(r), rw.at)
		return
	}
	if rw.group == groupConflicts {
		k.openFile(i)
		return
	}
	entries := k.groupEntries(rw.group)
	for at, e := range entries {
		if e.Path == rw.entry.Path {
			k.p.openFromList(k.p.entryList(r, entries, rw.group == groupStaged), at)
			return
		}
	}
}

func (k *panel) openFile(i int) {
	rw, ok := k.rowAt(i)
	if !ok || rw.header {
		return
	}
	if rw.group == groupCompare {
		k.openCompared(rw)
		return
	}
	if rw.entry.WorkState() == gitstate.Deleted {
		k.p.h.Toast(plugin.ToastInfo, rw.entry.Path+" was deleted.")
		return
	}
	if _, err := k.p.h.OpenDocument(k.repo().repo.Abs(rw.entry.Path)); err != nil {
		k.p.h.Toast(plugin.ToastError, "Could not open "+rw.entry.Path+": "+plugin.ErrorReason(err))
		return
	}
	k.p.h.FocusEditor()
}

func (k *panel) groupEntries(g group) []gitstate.Entry {
	var out []gitstate.Entry
	for _, rw := range k.rows {
		if !rw.header && rw.group == g {
			out = append(out, rw.entry)
		}
	}
	if len(out) == 0 {
		if r := k.repo(); r != nil {
			switch g {
			case groupConflicts:
				out = r.status.Conflicts()
			case groupStaged:
				out = r.status.Staged()
			case groupChanges:
				out = r.status.Unstaged()
			case groupUntracked:
				out = r.status.Untracked()
			}
		}
	}
	return out
}

func entryPaths(entries []gitstate.Entry, withOrig bool) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Path)
		if withOrig && e.Orig != "" {
			out = append(out, e.Orig)
		}
	}
	return out
}

func (k *panel) targets(i int) (group, []gitstate.Entry, bool) {
	rw, ok := k.rowAt(i)
	if !ok || rw.group == groupCompare {
		return 0, nil, false
	}
	if rw.header {
		return rw.group, k.groupEntries(rw.group), true
	}
	return rw.group, []gitstate.Entry{rw.entry}, true
}

func (k *panel) stageToggle(i int) {
	g, entries, ok := k.targets(i)
	r := k.repo()
	if !ok || r == nil {
		return
	}
	if g == groupStaged {
		k.p.unstagePaths(r, entryPaths(entries, true)...)
		return
	}
	if g == groupConflicts {
		for _, e := range entries {
			if ds := k.p.docByRel(r, e.Path); ds != nil && len(gitstate.FindConflicts(snapshot(ds.doc.Buffer()))) > 0 {
				k.p.h.Toast(plugin.ToastWarn, e.Path+" still has conflict markers. Resolve them first.")
				return
			}
		}
	}
	k.p.saveRepoDocs(r)
	if g == groupConflicts {
		k.p.stageResolved(r, entryPaths(entries, false)...)
		return
	}
	k.p.stagePaths(r, entryPaths(entries, false)...)
}

func (k *panel) discard(i int) {
	g, entries, ok := k.targets(i)
	r := k.repo()
	if !ok || r == nil {
		return
	}
	if g == groupStaged {
		k.p.h.Toast(plugin.ToastInfo, "Staged changes are kept: unstage them first to discard.")
		return
	}
	k.p.discardEntries(r, entries)
}

func (p *Plugin) docByRel(r *repoState, rel string) *docState {
	for _, ds := range p.docs {
		if ds.repo == r && ds.rel == rel {
			return ds
		}
	}
	return nil
}

func (k *panel) Draw(c draw.Canvas, focused bool) {
	surface := c.Style(theme.Sidebar)
	c.Clear(surface)
	w, h := c.Size()
	k.width = w
	if w < 6 || h < 1 {
		return
	}
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	r := k.repo()
	if message := k.emptyMessage(r); message != nil {
		for y, line := range message {
			c.TextTruncated(1, y, w-2, line, muted)
		}
		return
	}
	y := 0
	if k.messageShown() {
		k.message.Draw(c.Sub(draw.Rect{X: 1, W: w - 2, H: 1}), focused && k.typing())
		c.OnMouse(draw.Rect{W: w, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress {
				k.onMessage, k.onButtons = true, false
			}
		})
		k.drawActions(c, 1, w, r)
		y = 2
	}
	k.drawBranch(c, y, w, r)
	y++
	y += k.drawOperation(c, y, w, r)
	for _, line := range k.output {
		if y >= h-1 {
			break
		}
		c.TextTruncated(1, y, w-2, line, c.StyleOn(theme.DiagError, theme.Sidebar))
		y++
	}
	k.listY = y
	footer := k.drawKeyFooter(c, y, w, h, muted)
	list := c.Sub(draw.Rect{Y: y, W: w, H: max(0, h-y-footer)})
	k.drawList(list, focused && !k.typing(), muted)
}

var panelKeyHints = []string{"Space stage", "D discard", "O open", "Alt+Enter commit", "Tab buttons"}

func (k *panel) keyHints() []string {
	if k.onButtons {
		return []string{"←→ choose", "Enter press", "Tab list"}
	}
	rw, ok := k.rowAt(k.selected)
	r := k.repo()
	if !ok || rw.group != groupCompare || r == nil || r.compare == nil {
		return panelKeyHints
	}
	scope := []string{"Committed changes only", "include uncommitted? U"}
	if r.compare.uncommitted {
		scope = []string{"Uncommitted included", "U committed only"}
	}
	return append(scope, "Enter changes", "O open", "X close")
}

func (k *panel) drawKeyFooter(c draw.Canvas, top, w, h int, muted draw.Style) int {
	room := 1
	if h-top >= 10 {
		room = 2
	}
	if h-top < 4 {
		return 0
	}
	lines := widget.HintLines(k.keyHints(), w-2, room)
	for i, line := range lines {
		c.TextTruncated(1, h-len(lines)+i, w-2, line, muted)
	}
	return len(lines)
}

func (k *panel) emptyMessage(r *repoState) []string {
	switch {
	case !k.p.client.Available():
		return []string{"git was not found on PATH.", "", "Install git to use", "source control."}
	case r == nil:
		return []string{"Not a git repository."}
	case r.opening || r.repo == nil:
		return []string{k.p.h.Icons().Label("Opening repository…")}
	case r.repo.Bare():
		return []string{"Bare repository:", "there is no working tree", "to show changes for."}
	case !r.loaded && r.failed != "":
		return []string{"git status failed:", r.failed}
	case !r.loaded:
		return []string{k.p.h.Icons().Label("Reading changes…")}
	}
	return nil
}

func (k *panel) summaryHint() string {
	n, over := gitstate.SummaryHint(k.message.Value())
	if n == 0 {
		return ""
	}
	if over {
		return itoa(n) + "/72 long"
	}
	return itoa(n) + "/72"
}

func (k *panel) commitLabel(r *repoState) string {
	label := "Commit"
	if k.amend {
		label = "Amend"
	}
	if r != nil && r.op == "Committing…" {
		label = "Committing…"
	}
	return label
}

func (k *panel) drawActions(c draw.Canvas, y, w int, r *repoState) {
	button := c.Style(theme.ButtonFocused)
	if k.onButtons && k.focused && !k.focusedButton(k.commitLabel(r)) {
		button = c.Style(theme.Button)
	}
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	label := " " + k.commitLabel(r) + " "
	bw := c.Text(1, y, label, button)
	c.OnMouse(draw.Rect{X: 1, Y: y, W: bw, H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			k.commit()
		}
	})
	box := "[ ]"
	if k.amend {
		box = "[" + c.Icon(icons.Check) + "]"
	}
	ax := 2 + bw
	amendStyle := c.StyleOn(theme.Text, theme.Sidebar)
	if k.focusedButton("Amend") {
		amendStyle = c.Style(theme.ButtonFocused)
	}
	aw := c.TextMax(ax, y, max(0, w-ax-1), box+" Amend", amendStyle)
	c.OnMouse(draw.Rect{X: ax, Y: y, W: aw, H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			k.toggleAmend()
		}
	})
	if hint := k.summaryHint(); hint != "" {
		st := muted
		if _, over := gitstate.SummaryHint(k.message.Value()); over {
			st = c.StyleOn(theme.DiagWarning, theme.Sidebar)
		}
		if hx := w - 1 - draw.TextWidth(hint); hx > ax+aw {
			c.Text(hx, y, hint, st)
		}
	}
}

func (k *panel) drawBranch(c draw.Canvas, y, w int, r *repoState) {
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	text := k.p.statusText()
	branchStyle := muted
	if k.focusedButton("Branch") {
		branchStyle = c.Style(theme.ButtonFocused)
	}
	tw := c.TextTruncated(1, y, max(0, w-2-len("Sync Pull Push ")), text, branchStyle)
	c.OnMouse(draw.Rect{X: 1, Y: y, W: tw, H: 1}, func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			k.p.branchPicker()
		}
	})
	actions := []struct {
		label string
		run   func()
	}{{"Sync", k.p.sync}, {"Pull", k.p.pull}, {"Push", k.p.push}}
	x := w - 1
	for i := len(actions) - 1; i >= 0; i-- {
		a := actions[i]
		x -= draw.TextWidth(a.label) + 1
		if x <= 1+tw {
			return
		}
		st := c.StyleOn(theme.MDLinkText, theme.Sidebar)
		if k.focusedButton(a.label) {
			st = c.Style(theme.ButtonFocused)
		}
		c.Text(x, y, a.label, st)
		run := a.run
		c.OnMouse(draw.Rect{X: x, Y: y, W: draw.TextWidth(a.label), H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				run()
			}
		})
	}
}

func (k *panel) clampScroll() {
	if k.reveal && k.selected >= 0 {
		if k.selected < k.top {
			k.top = k.selected
		}
		if k.selected >= k.top+k.height {
			k.top = k.selected - k.height + 1
		}
	}
	k.reveal = false
	k.top = min(max(0, k.top), max(0, len(k.rows)-k.height))
}

func (k *panel) drawList(c draw.Canvas, focused bool, muted draw.Style) {
	w, h := c.Size()
	k.height = h
	if h <= 0 {
		return
	}
	if len(k.rows) == 0 {
		c.TextTruncated(1, 0, w-2, "No changes.", muted)
		return
	}
	k.clampScroll()
	bar := draw.Scrollbar{Total: len(k.rows), Visible: h, Offset: k.top}
	width := w
	if bar.Needed() {
		width--
		bar.Draw(c, draw.Rect{X: width, W: 1, H: h}, func(offset int) { k.top = offset })
	}
	for y := 0; y < h && k.top+y < len(k.rows); y++ {
		k.drawRow(c, y, width, k.top+y, focused)
	}
	c.OnMouse(draw.Rect{W: width, H: h}, k.mouse)
}

func stateRole(s gitstate.FileState) theme.Role {
	switch s {
	case gitstate.Added:
		return roleAdded
	case gitstate.Untrack:
		return roleUntracked
	case gitstate.Deleted:
		return roleDeleted
	case gitstate.Conflicted:
		return roleConflict
	}
	return roleModified
}

func (k *panel) rowState(rw row) gitstate.FileState {
	switch rw.group {
	case groupStaged:
		return rw.entry.StagedState()
	case groupChanges:
		return rw.entry.WorkState()
	case groupUntracked:
		return gitstate.Untrack
	case groupCompare:
		return compareState(k.compareFile(rw))
	}
	return gitstate.Conflicted
}

func (k *panel) rowActions(rw row) []string {
	switch rw.group {
	case groupStaged:
		return []string{"-"}
	case groupConflicts:
		return []string{"+"}
	case groupCompare:
		return nil
	}
	return []string{k.p.h.Icons().Glyph(icons.Close), "+"}
}

func (k *panel) drawRow(c draw.Canvas, y, width, index int, focused bool) {
	rw := k.rows[index]
	st := c.StyleOn(theme.Text, theme.Sidebar)
	muted := c.StyleOn(theme.TextMuted, theme.Sidebar)
	selected := index == k.selected
	if selected && focused {
		st = c.Style(theme.SidebarItemSelected)
		muted = st
	} else if selected || index == k.hoverRow {
		bg := c.Style(theme.CurrentLine).BG
		st, muted = st.WithBG(bg), muted.WithBG(bg)
	}
	c.Fill(draw.Rect{Y: y, W: width, H: 1}, st)
	if rw.header {
		glyph := c.Icon(icons.ChevronDown)
		if k.collapsed[rw.group] {
			glyph = c.Icon(icons.ChevronRight)
		}
		x := 1 + c.TextMax(1, y, 2, glyph, muted) + 1
		x += c.TextMax(x, y, max(0, width-x-6), k.fitGroupTitle(rw.group, width-x-6), st.With(draw.Bold))
		count := itoa(rw.count)
		c.Text(width-1-draw.TextWidth(count), y, count, muted)
		if selected || index == k.hoverRow {
			k.drawRowActions(c, y, width-2-draw.TextWidth(count), rw, st)
		}
		return
	}
	state := k.rowState(rw)
	letter := state.Letter()
	letterStyle := c.StyleOn(stateRole(state), theme.Sidebar).WithBG(st.BG)
	if selected && focused {
		letterStyle = st
	}
	name := path.Base(rw.entry.Path)
	dir := path.Dir(rw.entry.Path)
	if dir == "." {
		dir = ""
	}
	if rw.entry.Orig != "" {
		name = path.Base(rw.entry.Orig) + " " + c.Icon(icons.ArrowRight) + " " + name
	}
	right := width - 3
	if stats := k.rowStats(rw); stats != "" && right-draw.TextWidth(stats)-1 > 3+draw.TextWidth(name) {
		right -= draw.TextWidth(stats) + 1
		c.Text(right+1, y, stats, muted)
	}
	x := 3
	nameStyle := st
	if state == gitstate.Deleted {
		nameStyle = nameStyle.With(draw.Strike)
	}
	x += c.TextMax(x, y, max(0, right-x), draw.TruncateName(name, max(0, right-x), c.Icon(icons.Ellipsis)), nameStyle)
	if dir != "" && x+2 < right {
		c.TextTruncated(x+1, y, max(0, right-x-1), draw.TruncatePath(dir, right-x-1, c.Icon(icons.Ellipsis)), muted)
	}
	c.Text(width-2, y, letter, letterStyle)
	if selected || index == k.hoverRow {
		k.drawRowActions(c, y, width-3, rw, st)
	}
}

func (k *panel) drawRowActions(c draw.Canvas, y, right int, rw row, st draw.Style) {
	actions := k.rowActions(rw)
	x := right
	for i := len(actions) - 1; i >= 0; i-- {
		x -= draw.TextWidth(actions[i]) + 1
		c.Text(x, y, " "+actions[i], st.With(draw.Bold))
	}
}

func (k *panel) actionAt(index, x int) int {
	rw, ok := k.rowAt(index)
	if !ok {
		return -1
	}
	right := k.listWidth() - 3
	if rw.header {
		right = k.listWidth() - 2 - draw.TextWidth(itoa(rw.count))
	}
	actions := k.rowActions(rw)
	for i := len(actions) - 1; i >= 0; i-- {
		right -= draw.TextWidth(actions[i]) + 1
		if x >= right && x <= right+draw.TextWidth(actions[i]) {
			return i
		}
	}
	return -1
}

func (k *panel) listWidth() int {
	if len(k.rows) > k.height {
		return k.width - 1
	}
	return k.width
}

func (k *panel) runAction(index, action int) {
	rw, _ := k.rowAt(index)
	actions := k.rowActions(rw)
	if action < 0 || action >= len(actions) {
		return
	}
	if actions[action] == "+" || actions[action] == "-" {
		k.stageToggle(index)
		return
	}
	k.discard(index)
}

func (k *panel) mouse(e draw.MouseEvent) {
	if e.Action == draw.MousePress {
		k.onButtons = false
	}
	index := k.top + e.Y
	switch e.Action {
	case draw.MouseWheel:
		k.top = min(max(0, k.top+3*e.WheelY), max(0, len(k.rows)-k.height))
	case draw.MouseLeave:
		k.hoverRow = -1
	case draw.MousePress:
		if index < 0 || index >= len(k.rows) {
			return
		}
		k.onMessage = false
		k.selected = index
		switch e.Button {
		case draw.ButtonLeft:
			if action := k.actionAt(index, e.X); action >= 0 {
				k.runAction(index, action)
				return
			}
			if k.rows[index].header {
				k.collapse(index, !k.collapsed[k.rows[index].group])
				return
			}
			if e.Clicks >= 2 {
				k.openFile(index)
				return
			}
			k.activate(index)
		case draw.ButtonRight:
			k.contextMenu(index, e.ScreenX, e.ScreenY)
		}
	default:
		if index >= 0 && index < len(k.rows) {
			k.hoverRow = index
		} else {
			k.hoverRow = -1
		}
	}
}

func (k *panel) contextMenu(index, x, y int) {
	if items := k.rowMenu(index); len(items) > 0 {
		k.p.h.PopupMenu(x, y, items)
	}
}

func (k *panel) rowMenu(index int) []plugin.MenuItem {
	rw, ok := k.rowAt(index)
	if !ok {
		return nil
	}
	if rw.group == groupCompare {
		return k.compareMenu(index, rw)
	}
	var items []plugin.MenuItem
	if !rw.header {
		items = append(items,
			plugin.ActionItem("Open Changes", func() { k.activate(index) }),
			plugin.ActionItem("Open File", func() { k.openFile(index) }),
			plugin.Separator(),
		)
	}
	if rw.group == groupStaged {
		items = append(items, plugin.ActionItem("Unstage", func() { k.stageToggle(index) }))
	} else {
		items = append(items, plugin.ActionItem("Stage", func() { k.stageToggle(index) }))
		if rw.group != groupConflicts {
			items = append(items, plugin.ActionItem("Discard Changes…", func() { k.discard(index) }))
		} else if !rw.header {
			r, rel := k.repo(), rw.entry.Path
			items = append(items,
				plugin.ActionItem("Keep Yours for Whole File", func() { k.p.acceptFileAt(r, rel, sideYours) }),
				plugin.ActionItem("Use Theirs for Whole File", func() { k.p.acceptFileAt(r, rel, sideTheirs) }),
			)
		}
	}
	if !rw.header {
		p := rw.entry.Path
		items = append(items, plugin.Separator(), plugin.ActionItem("Copy Path", func() { k.p.h.CopyText(p) }))
	}
	return items
}

func (k *panel) KeyMenu() (x, y int, items []plugin.MenuItem) {
	if k.typing() {
		return 0, 0, nil
	}
	return 1, k.listY + k.selected - k.top, k.rowMenu(k.selected)
}

func (k *panel) HandleMouse(plugin.MouseEvent) bool { return false }
