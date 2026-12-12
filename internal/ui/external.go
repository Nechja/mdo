package ui

import (
	"errors"
	"mdoffice/internal/app"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
	"path/filepath"
	"strconv"
	"strings"
)

func (m *Model) checkExternalChanges() {
	if m.diskWatch.holds > 0 {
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
	if m.diskWatch.heldPrompts == nil {
		m.diskWatch.heldPrompts = map[int]bool{}
	}
	m.diskWatch.heldPrompts[d.ID()] = true
}

func (m *Model) promptHeldExternalChanges() {
	if len(m.diskWatch.heldPrompts) == 0 {
		return
	}
	for _, d := range m.workspace.Documents() {
		if m.diskWatch.heldPrompts[d.ID()] && !m.viewHoldsAnEdit(d) {
			delete(m.diskWatch.heldPrompts, d.ID())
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
	if m.diskWatch.externalPrompts[d.ID()] {
		return
	}
	if m.diskWatch.externalPrompts == nil {
		m.diskWatch.externalPrompts = map[int]bool{}
	}
	m.diskWatch.externalPrompts[d.ID()] = true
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
		Title:    "File changed on disk",
		Message:  message,
		Buttons:  buttons,
		OnChoice: func(index int) { m.handleExternalChangeChoice(d, index, merge, inConflict) },
	})
}

func (m *Model) handleExternalChangeChoice(d *app.Document, index int, merge bool, inConflict func() bool) {
	delete(m.diskWatch.externalPrompts, d.ID())
	if !merge && index >= 0 {
		index++
	}
	switch index {
	case plugin.ConfirmCancelled:
		m.setStatus(d.Name() + " still differs from the file on disk: saving asks again")
	case 0:
		m.mergeBoth(d)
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
	case 4:
		m.diskWatch.externalPrompts[d.ID()] = true
		m.compareTheirs(d, func() {
			delete(m.diskWatch.externalPrompts, d.ID())
			m.promptExternalChange(d)
		})
	}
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
		m.confirmReloadUnkept(d)
		return
	}
	if err != nil {
		m.toast(plugin.ToastError, "Could not reload "+d.Name()+": "+m.pathProblem(err, d.Name()))
		return
	}
	m.setStatus("Reloaded " + d.Name() + " from disk" + m.undoHint())
}

func (m *Model) confirmReloadUnkept(d *app.Document) {
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Your version not kept",
		Message: "MDO could not keep your version of " + d.Name() + " in its history first. Reloading replaces it for good. Reload anyway?",
		Buttons: []plugin.Button{{Label: "Cancel", Default: true}, {Label: "Reload Anyway", Danger: true}},
		OnChoice: func(i int) {
			if i != 1 {
				return
			}
			m.workspace.OverwriteUnkept(d)
			m.reloadFromDisk(d)
		},
	})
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
