package ui

import (
	"strconv"
	"time"

	"mdoffice/internal/app"
	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

func (h *host) KeepVersion(path string, data []byte, reason history.Reason) {
	h.m.workspace.KeepVersion(path, data, reason)
}

func (h *host) LocalVersions(path string) []history.Version { return h.m.workspace.Versions(path) }

func (h *host) ReadLocalVersion(path string, v history.Version) ([]byte, error) {
	return h.m.workspace.ReadVersion(path, v)
}

func (h *host) SessionStarted() time.Time { return h.m.workspace.SessionStarted() }

func (m *Model) noteReloaded(d *app.Document) {
	text := "Reloaded " + d.Name() + " — changed outside MDO"
	if keys := m.shownKeys("editor.undo"); keys != "" {
		text += " · " + keys + " undoes it"
	}
	before, ok := d.TakeReloadedFrom()
	if !ok {
		m.toast(plugin.ToastInfo, text)
		return
	}
	m.toastWithAction(plugin.ToastInfo, text, viewChangesLabel, func() {
		m.hostFor(shellOwner).OpenCompare(plugin.CompareRequest{
			Title: d.Name(), BeforeLabel: "Before reload", AfterLabel: "Now", Before: before, Doc: d, Restore: true, UseLabel: "use this",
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
	conflicts := "1 place"
	if r.Conflicts > 1 {
		conflicts = strconv.Itoa(r.Conflicts) + " places"
	}
	m.toast(plugin.ToastWarn, "You and someone else changed the same text in "+conflicts+": pick which to keep.")
	m.hostFor(shellOwner).OpenCompare(plugin.CompareRequest{
		Title: d.Name(), BeforeLabel: "Theirs (on disk)", AfterLabel: "Yours",
		Before: r.Theirs, Doc: d, UseLabel: "use theirs", KeepLabel: "keep mine",
	})
}
