package ui

import (
	"errors"
	"io/fs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
)

func (m *Model) autosavePolicy() app.AutosavePolicy {
	return app.AutosavePolicyFrom(m.settings.Autosave)
}

func (m *Model) scheduleAutosave() {
	policy := m.autosavePolicy()
	if policy.Mode != settings.AutosaveAfterDelay || m.autosave.armed {
		return
	}
	m.autosave.armed = true
	m.scheduler.after(m, shellOwner, policy.Delay, m.autosaveTick)
}

func (m *Model) autosaveTick() {
	m.autosave.armed = false
	policy := m.autosavePolicy()
	if policy.Mode != settings.AutosaveAfterDelay {
		return
	}
	if !policy.DueAfterEdit(m.lastEdit, m.now()) {
		m.autosave.armed = true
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
		if m.viewHoldsAnEdit(d) || m.autosave.unwritable[path.Dir(d.Path())] {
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
	if m.autosave.errors[d.ID()] == errUnkept {
		return
	}
	if m.autosave.errors == nil {
		m.autosave.errors = map[int]string{}
	}
	m.autosave.errors[d.ID()] = errUnkept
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
		if !m.autosave.unwritable[path.Dir(d.Path())] {
			m.toastUnwritable(d)
		}
		return
	}
	problem := m.pathProblem(err, d.Name())
	if m.autosave.errors[d.ID()] == problem {
		return
	}
	if m.autosave.errors == nil {
		m.autosave.errors = map[int]string{}
	}
	m.autosave.errors[d.ID()] = problem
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
	for dir := range m.autosave.unwritable {
		if ports.CanWrite(m.opts.FS, dir) {
			delete(m.autosave.unwritable, dir)
			resumed = true
		}
	}
	if resumed && m.autosavePolicy().Enabled() {
		m.toast(plugin.ToastInfo, "Autosave is back on: the folder can be written to again")
		m.autosaveAll()
	}
}

func (m *Model) toastUnwritable(d *app.Document) {
	if m.autosave.unwritable == nil {
		m.autosave.unwritable = map[string]bool{}
	}
	m.autosave.unwritable[path.Dir(d.Path())] = true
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
		if t.welcome || !slices.Contains(candidates, t.doc) || m.viewHoldsAnEdit(t.doc) || m.autosave.unwritable[path.Dir(t.doc.Path())] {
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
	m.recovery.offers = append(m.recovery.offers, recoveryOffer{doc: doc, r: r})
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
	if m.recovery.asking || len(m.recovery.offers) == 0 {
		return
	}
	offers := m.recovery.offers
	m.recovery.offers = nil
	m.recovery.asking = true
	restore, discard := "Restore", "Discard"
	if len(offers) > 1 {
		restore, discard = "Restore All", "Discard All"
	}
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Recover unsaved changes?",
		Message: m.recoveryMessage(offers),
		Buttons: []plugin.Button{{Label: restore, Default: true}, {Label: discard, Danger: true}},
		OnChoice: func(index int) {
			m.recovery.asking = false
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
