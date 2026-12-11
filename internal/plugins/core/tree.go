package core

import (
	"maps"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"mdoffice/internal/core/filename"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type treeRow struct {
	plugin.FileEntry
	depth    int
	expanded bool
}

type fileTree struct {
	p         *Plugin
	expanded  map[string]bool
	rows      []treeRow
	selected  int
	top       int
	height    int
	loaded    bool
	gen       int
	busy      bool
	state     atomic.Pointer[treeState]
	typed     string
	typedStop func()
	focused   bool
}

func (t *fileTree) FocusChanged(focused bool) { t.focused = focused }

func (p *Plugin) registerFileTree() {
	p.tree = &fileTree{p: p, expanded: map[string]bool{}}
	p.h.AddPanel(plugin.Panel{ID: sidebarPanel, Title: "Files", Icon: icons.Explorer, Dock: plugin.DockLeft, Order: 0, Component: p.tree})
	p.h.AddDocumentListener(func(e plugin.DocumentEvent) {
		switch e.Kind {
		case plugin.DocumentSaved, plugin.DocumentRenamed:
			p.tree.refresh()
		case plugin.DocumentOpened:
			p.tree.refresh()
			p.h.Post(p.tree.revealActive)
		case plugin.DocumentActivated:
			p.tree.reveal(e.Doc.Path())
		}
	})
	stop := make(chan struct{})
	go p.tree.watch(stop)
	p.h.AddQuitHook(func(done func()) {
		close(stop)
		done()
	})
	p.command("files.new-file", "New File in Folder…", "Files", func() { p.tree.promptCreate(false) })
	p.command("files.new-folder", "New Folder…", "Files", func() { p.tree.promptCreate(true) })
	p.h.AddCommand(plugin.Command{ID: "files.rename", Title: "Rename…", Category: "Files", Run: p.tree.promptRename,
		Preferred: func() bool { return !p.canRelocateActive() }})
	p.command("files.delete", "Delete…", "Files", p.tree.confirmDelete)
	p.command("files.restore", "Restore from Trash…", "Files", p.restoreFromTrash)
	p.command("files.refresh", "Refresh File Tree", "Files", p.tree.refresh)
	p.command("files.expand-all", "Expand All Folders", "Files", p.tree.expandAll)
	p.command("files.collapse-all", "Collapse All Folders", "Files", p.tree.collapseAll)
	p.h.AddCommand(plugin.Command{
		ID: "files.show-hidden", Title: "Show Hidden Files", Category: "Files",
		Keywords: []string{"dotfiles", "dot files", "dot folders", "hidden folders", "invisible"},
		Checked:  p.hiddenShown, Run: p.toggleHidden,
	})
	p.h.AddContextMenu(plugin.ContextSidebar, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		out := items("files.new-file", "files.new-folder", "files.restore")
		if ctx.Path != "" {
			target := ctx.Path
			out = append(out, plugin.Separator(), plugin.CommandItem("files.rename"))
			out = append(out, p.duplicateMenuItem(ctx)...)
			out = append(out, plugin.CommandItem("files.delete"),
				plugin.Separator(), plugin.ActionItem("Copy Path", func() { p.h.CopyText(target) }))
		}
		return append(out, plugin.Separator(), plugin.CommandItem("files.expand-all"), plugin.CommandItem("files.collapse-all"), plugin.CommandItem("files.show-hidden"), plugin.CommandItem("files.refresh"))
	})
}

const treeRefreshInterval = 2 * time.Second

type treeState struct {
	list     lister
	root     string
	expanded map[string]bool
	rows     []treeRow
	gen      int
}

func (t *fileTree) watch(stop <-chan struct{}) {
	tick := time.NewTicker(treeRefreshInterval)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
		}
		s := t.state.Load()
		if s == nil {
			continue
		}
		rows := listRows(s.list, s.root, s.expanded)
		if slices.Equal(rows, s.rows) {
			continue
		}
		t.p.h.Post(func() {
			if t.gen == s.gen && !t.busy {
				t.apply(rows)
			}
		})
	}
}

func (t *fileTree) publish() {
	t.state.Store(&treeState{list: t.p.h.DirLister(), root: t.p.h.VaultRoot(), expanded: maps.Clone(t.expanded), rows: t.rows, gen: t.gen})
}

type lister = func(dir string) ([]plugin.FileEntry, error)

