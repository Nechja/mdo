package ui

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/filename"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/keys"
)

var (
	errNotOpen         = errors.New("document is not open")
	errUnknownView     = errors.New("unknown document view")
	errViewUnavailable = errors.New("this view is not available here")
	errEditHeld        = errors.New("an edit is still open in the view: the new text is offered once it is done")
)

func (m *Model) workspaceEvent(e app.Event) {
	m.dirty = true
	switch e.Kind {
	case app.DocOpened:
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentOpened, Doc: e.Doc})
	case app.DocChanged:
		m.lastEdit = m.now()
		m.scheduleAutosave()
		m.scheduleHotExit()
		if t := m.tabOf(e.Doc); t != nil && t.view != nil {
			view := t.view
			m.registry.Guard(t.viewOwner, func() { view.DocumentChanged(e.Change) })
		}
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentChanged, Doc: e.Doc, Change: e.Change})
	case app.DocSaved:
		delete(m.autosaveErrors, e.Doc.ID())
		delete(m.unwritable, path.Dir(e.Doc.Path()))
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentSaved, Doc: e.Doc, Autosaved: e.Autosaved})
	case app.DocClosed:
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentClosed, Doc: e.Doc})
	case app.DocRenamed:
		m.registry.NotifyDocument(plugin.DocumentEvent{Kind: plugin.DocumentRenamed, Doc: e.Doc})
	}
}

func (m *Model) dropClosedTabs() {
	for i := len(m.tabs) - 1; i >= 0; i-- {
		t := m.tabs[i]
		if !t.welcome && m.workspace.Document(t.doc.ID()) == nil {
			if closer, ok := t.view.(plugin.Closer); ok {
				m.registry.Guard(t.viewOwner, closer.Close)
			}
			t.ed.Close()
			m.tabs = append(m.tabs[:i], m.tabs[i+1:]...)
			if m.active > i {
				m.active--
			}
		}
	}
	if len(m.tabs) == 0 {
		m.active = -1
		m.showWelcome()
		return
	}
	if m.active >= len(m.tabs) {
		m.active = len(m.tabs) - 1
	}
	m.activateCurrent()
}

func (m *Model) saveTab(t *tab, then func()) error {
	if t.welcome {
		return nil
	}
	if t.doc.Virtual() != "" {
		m.setStatus(t.doc.Name() + " is a read-only view and has nothing to save")
		return buffer.ErrReadOnly
	}
	if t.doc.Untitled() {
		m.promptSaveAs(t, then)
		return app.ErrUntitled
	}
	if m.unresolved(t.doc) > 0 {
		m.confirmConflictSave(t, then)
		return errUnresolvedConflict
	}
	if err := m.workspace.Save(t.doc); err != nil {
		if errors.Is(err, app.ErrChangedOnDisk) {
			m.promptExternalChange(t.doc)
			return err
		}
		if errors.Is(err, app.ErrNotKept) {
			m.confirmUnkeptOverwrite(t.doc, t.doc.Name(), func() { _ = m.saveTab(t, then) })
			return err
		}
		if m.folderUnwritable(t.doc, err) {
			m.toastUnwritable(t.doc)
			return err
		}
		m.toast(plugin.ToastError, "Could not save "+t.doc.Name()+": "+m.pathProblem(err, t.doc.Name())+m.saveElsewhereHint())
		return err
	}
	m.setStatus("Saved " + t.doc.Name())
	m.rememberRecent(t.doc.Path())
	if then != nil {
		then()
	}
	return nil
}

var errUnresolvedConflict = errors.New("the note has an unresolved conflict")

func (m *Model) confirmUnkeptOverwrite(d *app.Document, name string, retry func()) {
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Earlier version not kept",
		Message: "MDO could not keep the copy of " + name + " that is on disk in its history first. Saving now replaces that text for good. Save anyway?",
		Buttons: []plugin.Button{{Label: "Cancel", Default: true}, {Label: "Save Anyway", Danger: true}},
		OnChoice: func(i int) {
			if i == 1 {
				m.workspace.OverwriteUnkept(d)
				retry()
			}
		},
	})
}

func (m *Model) saveTabAs(t *tab, path string) error {
	if t.doc.Virtual() != "" {
		return m.saveVirtualCopy(t, path)
	}
	if err := m.workspace.SaveAs(t.doc, path); err != nil {
		if errors.Is(err, app.ErrNotKept) {
			m.confirmUnkeptOverwrite(t.doc, m.workspace.Rel(path), func() { _ = m.saveTabAs(t, path) })
			return err
		}
		m.toast(plugin.ToastError, "Could not save "+m.workspace.Rel(path)+": "+m.pathProblem(err, m.workspace.Rel(path)))
		return err
	}
	m.setStatus("Saved " + t.doc.Name())
	m.rememberRecent(t.doc.Path())
	m.noteOutsideVault(t.doc.Path(), "Saved")
	return nil
}

func (m *Model) saveVirtualCopy(t *tab, path string) error {
	if err := m.workspace.SaveCopy(t.doc, path); err != nil {
		if errors.Is(err, app.ErrNotKept) {
			m.confirmUnkeptOverwrite(t.doc, m.workspace.Rel(path), func() { _ = m.saveVirtualCopy(t, path) })
			return err
		}
		m.toast(plugin.ToastError, "Could not save "+m.workspace.Rel(path)+": "+m.pathProblem(err, m.workspace.Rel(path)))
		return err
	}
	if _, err := m.openPath(path); err != nil {
		m.toast(plugin.ToastError, "Saved "+m.workspace.Rel(path)+" but could not open it: "+m.pathProblem(err, m.workspace.Rel(path)))
		return err
	}
	m.setStatus("Saved a copy of " + t.doc.Name() + " as " + m.workspace.Rel(path))
	m.noteOutsideVault(path, "Saved")
	return nil
}

