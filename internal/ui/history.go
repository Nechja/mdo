package ui

import (
	"errors"
	"strconv"
	"time"

	"mdoffice/internal/app"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/widget"
)

func (h *host) KeepVersion(path string, data []byte, reason history.Reason) error {
	return h.m.workspace.KeepVersion(path, data, reason)
}

func (h *host) LocalVersions(path string) []history.Version { return h.m.workspace.Versions(path) }

func (h *host) ReadLocalVersion(path string, v history.Version) ([]byte, error) {
	return h.m.workspace.ReadVersion(path, v)
}

func (h *host) KeepsVersions() bool { return h.m.workspace.KeepsVersions() }

func (h *host) LocalHistoryDir() string { return h.m.workspace.HistoryDir() }

func (h *host) ClearLocalVersions(folder string) int { return h.m.workspace.ClearVersions(folder) }

func (h *host) SessionStarted() time.Time { return h.m.workspace.SessionStarted() }

func (m *Model) noteReloaded(d *app.Document) {
	text := "Reloaded " + d.Name() + " — changed outside MDO"
	if keys := m.shownKeys("editor.undo"); keys != "" {
		text += " · " + keys + " brings your text back"
		if m.autosavePolicy().Enabled() {
			text += " into the file"
		}
	}
	before, ok := d.TakeReloadedFrom()
	if !ok {
		m.toast(plugin.ToastInfo, text)
		return
	}
	m.toastWithAction(plugin.ToastInfo, text, viewChangesLabel, func() {
		m.hostFor(shellOwner).OpenCompare(plugin.CompareRequest{
			Title: d.Name(), BeforeLabel: yoursLabel + " before reload", AfterLabel: theirsLabel, Before: before, Doc: d, Restore: true,
		})
	})
}

func (m *Model) noteMergedOutside(d *app.Document, mine string) {
	m.toastWithAction(plugin.ToastInfo, "Merged a change from outside with your saved edits", viewChangesLabel, func() {
		m.hostFor(shellOwner).OpenCompare(plugin.CompareRequest{
			Title: d.Name(), BeforeLabel: yoursLabel + " before merge", AfterLabel: "Merged", Before: mine, Doc: d, Restore: true,
		})
	})
}

func (m *Model) mergeBoth(d *app.Document) {
	r, err := m.workspace.MergeWithDisk(d)
	if err != nil {
		m.toast(plugin.ToastError, "Could not merge "+d.Name()+": "+m.pathProblem(err, d.Name()))
		m.promptExternalChange(d)
		return
	}
	if r.Conflicts == 0 {
		m.setStatus("Merged your changes with the ones on disk" + m.undoHint())
		return
	}
	m.toasts.PushFrom(widget.ToastOrigin{Source: shellOwner, Place: conflictToast{d}}, plugin.ToastWarn, "You and someone else changed the same text in "+places(r.Conflicts)+": pick which to keep.", m.now())
	m.ensureTicking()
	m.openConflict(d, r.Theirs)
}

type openConflict struct {
	theirs  string
	count   int
	version uint64
}

func places(n int) string {
	if n == 1 {
		return "1 place"
	}
	return strconv.Itoa(n) + " places"
}

func (m *Model) openConflict(d *app.Document, theirs string) {
	m.hostFor(shellOwner).openCompare(plugin.CompareRequest{
		Title: d.Name(), BeforeLabel: theirsLabel, AfterLabel: yoursLabel,
		Before: theirs, Doc: d, UseLabel: "use theirs", KeepLabel: "keep yours",
	}, compareExtra{
		settle:   func(theirs string, open int) { m.noteConflicts(d, theirs, open) },
		resolved: func() { m.toasts.Dismiss(conflictToast{d}, m.now()) },
	})
}

func (m *Model) noteConflicts(d *app.Document, theirs string, open int) {
	if open == 0 {
		m.settleConflicts(d)
		return
	}
	if m.conflicts == nil {
		m.conflicts = map[*app.Document]*openConflict{}
	}
	m.conflicts[d] = &openConflict{theirs: theirs, count: open, version: d.Buffer().Version()}
}

