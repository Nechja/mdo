package app

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"mdoffice/internal/core/settings"
)

type AutosavePolicy struct {
	Mode  string
	Delay time.Duration
}

func AutosavePolicyFrom(a settings.Autosave) AutosavePolicy {
	return AutosavePolicy{Mode: a.Mode, Delay: a.Delay()}
}

func (p AutosavePolicy) DueAfterEdit(lastEdit, now time.Time) bool {
	return p.Mode == settings.AutosaveAfterDelay && !lastEdit.IsZero() && now.Sub(lastEdit) >= p.Delay
}

func (p AutosavePolicy) OnFocusLoss() bool {
	return p.Mode == settings.AutosaveFocusChange
}

func (p AutosavePolicy) Enabled() bool {
	return p.Mode == settings.AutosaveAfterDelay || p.Mode == settings.AutosaveFocusChange
}

type AutosaveJob struct {
	doc      *Document
	path     string
	data     []byte
	encoding textEncoding
	version  uint64
	expected diskSnapshot
}

func (j AutosaveJob) Doc() *Document { return j.doc }

type AutosaveResult struct {
	job      AutosaveJob
	info     fs.FileInfo
	err      error
	conflict bool
}

func (r AutosaveResult) Doc() *Document { return r.job.doc }

func (r AutosaveResult) Err() error { return r.err }

func (r AutosaveResult) Conflict() bool { return r.conflict }

func (w *Workspace) BeginAutosave(d *Document) (AutosaveJob, bool) {
	if !w.owns(d) || d.autosaving || d.autosaveHeld || d.Untitled() || !d.Modified() || d.externallyChanged || d.deletedOnDisk || d.binary || w.retargeted(d) {
		return AutosaveJob{}, false
	}
	data := d.diskBytes()
	d.autosaveUnkept = !w.changedSince(d.path, d.disk) && w.keepTarget(d, d.path, data) != nil
	if d.autosaveUnkept {
		return AutosaveJob{}, false
	}
	d.autosaving = true
	w.autosaves.Add(1)
	return AutosaveJob{doc: d, path: d.path, data: data, encoding: d.encoding, version: d.buf.Version(), expected: d.disk}, true
}

func (w *Workspace) RunAutosave(job AutosaveJob) (result AutosaveResult) {
	defer w.autosaves.Done()
	defer w.noteAutosaveDone(&result)
	result.job = job
	defer func() {
		if r := recover(); r != nil {
			result.err = fmt.Errorf("autosave failed: %v", r)
		}
	}()
	if w.changedSince(job.path, job.expected) {
		result.conflict = true
		return result
	}
	if result.err = w.fs.WriteFile(job.path, encodeText(job.data, job.encoding)); result.err != nil {
		return result
	}
	result.info, _ = w.fs.Stat(job.path)
	return result
}

func (w *Workspace) changedSince(p string, expected diskSnapshot) bool {
	info, err := w.fs.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return expected.exists
	}
	if err != nil || info.IsDir() {
		return false
	}
	if !expected.exists {
		return true
	}
	if expected.trustStat(info, true) {
		return false
	}
	data, info, err := w.readDocumentFile(p)
	if err != nil {
		return true
	}
	return snapshotOf(data, info).hash != expected.hash
}

func (w *Workspace) noteAutosaveDone(r *AutosaveResult) {
	w.autosaveMu.Lock()
	defer w.autosaveMu.Unlock()
	if w.finished == nil {
		w.finished = map[*Document]AutosaveResult{}
	}
	w.finished[r.job.doc] = *r
}

func (w *Workspace) settleAutosaves() {
	w.autosaveMu.Lock()
	done := w.finished
	w.finished = nil
	w.autosaveMu.Unlock()
	for d, r := range done {
		if w.settled == nil {
			w.settled = map[*Document]bool{}
		}
		w.settled[d] = w.applyAutosave(r)
	}
}

func (w *Workspace) FinishAutosave(r AutosaveResult) (saved bool) {
	d := r.job.doc
	w.settleAutosaves()
	saved, ok := w.settled[d]
	if !ok {
		return false
	}
	delete(w.settled, d)
	return saved
}

func (w *Workspace) applyAutosave(r AutosaveResult) (saved bool) {
	d := r.job.doc
	d.autosaving = false
	if r.err != nil && w.owns(d) && d.path == r.job.path && d.disk.same(r.job.expected) {
		w.adoptFailedWrite(d, r.job.expected)
	}
	if r.err != nil || r.conflict || !w.owns(d) || d.path != r.job.path || !d.disk.same(r.job.expected) {
		return false
	}
	d.disk = snapshotOf(r.job.data, r.info)
	w.indexNote(d.path, r.job.data, r.info)
	if d.buf.Version() != r.job.version {
		return false
	}
	d.buf.MarkSaved()
	d.finalNewline = endsWithNewline(r.job.data)
	d.markInSyncWithDisk()
	w.forgetRecovery(d)
	w.keepSaved(d, r.job.data)
	w.emit(Event{Kind: DocSaved, Doc: d, Autosaved: true})
	return true
}

func (w *Workspace) WaitAutosaves() bool {
	done := make(chan struct{})
	go func() {
		w.autosaves.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(autosaveWait):
		return false
	}
	w.settleAutosaves()
	return true
}

var autosaveWait = 2 * time.Second