func (m *Model) noteOutsideVault(path, verb string) {
	if path == "" || m.workspace.Rel(path) != path {
		return
	}
	m.toast(plugin.ToastInfo, verb+" outside the notes folder: "+path)
}

var friendlyFileErrors = []struct {
	err  error
	text string
}{
	{app.ErrIsDirectory, "it is a folder"},
	{app.ErrBinaryFile, "it is not a text file"},
	{app.ErrFileTooBig, "it is larger than 64 MiB"},
	{app.ErrNotRegular, "it is a device or pipe, not a file"},
}

func (m *Model) pathProblem(err error, shown string) string {
	for _, f := range friendlyFileErrors {
		if errors.Is(err, f.err) {
			return f.text
		}
	}
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		return err.Error()
	}
	reason := pathErr.Err.Error()
	if where := m.workspace.Rel(filepath.ToSlash(pathErr.Path)); where != "" && where != shown {
		reason += " (" + where + ")"
	}
	return reason
}

func (m *Model) saveElsewhereHint() string {
	if keys := m.shownKeys("file.save-as"); keys != "" {
		return ". Save As (" + keys + ") can write it somewhere else."
	}
	return ". Save As can write it somewhere else."
}

func (m *Model) promptSaveAs(t *tab, then func()) {
	title := suggestedFileName(t.doc.Buffer(), t.doc.Name())
	if t.doc.Virtual() != "" {
		title = suggestedFileName(t.doc.Buffer(), "copy")
	}
	ext := saveExtension(t.doc.Markdown().Language())
	initial := title + ext
	switch {
	case t.doc.Virtual() == "" && !t.doc.Untitled():
		initial = m.workspace.Rel(t.doc.Path())
	case sourceCode(t.doc.Markdown().Language()):
		initial = path.Join(m.lastSaveFolder, t.doc.Name()+ext)
	default:
		if last, ok := m.lastFolderSaveName(title); ok {
			initial = last + ext
		} else if docs, ok := m.docsSaveName(t, title); ok {
			initial = docs + ext
		}
	}
	m.prompt(shellOwner, plugin.PromptOptions{
		Title:    "Save As",
		Label:    "File name, relative to the " + m.rootNoun() + ". Tab completes folders.",
		Initial:  initial,
		Validate: validateFileName,
		Complete: m.completePath,
		OnAccept: func(value string) {
			m.saveAsChecked(t, m.absPath(withExtension(strings.TrimSpace(value), ext)), then)
		},
	})
}

func (m *Model) rootNoun() string {
	if m.workspace.Root() != "" && m.folderFacts().code {
		return "project"
	}
	return "notes folder"
}

func validateFileName(value string) string {
	value = strings.TrimSpace(value)
	switch {
	case value == "":
		return "Enter a file name"
	case strings.HasSuffix(value, "/"):
		return "That is a folder"
	}
	return filename.Unportable(value, "file")
}

func (m *Model) completePath(value string) []string {
	dir, prefix := filepath.Split(value)
	entries, err := m.workspace.List(m.absPath(dir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(strings.ToLower(e.Name), strings.ToLower(prefix)) {
			continue
		}
		candidate := dir + e.Name
		if e.IsDir {
			candidate += "/"
		}
		out = append(out, candidate)
	}
	return out
}

func (m *Model) saveAsChecked(t *tab, path string, then func()) {
	write := func() {
		if m.saveTabAs(t, path) != nil {
			return
		}
		m.rememberSaveFolder(path)
		if then != nil {
			then()
		}
	}
	info, err := m.opts.FS.Stat(path)
	if err != nil || path == t.doc.Path() {
		write()
		return
	}
	if info.IsDir() {
		m.toast(plugin.ToastError, m.workspace.Rel(path)+" is a folder")
		return
	}
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Replace file?",
		Message: m.workspace.Rel(path) + " already exists. Replace it?",
		Buttons: []plugin.Button{{Label: "Replace", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(index int) {
			if index == 0 {
				write()
			}
		},
	})
}

func (m *Model) heldEditTab(tabs []*tab) *tab {
	for _, t := range tabs {
		if !t.welcome && t.view != nil && m.viewHoldsAnEdit(t.doc) {
			return t
		}
	}
	return nil
}

func (m *Model) unlessAnEditIsOpen(tabs []*tab, then func()) {
	t := m.heldEditTab(tabs)
	if t == nil {
		then()
		return
	}
	m.activateTab(m.tabPosition(t))
	committer, canCommit := t.view.(plugin.PendingCommitter)
	buttons := []plugin.Button{{Label: "Discard Edit", Danger: true}, {Label: "Cancel", Default: true}}
	message := t.doc.Name() + " has an edit that is not in the document yet. Cancel, then press Enter to finish it."
	if canCommit {
		buttons = append([]plugin.Button{{Label: "Finish Edit", Default: true}}, plugin.Button{Label: "Discard Edit", Danger: true}, plugin.Button{Label: "Cancel"})
		message = t.doc.Name() + " has an edit that is not in the document yet."
	}
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Edit in progress",
		Message: message,
		Buttons: buttons,
		OnChoice: func(index int) {
			if !canCommit {
				index++
			}
			switch index {
			case 0:
				committed := false
				m.registry.Guard(t.viewOwner, func() { committed = committer.CommitPendingEdit() })
				if !committed {
					return
				}
				m.unlessAnEditIsOpen(tabs, then)
			case 1:
				then()
			}
		},
	})
}