func (t *fileTree) inBackground(expand func(list lister, expanded map[string]bool), build func(list lister, expanded map[string]bool) []treeRow, after func()) {
	t.busy = true
	gen, list, expanded := t.gen, t.p.h.DirLister(), maps.Clone(t.expanded)
	plugin.Async(t.p.h, func() ([]treeRow, error) {
		if expand != nil {
			expand(list, expanded)
		}
		return build(list, expanded), nil
	}, func(rows []treeRow, _ error) {
		t.busy = false
		if t.gen == gen {
			if expand != nil {
				t.expanded = expanded
			}
			t.apply(rows)
			t.p.h.Redraw()
		} else if expand != nil {
			maps.Copy(t.expanded, expanded)
			t.refresh()
			t.p.h.Redraw()
		}
		if after != nil {
			after()
		}
	})
}

func (t *fileTree) refresh() {
	t.gen++
	t.apply(listRows(t.p.h.DirLister(), t.p.h.VaultRoot(), t.expanded))
}

func (t *fileTree) apply(rows []treeRow) {
	t.loaded = true
	keep := ""
	if row, ok := t.current(); ok {
		keep = row.Path
	}
	t.rows = rows
	for i, row := range t.rows {
		if row.Path == keep {
			t.selected = i
		}
	}
	t.selected = min(max(0, t.selected), max(0, len(t.rows)-1))
	t.publish()
}

func listRows(list lister, root string, expanded map[string]bool) []treeRow {
	var rows []treeRow
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := list(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			open := e.IsDir && expanded[e.Path]
			rows = append(rows, treeRow{FileEntry: e, depth: depth, expanded: open})
			if open {
				walk(e.Path, depth+1)
			}
		}
	}
	walk(root, 0)
	return rows
}

func (t *fileTree) expandAll() {
	t.gen++
	root := t.p.h.VaultRoot()
	t.inBackground(func(list lister, expanded map[string]bool) {
		expandUnder(list, root, 0, expanded)
	}, func(list lister, expanded map[string]bool) []treeRow {
		return listRows(list, root, expanded)
	}, nil)
}

const expandAllDepth = 32

func expandUnder(list lister, dir string, depth int, expanded map[string]bool) {
	if depth >= expandAllDepth {
		return
	}
	entries, err := list(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir {
			expanded[e.Path] = true
			expandUnder(list, e.Path, depth+1, expanded)
		}
	}
}

func (t *fileTree) collapseAll() {
	keep := ""
	if row, ok := t.current(); ok {
		keep = row.Path
	}
	clear(t.expanded)
	t.refresh()
	root := t.p.h.VaultRoot()
	for keep != "" && keep != root && !t.listed(keep) {
		keep = path.Dir(keep)
	}
	t.select_(keep)
}

func (t *fileTree) listed(p string) bool {
	for _, row := range t.rows {
		if row.Path == p {
			return true
		}
	}
	return false
}

const typeToFindPause = time.Second