func (m *Model) unresolved(d *app.Document) int {
	c := m.conflicts[d]
	if c == nil {
		return 0
	}
	if v := d.Buffer().Version(); v != c.version {
		now := gitstate.SplitText(d.Buffer().Bytes()).Lines
		c.count = min(c.count, len(gitstate.DiffLines(gitstate.SplitText([]byte(c.theirs)).Lines, now)))
		c.version = v
	}
	if c.count == 0 {
		m.settleConflicts(d)
	}
	return c.count
}

type conflictToast struct{ doc *app.Document }

func (m *Model) settleConflicts(d *app.Document) {
	m.toasts.Dismiss(conflictToast{d}, m.now())
	m.dirty = true
	delete(m.conflicts, d)
	m.workspace.ConflictsResolved(d)
}

func conflictCount(n int) string {
	if n == 1 {
		return "1 conflict"
	}
	return strconv.Itoa(n) + " conflicts"
}

func (m *Model) conflictStatus() []plugin.OwnedSegment {
	t := m.currentTab()
	if t == nil || t.welcome || m.unresolved(t.doc) == 0 {
		return nil
	}
	d := t.doc
	return []plugin.OwnedSegment{{Owner: shellOwner, Segment: plugin.StatusSegment{
		ID: "shell.conflicts", Side: plugin.SideLeft, Priority: 95, Role: theme.GutterWarning, HasRole: true,
		Text:    func() string { return conflictCount(m.unresolved(d)) + " · Resolve" },
		OnClick: func() { m.resolveConflicts(d) },
	}}}
}

const historyBrokenStatus = "History not saving"

func (m *Model) historyStatus() []plugin.OwnedSegment {
	if m.workspace.HistoryError() == nil {
		return nil
	}
	return []plugin.OwnedSegment{{Owner: shellOwner, Segment: plugin.StatusSegment{
		ID: "shell.history", Side: plugin.SideLeft, Priority: 96, Role: theme.GutterWarning, HasRole: true,
		Text:    func() string { return historyBrokenStatus },
		OnClick: m.explainHistoryBroken,
	}}}
}

func (m *Model) warnHistoryBroken() {
	if m.workspace.HistoryError() == nil {
		m.historyWarned = false
		return
	}
	if !m.historyWarned {
		m.historyWarned = true
		m.explainHistoryBroken()
	}
}

func (m *Model) warnHistoryStranded() {
	err := m.workspace.HistoryMoveError()
	if err == nil || err == m.strandWarned {
		m.strandWarned = err
		return
	}
	m.strandWarned = err
	name := "the renamed note"
	var notMoved *app.HistoryNotMovedError
	if errors.As(err, &notMoved) {
		name = m.workspace.Rel(notMoved.Note)
	}
	m.toast(plugin.ToastWarn, "The earlier versions of "+name+" could not move with it ("+plugin.ErrorReason(err)+"). They are still kept and still listed for it; MDO moves them when it can.")
}

func (m *Model) explainHistoryBroken() {
	err := m.workspace.HistoryError()
	if err == nil {
		return
	}
	m.toast(plugin.ToastWarn, "MDO cannot keep earlier versions right now ("+plugin.ErrorReason(err)+"). Saves still reach your notes, but text that a save, reload or outside change replaces cannot be brought back.")
}

func (m *Model) resolveConflicts(d *app.Document) {
	if c := m.conflicts[d]; c != nil {
		m.openConflict(d, c.theirs)
	}
}

func (m *Model) conflictWarning(d *app.Document) string {
	n := m.unresolved(d)
	if n == 0 {
		return ""
	}
	return d.Name() + " still has " + conflictCount(n) + " with the version on disk. Saving keeps your text there; theirs stays in Compare with Previous Version."
}

func (m *Model) confirmConflictSave(t *tab, then func()) {
	d := t.doc
	m.confirm(shellOwner, plugin.ConfirmOptions{
		Title:   "Unresolved conflict",
		Message: m.conflictWarning(d),
		Buttons: []plugin.Button{{Label: "Resolve", Default: true}, {Label: "Save Anyway", Danger: true}, {Label: "Cancel"}},
		OnChoice: func(index int) {
			switch index {
			case 0:
				m.resolveConflicts(d)
			case 1:
				delete(m.conflicts, d)
				_ = m.saveTab(t, then)
			}
		},
	})
}