type closedView struct {
	t  *tab
	id string
}

func (m *Model) closeViewsBeforeLeaving(tabs []*tab) (reopen func()) {
	var closed []closedView
	for _, t := range tabs {
		if t.welcome || t.view == nil || t.viewID == "" {
			continue
		}
		closed = append(closed, closedView{t, t.viewID})
		m.closeView(t.doc)
	}
	return func() {
		active := m.currentTab()
		for _, c := range closed {
			if m.tabPosition(c.t) >= 0 && c.t.view == nil {
				_ = m.openView(c.t.doc, c.id, c.t.doc.Buffer().Cursor().Line)
			}
		}
		if i := m.tabPosition(active); active != nil && i >= 0 {
			m.activateTab(i)
		}
	}
}

func (m *Model) requestCloseTab(i int) {
	if i < 0 || i >= len(m.tabs) {
		return
	}
	t := m.tabs[i]
	m.unlessAnEditIsOpen([]*tab{t}, func() {
		if i := m.tabPosition(t); i >= 0 {
			m.closeTabNow(i)
		}
	})
}

func (m *Model) closeTabNow(i int) {
	t := m.tabs[i]
	if t.view != nil {
		t.restoreView = m.closeViewsBeforeLeaving([]*tab{t})
	}
	m.saveBeforeLeaving([]*tab{t})
	if t.welcome || !t.doc.Modified() {
		m.removeTab(i)
		return
	}
	if m.closeAsking {
		m.closeQueue = append(m.closeQueue, t)
		return
	}
	m.closeQueue = nil
	m.askBeforeClosing(t)
}

func (m *Model) askBeforeClosing(t *tab) {
	m.closeAsking = true
	m.activateTab(m.tabPosition(t))
	m.confirmUnsaved(t, func() {
		m.removeTab(m.tabPosition(t))
		m.closeNextQueued()
	}, func() {
		t.restoreViewAfterCancel()
		for _, queued := range m.closeQueue {
			queued.restoreViewAfterCancel()
		}
		m.closeQueue = nil
	}, func() { m.closeAsking = false })
}

func (m *Model) closeNextQueued() {
	for len(m.closeQueue) > 0 && !m.closeAsking {
		t := m.closeQueue[0]
		m.closeQueue = m.closeQueue[1:]
		switch i := m.tabPosition(t); {
		case i < 0:
		case t.doc.Modified():
			m.askBeforeClosing(t)
		default:
			m.removeTab(i)
		}
	}
}

func (m *Model) tabPosition(t *tab) int {
	for i, other := range m.tabs {
		if other == t {
			return i
		}
	}
	return -1
}

func (m *Model) confirmUnsaved(t *tab, proceed, cancelled, answered func()) {
	buttons := []plugin.Button{{Label: "Save", Default: true}, {Label: "Don't Save", Danger: true}, {Label: "Cancel"}}
	if !t.doc.Untitled() {
		buttons = append(buttons, plugin.Button{Label: viewChangesLabel})
	}
	message := "Save changes to " + t.doc.Name() + "?"
	if warning := m.conflictWarning(t.doc); warning != "" {
		message += " " + warning
	}
	if t.doc.DiskIncomplete() {
		message += " The last save ran out of room, so the file on disk is incomplete."
	}
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Unsaved changes",
		Message: message,
		Buttons: buttons,
		OnChoice: func(index int) {
			if index == 3 {
				m.compareWithDisk(t.doc, "Saved", "Now", func() { m.confirmUnsaved(t, proceed, cancelled, answered) })
				return
			}
			if answered != nil {
				answered()
			}
			switch index {
			case 0:
				delete(m.conflicts, t.doc)
				_ = m.saveTab(t, proceed)
			case 1:
				proceed()
			default:
				if cancelled != nil {
					cancelled()
				}
			}
		},
	})
}

func (m *Model) requestQuit() {
	m.unlessAnEditIsOpen(m.tabs, m.quitNow)
}

func (m *Model) quitNow() {
	reopen := m.closeViewsBeforeLeaving(m.tabs)
	m.saveBeforeLeaving(m.tabs)
	dirty := m.dirtyTabs(m.tabs)
	if len(dirty) < 2 {
		m.quitNext(map[*tab]bool{}, reopen)
		return
	}
	m.confirmUnsavedMany(dirty, "quitting", m.finishQuit, func() { m.quitNext(map[*tab]bool{}, reopen) }, reopen)
}

func (m *Model) requestCloseTabs(indices []int) {
	var doomed []*tab
	for _, i := range indices {
		if i >= 0 && i < len(m.tabs) && !slices.Contains(doomed, m.tabs[i]) {
			doomed = append(doomed, m.tabs[i])
		}
	}
	m.unlessAnEditIsOpen(doomed, func() { m.closeTabsNow(doomed) })
}

func (m *Model) closeTabsNow(doomed []*tab) {
	for _, t := range doomed {
		if m.tabPosition(t) >= 0 && t.view != nil {
			t.restoreView = m.closeViewsBeforeLeaving([]*tab{t})
		}
	}
	m.saveBeforeLeaving(doomed)
	dirty := m.dirtyTabs(doomed)
	if len(dirty) < 2 || m.closeAsking {
		for _, t := range slices.Backward(doomed) {
			if i := m.tabPosition(t); i >= 0 {
				m.closeTabNow(i)
			}
		}
		return
	}
	removeAll := func() {
		for _, t := range doomed {
			if i := m.tabPosition(t); i >= 0 {
				m.removeTab(i)
			}
		}
	}
	m.confirmUnsavedMany(dirty, "closing", removeAll, func() {
		for _, t := range doomed {
			if !slices.Contains(dirty, t) {
				m.removeTab(m.tabPosition(t))
			}
		}
		for _, t := range slices.Backward(dirty) {
			if i := m.tabPosition(t); i >= 0 {
				m.closeTabNow(i)
			}
		}
	}, func() {
		for _, t := range doomed {
			t.restoreViewAfterCancel()
		}
	})
}