func typedLetter(e plugin.KeyEvent) (string, bool) {
	if e.Text == "" {
		return "", false
	}
	for _, r := range e.Text {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return strings.ToLower(e.Text), true
}

func (t *fileTree) typeToFind(text string) {
	if t.typedStop != nil {
		t.typedStop()
	}
	t.typedStop = t.p.h.After(typeToFindPause, t.stopTyping)
	from := t.selected
	switch next := t.typed + text; {
	case t.typed == "" || repeatsOne(next):
		t.typed = text
		from++
	default:
		t.typed = next
	}
	n := len(t.rows)
	for step := range n {
		i := ((from+step)%n + n) % n
		if strings.HasPrefix(strings.ToLower(t.rows[i].Name), t.typed) {
			t.selected = i
			t.scrollIntoView()
			t.p.h.SetStatusMessage("Go to file: " + t.typed)
			return
		}
	}
	t.p.h.SetStatusMessage("No file or folder starts with " + t.typed)
}

func repeatsOne(s string) bool {
	rs := []rune(s)
	for _, r := range rs[1:] {
		if r != rs[0] {
			return false
		}
	}
	return len(rs) > 1
}

func (t *fileTree) stopTyping() {
	if t.typed != "" {
		t.p.h.SetStatusMessage("")
	}
	t.typed, t.typedStop = "", nil
}

func (t *fileTree) current() (treeRow, bool) {
	if t.selected < 0 || t.selected >= len(t.rows) {
		return treeRow{}, false
	}
	return t.rows[t.selected], true
}

func (t *fileTree) reveal(file string) {
	root := t.p.h.VaultRoot()
	if file == "" || !strings.HasPrefix(file, root+"/") {
		return
	}
	for dir := path.Dir(file); dir != root && strings.HasPrefix(dir, root); dir = path.Dir(dir) {
		t.expanded[dir] = true
	}
	t.refresh()
	for i, row := range t.rows {
		if row.Path == file {
			t.selected = i
		}
	}
}

func (t *fileTree) revealActive() {
	if d := t.p.h.ActiveDocument(); d != nil && !d.Untitled() {
		t.reveal(d.Path())
	}
}

func (t *fileTree) targetDir() string {
	row, ok := t.current()
	switch {
	case !ok:
		return t.p.h.VaultRoot()
	case row.IsDir:
		return row.Path
	}
	return path.Dir(row.Path)
}

func (t *fileTree) activate(index int) {
	if index < 0 || index >= len(t.rows) {
		return
	}
	t.selected = index
	row := t.rows[index]
	if row.IsDir {
		t.expanded[row.Path] = !t.expanded[row.Path]
		t.refresh()
		return
	}
	_, err := t.p.h.OpenDocument(row.Path)
	t.p.fail("Open", err)
}

func (t *fileTree) promptCreate(folder bool) {
	dir := t.targetDir()
	title, placeholder := "New File", "note.md"
	if folder {
		title, placeholder = "New Folder", "folder"
	}
	where := t.p.h.RelPath(dir)
	if dir == t.p.h.VaultRoot() {
		where = "the top of the notes folder"
	}
	t.p.h.Prompt(plugin.PromptOptions{
		Title: title, Label: "Create in " + where, Placeholder: placeholder,
		Validate: func(value string) string {
			name := strings.TrimSpace(value)
			if name == "" {
				return "Enter a name"
			}
			if problem := filename.Unportable(name, entryKind(folder)); problem != "" {
				return problem
			}
			target := newEntryPath(dir, name, folder)
			if !t.p.inVault(target) {
				return outsideVault
			}
			if _, err := t.p.h.FS().Stat(target); err == nil {
				return path.Base(target) + " already exists"
			}
			return ""
		},
		OnAccept: func(value string) { t.create(newEntryPath(dir, strings.TrimSpace(value), folder), folder) },
	})
}

const outsideVault = "That would put it outside the notes folder"

func entryKind(folder bool) string {
	if folder {
		return "folder"
	}
	return "file"
}

func newEntryPath(dir, name string, folder bool) string {
	target := path.Join(dir, name)
	if !folder && path.Ext(target) == "" {
		target += ".md"
	}
	return target
}

func (t *fileTree) create(target string, folder bool) {
	if folder {
		t.p.fail("New folder", t.p.h.CreateFolder(target))
		t.expanded[target] = true
		t.refresh()
		t.select_(target)
		return
	}
	if err := t.p.h.CreateFile(target); err != nil {
		t.p.fail("New file", err)
		return
	}
	_, err := t.p.h.OpenDocument(target)
	t.p.fail("Open", err)
	t.reveal(target)
}

func (t *fileTree) promptRename() {
	row, ok := t.current()
	if !ok {
		return
	}
	t.p.h.Prompt(plugin.PromptOptions{
		Title: "Rename", Label: "New name for " + row.Name + ". Links to a note are updated.", Initial: row.Name,
		Validate: func(value string) string {
			name := strings.TrimSpace(value)
			switch {
			case name == "":
				return "Enter a name"
			case name == row.Name:
				return ""
			}
			if problem := filename.Unportable(name, entryKind(row.IsDir)); problem != "" {
				return problem
			}
			if !t.p.inVault(path.Join(path.Dir(row.Path), name)) {
				return outsideVault
			}
			if _, err := t.p.h.FS().Stat(path.Join(path.Dir(row.Path), name)); err == nil {
				return name + " already exists"
			}
			return ""
		},
		OnAccept: func(value string) {
			name := strings.TrimSpace(value)
			if name == row.Name {
				return
			}
			target := path.Join(path.Dir(row.Path), name)
			if !row.IsDir && t.renameByLinks(row.Path, target) {
				return
			}
			links, err := t.p.h.RenamePath(row.Path, target)
			if err != nil {
				t.p.fail("Rename", err)
				return
			}
			if t.expanded[row.Path] {
				delete(t.expanded, row.Path)
				t.expanded[target] = true
			}
			t.refresh()
			t.select_(target)
			message := "Renamed to " + name
			if links > 0 {
				message += ", updated " + plural(links, "link")
			}
			t.p.h.Toast(plugin.ToastSuccess, message)
		},
	})
}

func (t *fileTree) renameByLinks(from, to string) bool {
	req := plugin.SharedRenameRequest(t.p.h)
	*req = plugin.RenameRequest{From: from, To: to}
	t.p.h.RunCommand(plugin.CommandRenameNote)
	if !req.Done {
		return false
	}
	if req.Err != nil {
		t.p.fail("Rename", req.Err)
		return true
	}
	t.refresh()
	t.select_(to)
	return true
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return itoa(n) + " " + noun + "s"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for ; n > 0; n /= 10 {
		digits = string(rune('0'+n%10)) + digits
	}
	return digits
}

func (t *fileTree) select_(target string) {
	for i, row := range t.rows {
		if row.Path == target {
			t.selected = i
		}
	}
}

func (t *fileTree) confirmDelete() {
	row, ok := t.current()
	if !ok {
		return
	}
	what := row.Name
	if row.IsDir {
		what = "the folder " + row.Name + " and everything in it"
	}
	message := "Delete " + what + "? This cannot be undone."
	trash := t.p.inVault(row.Path)
	if trash {
		message = "Move " + what + " to the trash? Files: Restore from Trash brings it back."
	}
	t.p.h.Confirm(plugin.ConfirmOptions{
		Title: "Delete", Message: message,
		Buttons: []plugin.Button{{Label: "Delete", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(index int) {
			if index != 0 {
				return
			}
			if err := t.p.moveToTrash(row.Path); err != nil {
				t.p.fail("Delete", err)
			} else if trash {
				t.p.h.SetStatusMessage("Moved " + row.Name + " to the trash")
			}
			t.refresh()
		},
	})
}

func (t *fileTree) move(delta int) {
	if len(t.rows) == 0 {
		return
	}
	t.selected = min(max(0, t.selected+delta), len(t.rows)-1)
}

func (t *fileTree) HandleKey(e plugin.KeyEvent) bool {
	row, ok := t.current()
	if text, letter := typedLetter(e); letter && (e.Key != "space" || t.typed != "") {
		t.typeToFind(text)
		return true
	}
	if t.typedStop != nil {
		t.typedStop()
		t.stopTyping()
	}
	switch e.Key {
	case "up":
		t.move(-1)
	case "down":
		t.move(1)
	case "pgup":
		t.move(-max(1, t.height-1))
	case "pgdown":
		t.move(max(1, t.height-1))
	case "home":
		t.selected = 0
	case "end":
		t.selected = max(0, len(t.rows)-1)
	case "enter", "space":
		t.activate(t.selected)
	case "right":
		if ok && row.IsDir && !row.expanded {
			t.activate(t.selected)
		} else {
			t.move(1)
		}
	case "left":
		if ok && row.IsDir && row.expanded {
			t.activate(t.selected)
		} else {
			t.selectParent()
		}
	case "f2":
		t.promptRename()
	case "delete":
		t.confirmDelete()
	default:
		return false
	}
	return true
}

func (t *fileTree) selectParent() {
	row, ok := t.current()
	if !ok {
		return
	}
	t.select_(path.Dir(row.Path))
}

func (t *fileTree) HandleMouse(plugin.MouseEvent) bool { return false }

func (t *fileTree) scrollIntoView() {
	if t.selected < t.top {
		t.top = t.selected
	}
	if t.height > 0 && t.selected >= t.top+t.height {
		t.top = t.selected - t.height + 1
	}
	t.top = min(max(0, t.top), max(0, len(t.rows)-t.height))
}

func (t *fileTree) Draw(c draw.Canvas, focused bool) {
	if !t.loaded {
		t.refresh()
	}
	previous := t.height
	t.height = c.Height()
	if previous != t.height || focused {
		t.scrollIntoView()
	}
	t.top = min(max(0, t.top), max(0, len(t.rows)-t.height))
	surface := c.Style(theme.Sidebar)
	c.Clear(surface)
	if len(t.rows) == 0 {
		c.TextTruncated(1, 0, c.Width()-2, "This folder is empty", c.StyleOn(theme.TextMuted, theme.Sidebar))
	}
	bar := draw.Scrollbar{Total: len(t.rows), Visible: t.height, Offset: t.top}
	width := c.Width()
	if bar.Needed() {
		width--
		bar.Draw(c, draw.Rect{X: width, W: 1, H: t.height}, func(offset int) { t.top = offset })
	}
	active := ""
	if d := t.p.h.ActiveDocument(); d != nil {
		active = d.Path()
	}
	badges := t.p.h.TreeBadges()
	for y := 0; y < t.height && t.top+y < len(t.rows); y++ {
		t.drawRow(c, y, width, t.top+y, focused, active, badges)
	}
	c.OnMouse(draw.Rect{W: width, H: t.height}, t.mouse)
}

func (t *fileTree) drawRow(c draw.Canvas, y, width, index int, focused bool, active string, badges map[string]plugin.TreeBadge) {
	row := t.rows[index]
	ic := c.Icons()
	st := c.StyleOn(theme.SidebarItem, theme.Sidebar)
	if row.IsDir {
		st = c.StyleOn(theme.SidebarDirectory, theme.Sidebar)
	}
	switch {
	case index == t.selected && focused:
		st = c.Style(theme.SidebarItemSelected)
	case row.Path == active || index == t.selected:
		st = st.WithBG(c.Style(theme.CurrentLine).BG).With(draw.Bold)
	}
	c.Fill(draw.Rect{Y: y, W: width, H: 1}, st)
	x := 1 + row.depth*2
	glyph := ic.Glyph(ic.ForFile(row.Path))
	if row.IsDir {
		glyph = ic.Glyph(icons.Folder)
		if row.expanded {
			glyph = ic.Glyph(icons.FolderOpen)
		}
	}
	x += c.TextMax(x, y, max(0, width-x), glyph, st) + 1
	badge, marked := badges[row.Path]
	nameW := max(0, width-x-1)
	if marked {
		nameW = max(0, nameW-draw.TextWidth(badge.Letter)-1)
		mark := c.Style(badge.Role)
		mark.BG = st.BG
		c.TextMax(width-1-draw.TextWidth(badge.Letter), y, draw.TextWidth(badge.Letter), badge.Letter, mark)
		st.FG = mark.FG
	}
	c.TextMax(x, y, nameW, draw.TruncateName(row.Name, nameW, ic.Glyph(icons.Ellipsis)), st)
}

func (t *fileTree) mouse(e draw.MouseEvent) {
	index := t.top + e.Y
	switch e.Action {
	case draw.MouseWheel:
		t.top = min(max(0, t.top+3*e.WheelY), max(0, len(t.rows)-t.height))
	case draw.MousePress:
		inside := index >= 0 && index < len(t.rows)
		if inside {
			t.selected = index
		}
		switch e.Button {
		case draw.ButtonLeft:
			if inside {
				t.activate(index)
			}
		case draw.ButtonRight:
			info := plugin.ContextInfo{Target: plugin.ContextSidebar}
			if inside {
				info.Path, info.IsDir = t.rows[index].Path, t.rows[index].IsDir
			} else {
				t.selected = -1
			}
			t.p.h.ShowContextMenu(info, e.ScreenX, e.ScreenY)
		}
	}
}

func (p *Plugin) hiddenShown() bool {
	return p.h.Settings().Vault.HiddenShown(plugin.CodeFolder(p.h))
}

func (p *Plugin) toggleHidden() {
	show := !p.hiddenShown()
	err := p.h.UpdateSettings(func(s *settings.Settings) {
		s.Vault.ShowHidden = settings.HiddenHide
		if show {
			s.Vault.ShowHidden = settings.HiddenShow
		}
	})
	if err != nil {
		p.h.Toast(plugin.ToastError, "Could not save the setting: "+plugin.ErrorReason(err))
	}
	p.tree.refresh()
	if show {
		p.h.SetStatusMessage("Showing hidden files and folders (.git and ignored folders stay hidden)")
	} else {
		p.h.SetStatusMessage("Hidden files and folders are hidden")
	}
}
