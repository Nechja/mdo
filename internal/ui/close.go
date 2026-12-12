package ui

import (
	"mdoffice/internal/plugin"
	"slices"
	"strconv"
	"strings"
)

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
		Title:    "Edit in progress",
		Message:  message,
		Buttons:  buttons,
		OnChoice: func(index int) { m.handlePendingEditChoice(t, committer, canCommit, index, tabs, then) },
	})
}

func (m *Model) handlePendingEditChoice(t *tab, committer plugin.PendingCommitter, canCommit bool, index int, tabs []*tab, then func()) {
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
		Title:    "Unsaved changes",
		Message:  message,
		Buttons:  buttons,
		OnChoice: func(index int) { m.handleUnsavedChoice(t, index, proceed, cancelled, answered) },
	})
}

func (m *Model) handleUnsavedChoice(t *tab, index int, proceed, cancelled, answered func()) {
	if index == 3 {
		m.compareWithDisk(t.doc, "Saved", "Now", func() { m.confirmUnsaved(t, proceed, cancelled, answered) })
		return
	}
	if answered != nil {
		answered()
	}
	switch index {
	case 0:
		delete(m.diskWatch.conflicts, t.doc)
		_ = m.saveTab(t, proceed)
	case 1:
		proceed()
	default:
		if cancelled != nil {
			cancelled()
		}
	}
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
		Title:    "Unsaved changes",
		Message:  m.unsavedManyMessage(dirty, doing),
		Buttons:  []plugin.Button{{Label: "Save All"}, {Label: "Review Each"}, {Label: "Don't Save", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(index int) { m.handleUnsavedManyChoice(dirty, index, proceed, review, cancelled) },
	})
}

func (m *Model) handleUnsavedManyChoice(dirty []*tab, index int, proceed, review, cancelled func()) {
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