func (m *Model) dirtyTabs(tabs []*tab) []*tab {
	var dirty []*tab
	for _, t := range tabs {
		if !t.welcome && t.doc.Modified() {
			dirty = append(dirty, t)
		}
	}
	return dirty
}

const unsavedNamesShown = 8

func (m *Model) unsavedManyMessage(dirty []*tab, doing string) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(len(dirty)) + " files have unsaved changes:\n")
	for i, t := range dirty {
		if i == unsavedNamesShown {
			b.WriteString("\n  and " + strconv.Itoa(len(dirty)-i) + " more")
			break
		}
		name := t.doc.Name()
		if !t.doc.Untitled() {
			name = m.workspace.Rel(t.doc.Path())
		}
		b.WriteString("\n  " + name)
	}
	b.WriteString("\n\nSave them before " + doing + "?")
	return b.String()
}

func (m *Model) confirmUnsavedMany(dirty []*tab, doing string, proceed, review, cancelled func()) {
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Unsaved changes",
		Message: m.unsavedManyMessage(dirty, doing),
		Buttons: []plugin.Button{{Label: "Save All"}, {Label: "Review Each"}, {Label: "Don't Save", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(index int) {
			switch index {
			case 0:
				m.saveEach(dirty, proceed)
			case 1:
				review()
			case 2:
				proceed()
			default:
				if cancelled != nil {
					cancelled()
				}
			}
		},
	})
}

func (m *Model) saveEach(tabs []*tab, then func()) {
	for i, t := range tabs {
		if m.tabPosition(t) < 0 || !t.doc.Modified() {
			continue
		}
		m.activateTab(m.tabPosition(t))
		_ = m.saveTab(t, func() { m.saveEach(tabs[i+1:], then) })
		return
	}
	then()
}

func (m *Model) quitNext(answered map[*tab]bool, cancelled func()) {
	for i, t := range m.tabs {
		if t.welcome || !t.doc.Modified() || answered[t] {
			continue
		}
		m.activateTab(i)
		answered[t] = true
		m.confirmUnsaved(t, func() { m.quitNext(answered, cancelled) }, cancelled, nil)
		return
	}
	m.finishQuit()
}

func (m *Model) updateSettings(change func(s *settings.Settings)) error {
	next := m.settings
	next.Keybindings = cloneBindings(m.settings.Keybindings)
	next.Plugins = clonePlugins(m.settings.Plugins)
	change(&next)
	next.Validate()
	if m.settingsSaved(next) {
		return nil
	}
	m.settings = next
	m.applySettings()
	err := m.saveSettings(next)
	if err != nil {
		m.opts.Logf("save settings: %v", err)
	}
	m.registry.NotifySettings(next)
	return err
}

func (m *Model) settingsSaved(next settings.Settings) bool {
	return !m.settingsUnsaved && reflect.DeepEqual(next, m.settings)
}

func (m *Model) saveSettings(next settings.Settings) error {
	err := m.opts.Store.SaveSettings(next)
	m.settingsUnsaved = err != nil
	return err
}

func cloneBindings(in map[string][]string) map[string][]string {
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func clonePlugins(in map[string]settings.Plugin) map[string]settings.Plugin {
	out := make(map[string]settings.Plugin, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (m *Model) useIcons(set icons.Set) {
	m.icons = set
	keys.ShowArrowsAs(keys.ArrowNames{
		Up: set.Glyph(icons.ArrowUp), Down: set.Glyph(icons.ArrowDown),
		Left: set.Glyph(icons.ArrowLeft), Right: set.Glyph(icons.ArrowRight),
	})
}

func (m *Model) applySettings() {
	m.useIcons(icons.Resolve(m.settings.UI.Icons, m.opts.Getenv))
	m.applyDensity()
	for _, t := range m.tabs {
		if t.welcome {
			continue
		}
		t.ed.SetConfig(m.editorConfigFor(t.doc))
		opts := t.doc.Buffer().Options()
		opts.TabWidth, opts.IndentWidth, opts.UseTabs = m.settings.Editor.TabWidth, m.settings.Editor.TabWidth, !m.settings.Editor.SoftTabs || markdown.WantsHardTabs(t.doc.Markdown().Language())
		t.doc.Buffer().SetOptions(opts)
	}
	m.docks[plugin.DockLeft].visible = m.settings.Sidebar.Visible && !m.sidebarMadeRoom
	m.docks[plugin.DockLeft].size = m.settings.Sidebar.Width
	m.applyKeybindings()
	if f, ok := m.opts.FS.(outsideLinkFollower); ok && f.FollowOutsideLinks(m.settings.Vault.FollowOutsideSymlinks) {
		m.queue(m.scanVaultCmd())
	}
	m.syncHidden()
}

type outsideLinkFollower interface {
	FollowOutsideLinks(on bool) bool
	OutsideLinks() []string
}

func (m *Model) hintOutsideLinks() {
	f, ok := m.opts.FS.(outsideLinkFollower)
	if !ok || m.outsideHinted || m.settings.Vault.FollowOutsideSymlinks {
		return
	}
	if links := f.OutsideLinks(); len(links) > 0 {
		m.outsideHinted = true
		m.setStatus("Linked folder " + terminalSafe(links[0]) + " is outside the notes folder and isn't indexed (Preferences ▸ This Folder)")
	}
}

func (m *Model) setTheme(id string, persist bool) error {
	t, ok := m.themes.Get(theme.NormalizeID(id))
	if !ok {
		return errors.New("unknown theme " + id)
	}
	m.theme, m.preview = t, nil
	m.invalidateEditors()
	m.registry.NotifyTheme(t)
	if !persist {
		return nil
	}
	m.session.LastTheme = t.ID
	return m.updateSettings(func(s *settings.Settings) { s.Theme = t.ID })
}

func (m *Model) previewTheme(owner string, t *theme.Theme) {
	m.preview, m.previewOwner = t, owner
	m.invalidateEditors()
}

func (m *Model) invalidateEditors() {
	m.registry.InvalidateDecorations()
	for _, t := range m.tabs {
		if !t.welcome {
			t.ed.Invalidate()
		}
	}
}

func (m *Model) checkExternalChanges() {
	if m.diskHolds > 0 {
		return
	}
	versions := map[int]uint64{}
	deleted := map[int]bool{}
	edited := map[int]bool{}
	for _, d := range m.workspace.Documents() {
		versions[d.ID()] = d.Buffer().Version()
		deleted[d.ID()] = d.DeletedOnDisk()
		edited[d.ID()] = d.Buffer().CanUndo()
	}
	flagged := m.workspace.CheckExternalChangesHolding(m.viewHoldsAnEdit)
	unmerged := gitstate.UnmergedFrom(m.hostFor(shellOwner))
	var untouched []*app.Document
	for _, d := range m.workspace.Documents() {
		if before, ok := versions[d.ID()]; ok && before != d.Buffer().Version() {
			mine, merged := d.TakeMergedOutside()
			switch {
			case merged:
				m.noteMergedOutside(d, mine)
			case unmerged.Has(d.Path()):
				d.TakeReloadedFrom()
				m.setStatus("Reloaded " + d.Name() + ": it has merge conflicts to resolve")
			case !edited[d.ID()]:
				untouched = append(untouched, d)
			default:
				m.noteReloaded(d)
			}
		}
		if d.DeletedOnDisk() && !deleted[d.ID()] {
			m.toast(plugin.ToastWarn, d.Name()+" was deleted on disk. Save to write it again.")
		}
	}
	m.noteUntouchedReloads(untouched)
	for _, d := range flagged {
		if m.viewHoldsAnEdit(d) {
			m.holdExternalPrompt(d)
			continue
		}
		m.promptExternalChange(d)
	}
}

func (m *Model) noteUntouchedReloads(docs []*app.Document) {
	if len(docs) == 1 {
		m.noteReloaded(docs[0])
		return
	}
	for _, d := range docs {
		d.TakeReloadedFrom()
	}
	if len(docs) > 1 {
		m.toast(plugin.ToastInfo, "Reloaded "+strconv.Itoa(len(docs))+" files that changed outside MDO")
	}
}

func (m *Model) holdExternalPrompt(d *app.Document) {
	if m.heldPrompts == nil {
		m.heldPrompts = map[int]bool{}
	}
	m.heldPrompts[d.ID()] = true
}

func (m *Model) promptHeldExternalChanges() {
	if len(m.heldPrompts) == 0 {
		return
	}
	for _, d := range m.workspace.Documents() {
		if m.heldPrompts[d.ID()] && !m.viewHoldsAnEdit(d) {
			delete(m.heldPrompts, d.ID())
			m.promptExternalChange(d)
		}
	}
}

func (m *Model) viewHoldsAnEdit(d *app.Document) bool {
	for _, t := range m.tabs {
		if t.doc != d || t.view == nil {
			continue
		}
		if pending, ok := t.view.(plugin.PendingEditor); ok && pending.HasPendingEdit() {
			return true
		}
	}
	return false
}

func (m *Model) promptExternalChange(d *app.Document) {
	if m.externalPrompts[d.ID()] {
		return
	}
	if m.externalPrompts == nil {
		m.externalPrompts = map[int]bool{}
	}
	m.externalPrompts[d.ID()] = true
	m.status = statusMessage{}
	_, retargeted := d.Retargeted()
	unmerged := gitstate.UnmergedFrom(m.hostFor(shellOwner))
	inConflict := func() bool { return !retargeted && (unmerged.Has(d.Path()) || m.workspace.DiskHasConflictMarkers(d)) }
	conflicted := inConflict()
	merge := (d.Buffer().Modified() || d.SavedEditsAtRisk()) && !m.viewHoldsAnEdit(d) && !retargeted && !conflicted
	buttons := externalChangeButtons(merge, d.PutBackByGit())
	keep := 2
	if merge {
		keep = 3
	}
	unkept := !m.workspace.KeepsVersions()
	if conflicted || unkept {
		buttons[keep].Danger = true
	}
	message := m.externalChangeMessage(d)
	if unkept {
		message += " Local History is off, so the version you do not keep is gone for good."
	}
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "File changed on disk",
		Message: message,
		Buttons: buttons,
		OnChoice: func(index int) {
			delete(m.externalPrompts, d.ID())
			if !merge && index >= 0 {
				index++
			}
			switch index {
			case plugin.ConfirmCancelled:
				m.setStatus(d.Name() + " still differs from the file on disk: saving asks again")
			case 0:
				m.mergeBoth(d)
			case 4:
				m.externalPrompts[d.ID()] = true
				m.compareTheirs(d, func() {
					delete(m.externalPrompts, d.ID())
					m.promptExternalChange(d)
				})
			case 1:
				m.reloadFromDisk(d)
			case 2:
				m.promptSaveMineAs(d)
			case 3:
				if inConflict() {
					m.keepMineInsideConflict(d)
					return
				}
				m.workspace.KeepLocal(d)
				m.setStatus("Kept your version of " + d.Name())
			}
		},
	})
}

func (m *Model) keepMineInsideConflict(d *app.Document) {
	blocks, err := m.workspace.KeepMineInsideConflict(d)
	if err != nil {
		m.toast(plugin.ToastError, "Could not keep your version of "+d.Name()+": "+m.pathProblem(err, d.Name()))
		return
	}
	if blocks == 0 {
		m.setStatus("Your version of " + d.Name() + " matches the file on disk")
		return
	}
	where := "1 conflict"
	if blocks > 1 {
		where = strconv.Itoa(blocks) + " conflicts"
	}
	m.setStatus("Kept your version of " + d.Name() + " next to theirs in " + where + ": choose a side in each")
}

func (m *Model) reloadFromDisk(d *app.Document) {
	err := m.workspace.Reload(d)
	if errors.Is(err, app.ErrMineNotKept) {
		m.confirm(shellOwner, plugin.ConfirmOptions{
			Title:   "Your version not kept",
			Message: "MDO could not keep your version of " + d.Name() + " in its history first. Reloading replaces it for good. Reload anyway?",
			Buttons: []plugin.Button{{Label: "Cancel", Default: true}, {Label: "Reload Anyway", Danger: true}},
			OnChoice: func(i int) {
				if i == 1 {
					m.workspace.OverwriteUnkept(d)
					m.reloadFromDisk(d)
				}
			},
		})
		return
	}
	if err != nil {
		m.toast(plugin.ToastError, "Could not reload "+d.Name()+": "+m.pathProblem(err, d.Name()))
		return
	}
	m.setStatus("Reloaded " + d.Name() + " from disk" + m.undoHint())
}

func externalChangeButtons(merge, putBack bool) []plugin.Button {
	buttons := []plugin.Button{{Label: "Merge Both", Default: merge && !putBack}, {Label: "Reload from disk", Danger: !putBack, Default: putBack}, {Label: "Save As…"}, {Label: "Keep This Version"}, {Label: viewChangesLabel, Default: !merge}}
	if !merge {
		return buttons[1:]
	}
	return buttons
}

func (m *Model) externalChangeMessage(d *app.Document) string {
	if target, moved := d.Retargeted(); moved {
		return d.Name() + " is a link, and it now points to " + m.workspace.Rel(target) + ", a different file. Reload opens that file here; Keep This Version saves your text into it."
	}
	if !d.Buffer().Modified() && m.workspace.HistoryError() != nil {
		return d.Name() + " changed outside MDO. Not reloaded: no history."
	}
	if d.PutBackByGit() {
		return d.Name() + " was put back to its git version outside MDO, so it no longer has text you saved here."
	}
	if d.SavedEditsAtRisk() {
		return d.Name() + " was changed outside MDO, and that copy is missing text you saved here."
	}
	if !d.Buffer().Modified() && !m.viewHoldsAnEdit(d) {
		return d.Name() + " was changed outside MDO and can no longer be opened here."
	}
	if !d.Buffer().Modified() {
		return d.Name() + " was changed outside MDO while you were in the middle of an edit here that is not in the document yet."
	}
	return d.Name() + " was changed outside MDO, and you have unsaved changes here."
}

func (m *Model) promptSaveMineAs(d *app.Document) {
	t := m.tabOf(d)
	if t == nil {
		m.workspace.KeepLocal(d)
		return
	}
	original := d.Path()
	rel := m.workspace.Rel(original)
	ext := filepath.Ext(rel)
	m.prompt(shellOwner, plugin.PromptOptions{
		Title:   "Save Your Version As",
		Label:   "Your version is saved under this name, and " + d.Name() + " is reopened as it is on disk.",
		Initial: strings.TrimSuffix(rel, ext) + " (mine)" + ext,
		Validate: func(value string) string {
			if problem := validateFileName(value); problem != "" {
				return problem
			}
			if m.absPath(strings.TrimSpace(value)) == original {
				return "Choose a different name: that file changed on disk"
			}
			return ""
		},
		Complete: m.completePath,
		OnAccept: func(value string) {
			m.saveAsChecked(t, m.absPath(strings.TrimSpace(value)), func() { m.reopenFromDisk(original, t) })
		},
		OnCancel: func() { m.promptExternalChange(d) },
	})
}

func (m *Model) reopenFromDisk(path string, keep *tab) {
	doc, err := m.workspace.Open(path)
	if err != nil {
		m.toast(plugin.ToastError, "Saved your version, but could not reopen "+m.workspace.Rel(path)+": "+m.pathProblem(err, m.workspace.Rel(path)))
		return
	}
	if m.tabIndex(doc) < 0 {
		m.addDocTab(doc)
	}
	if i := m.tabPosition(keep); i >= 0 {
		m.activateTab(i)
	}
	m.toast(plugin.ToastInfo, "Saved your version as "+m.workspace.Rel(keep.doc.Path())+" and reopened "+m.workspace.Rel(path)+" from disk")
}

func (m *Model) autosavePolicy() app.AutosavePolicy {
	return app.AutosavePolicyFrom(m.settings.Autosave)
}

func (m *Model) scheduleAutosave() {
	policy := m.autosavePolicy()
	if policy.Mode != settings.AutosaveAfterDelay || m.autosaveSet {
		return
	}
	m.autosaveSet = true
	m.scheduler.after(m, shellOwner, policy.Delay, m.autosaveTick)
}

func (m *Model) autosaveTick() {
	m.autosaveSet = false
	policy := m.autosavePolicy()
	if policy.Mode != settings.AutosaveAfterDelay {
		return
	}
	if !policy.DueAfterEdit(m.lastEdit, m.now()) {
		m.autosaveSet = true
		m.scheduler.after(m, shellOwner, policy.Delay-m.now().Sub(m.lastEdit), m.autosaveTick)
		return
	}
	m.autosaveAll()
}

func (m *Model) autosaveOnFocusChange() {
	if m.autosavePolicy().OnFocusLoss() {
		m.autosaveAll()
	}
}

func (m *Model) autosaveAll() {
	m.checkExternalChanges()
	for _, d := range m.workspace.AutosaveCandidates() {
		if m.viewHoldsAnEdit(d) || m.unwritable[path.Dir(d.Path())] {
			continue
		}
		job, ok := m.workspace.BeginAutosave(d)
		if !ok {
			if d.AutosaveWaitsToKeep() {
				m.warnAutosaveUnkept(d)
			}
			continue
		}
		ws := m.workspace
		if m.program == nil {
			m.runAsync(shellOwner, func() any { return ws.RunAutosave(job) }, func(result any) {
				m.finishAutosave(result.(app.AutosaveResult))
			})
			continue
		}
		go func() {
			result := ws.RunAutosave(job)
			m.post(func() { m.finishAutosave(result) })
		}()
	}
}

func (m *Model) finishAutosave(r app.AutosaveResult) {
	d := r.Doc()
	saved := m.workspace.FinishAutosave(r)
	switch {
	case r.Conflict():
		m.checkExternalChanges()
	case r.Err() != nil:
		m.autosaveFailed(d, r.Err())
	case !saved && d.Modified():
		m.scheduleAutosave()
	}
}

func (m *Model) warnAutosaveUnkept(d *app.Document) {
	if m.autosaveErrors[d.ID()] == errUnkept {
		return
	}
	if m.autosaveErrors == nil {
		m.autosaveErrors = map[int]string{}
	}
	m.autosaveErrors[d.ID()] = errUnkept
	m.toastWithAction(plugin.ToastWarn, "Not saved: couldn't keep the earlier version of "+d.Name(), "Save Anyway…", func() {
		m.confirmUnkeptOverwrite(d, d.Name(), func() {
			if t := m.tabOf(d); t != nil {
				_ = m.saveTab(t, nil)
			}
		})
	})
}

const errUnkept = "earlier version not kept"

func (m *Model) autosaveFailed(d *app.Document, err error) {
	m.opts.Logf("autosave %s: %v", d.Path(), err)
	if errors.Is(err, app.ErrNotKept) {
		m.warnAutosaveUnkept(d)
		return
	}
	if m.folderUnwritable(d, err) {
		if !m.unwritable[path.Dir(d.Path())] {
			m.toastUnwritable(d)
		}
		return
	}
	problem := m.pathProblem(err, d.Name())
	if m.autosaveErrors[d.ID()] == problem {
		return
	}
	if m.autosaveErrors == nil {
		m.autosaveErrors = map[int]string{}
	}
	m.autosaveErrors[d.ID()] = problem
	m.toastWithAction(plugin.ToastError, "Could not autosave "+d.Name()+": "+problem+".", "Save As…", func() {
		if i := m.tabIndex(d); i >= 0 {
			m.activateTab(i)
			m.runCommand("file.save-as")
		}
	})
}

const unwritableFolder = "This folder can't be written to; changes stay open here"

func (m *Model) folderUnwritable(d *app.Document, err error) bool {
	if errors.Is(err, syscall.EROFS) {
		return true
	}
	if !errors.Is(err, fs.ErrPermission) {
		return false
	}
	return !ports.CanWrite(m.opts.FS, path.Dir(d.Path()))
}

func (m *Model) retryUnwritable() {
	resumed := false
	for dir := range m.unwritable {
		if ports.CanWrite(m.opts.FS, dir) {
			delete(m.unwritable, dir)
			resumed = true
		}
	}
	if resumed && m.autosavePolicy().Enabled() {
		m.toast(plugin.ToastInfo, "Autosave is back on: the folder can be written to again")
		m.autosaveAll()
	}
}

func (m *Model) toastUnwritable(d *app.Document) {
	if m.unwritable == nil {
		m.unwritable = map[string]bool{}
	}
	m.unwritable[path.Dir(d.Path())] = true
	m.toastWithAction(plugin.ToastWarn, unwritableFolder, "Save As…", func() {
		if i := m.tabIndex(d); i >= 0 {
			m.activateTab(i)
			m.runCommand("file.save-as")
		}
	})
}

func (m *Model) saveBeforeLeaving(tabs []*tab) {
	if !m.autosavePolicy().Enabled() {
		return
	}
	m.workspace.CheckExternalChangesHolding(m.viewHoldsAnEdit)
	candidates := m.workspace.AutosaveCandidates()
	for _, t := range tabs {
		if t.welcome || !slices.Contains(candidates, t.doc) || m.viewHoldsAnEdit(t.doc) || m.unwritable[path.Dir(t.doc.Path())] {
			continue
		}
		if err := m.workspace.SaveAutomatically(t.doc); errors.Is(err, app.ErrChangedOnDisk) {
			m.promptExternalChange(t.doc)
		} else if err != nil {
			m.autosaveFailed(t.doc, err)
		}
	}
}

func (m *Model) rememberRecent(path string) {
	if path == "" {
		return
	}
	m.session.AddRecentFile(path)
}

func (m *Model) openInitialTabs() {
	m.startingUp = true
	defer func() {
		m.startingUp = false
		m.askRecoveries()
	}()
	for _, target := range m.opts.Open {
		doc, err := m.openPath(target.Path)
		if err != nil {
			m.toast(plugin.ToastError, "Could not open "+filepath.Base(target.Path)+": "+m.pathProblem(err, m.workspace.Rel(filepath.ToSlash(target.Path))))
			continue
		}
		if target.Line > 0 {
			m.revealPosition(doc, buffer.Pos{Line: target.Line - 1, Col: m.columnToByte(doc, target.Line-1, target.Col)})
		}
	}
	if len(m.opts.Open) == 0 {
		m.restoreSession()
	}
	m.restoreUntitledRecoveries()
	if len(m.tabs) == 0 {
		m.showWelcome()
	}
}

func (m *Model) columnToByte(doc *app.Document, line, column int) int {
	if column <= 1 || line >= doc.Buffer().LineCount() {
		return 0
	}
	return buffer.GraphemeToCol(doc.Buffer().Line(line), column-1)
}

func (m *Model) isFile(path string) bool {
	info, err := m.opts.FS.Stat(path)
	return err == nil && !info.IsDir()
}

func (m *Model) restoreSession() {
	tabs, active := app.RestoreTabs(m.session, m.sessionKey(), m.isFile)
	for _, snap := range tabs {
		doc, err := m.workspace.Open(snap.Path)
		if err != nil {
			continue
		}
		t := m.addDocTab(doc)
		buf := doc.Buffer()
		buf.MoveTo(buf.Clamp(buffer.Pos{Line: snap.Line, Col: snap.Column}), false)
		t.ed.SetFolded(snap.Folded)
		t.ed.SetScrollTop(snap.ScrollTop)
		m.offerRecovery(doc)
	}
	if len(m.tabs) > 0 {
		m.activateTab(min(max(0, active), len(m.tabs)-1))
	}
}

type recoveryOffer struct {
	doc *app.Document
	r   app.Recovery
}

const recoveryNamesShown = 8

func (m *Model) offerRecovery(doc *app.Document) {
	r, ok := m.workspace.RecoveryFor(doc.Path())
	if !ok {
		return
	}
	m.recoveryOffers = append(m.recoveryOffers, recoveryOffer{doc: doc, r: r})
	if !m.startingUp {
		m.askRecoveries()
	}
}

func (m *Model) recoveryMessage(offers []recoveryOffer) string {
	if len(offers) == 1 {
		return "MDO closed unexpectedly while " + offers[0].doc.Name() + " had unsaved changes. Restore them?"
	}
	var b strings.Builder
	b.WriteString("MDO closed unexpectedly while these files had unsaved changes:\n")
	for i, o := range offers {
		if i == recoveryNamesShown {
			b.WriteString("\n  and " + strconv.Itoa(len(offers)-i) + " more")
			break
		}
		b.WriteString("\n  " + m.workspace.Rel(o.doc.Path()))
	}
	b.WriteString("\n\nRestore them all?")
	return b.String()
}

func (m *Model) askRecoveries() {
	if m.recoveryAsking || len(m.recoveryOffers) == 0 {
		return
	}
	offers := m.recoveryOffers
	m.recoveryOffers = nil
	m.recoveryAsking = true
	restore, discard := "Restore", "Discard"
	if len(offers) > 1 {
		restore, discard = "Restore All", "Discard All"
	}
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Recover unsaved changes?",
		Message: m.recoveryMessage(offers),
		Buttons: []plugin.Button{{Label: restore, Default: true}, {Label: discard, Danger: true}},
		OnChoice: func(index int) {
			m.recoveryAsking = false
			switch index {
			case 0:
				m.restoreRecoveries(offers)
			case 1:
				for _, o := range offers {
					_ = m.workspace.DiscardRecovery(o.r)
				}
			}
			m.askRecoveries()
		},
	})
}

func (m *Model) restoreRecoveries(offers []recoveryOffer) {
	restored := 0
	last := ""
	for _, o := range offers {
		if m.workspace.Document(o.doc.ID()) == nil {
			continue
		}
		if err := m.workspace.ApplyRecovery(o.doc, o.r); err != nil {
			m.toast(plugin.ToastError, "Could not restore "+o.doc.Name()+": "+m.pathProblem(err, o.doc.Name()))
			continue
		}
		restored++
		last = o.doc.Name()
	}
	switch {
	case restored == 1:
		m.toast(plugin.ToastSuccess, "Restored unsaved changes to "+last)
	case restored > 1:
		m.toast(plugin.ToastSuccess, "Restored unsaved changes to "+strconv.Itoa(restored)+" files")
	}
}

func (m *Model) restoreUntitledRecoveries() {
	restored := 0
	var vanished []string
	for _, r := range m.workspace.Recoveries() {
		if r.Vault != "" && r.Vault != m.workspace.Root() || r.OriginalPath != "" && (m.isFile(r.OriginalPath) || m.workspace.Find(r.OriginalPath) != nil) {
			continue
		}
		doc := m.workspace.New("")
		if err := m.workspace.ApplyRecovery(doc, r); err != nil {
			m.workspace.Close(doc)
			continue
		}
		m.addDocTab(doc)
		restored++
		if r.OriginalPath != "" {
			vanished = append(vanished, m.workspace.Rel(r.OriginalPath))
		}
	}
	switch {
	case len(vanished) > 0:
		m.activateTab(len(m.tabs) - 1)
		m.toast(plugin.ToastWarn, "Restored unsaved changes to "+strings.Join(vanished, ", ")+" as untitled: the file is no longer on disk")
	case restored > 0:
		m.activateTab(len(m.tabs) - 1)
		m.toast(plugin.ToastInfo, "Restored unsaved documents from the last session")
	}
}
