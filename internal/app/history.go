package app

import (
	"bytes"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/merge"
	"mdoffice/internal/ports"
)

type versionLog struct {
	mu       sync.Mutex
	store    ports.History
	latest   map[string]*history.Version
	labelled map[string]bool
	sealed   map[string]bool
	anchors  map[string][]byte
	failure  error
}

func (w *Workspace) SessionStarted() time.Time { return w.started }

func (w *Workspace) HasHistory() bool { return w.history.store != nil }

func (w *Workspace) KeepsVersions() bool {
	return w.history.store != nil && w.settings().History.Enabled
}

func (w *Workspace) HistoryDir() string {
	if w.history.store == nil {
		return ""
	}
	return w.history.store.Dir()
}

func (w *Workspace) KeepVersion(p string, data []byte, reason history.Reason) error {
	return w.keepVersion(p, data, reason)
}

func (w *Workspace) keepVersion(p string, data []byte, reason history.Reason) (err error) {
	if !w.KeepsVersions() || p == "" {
		return nil
	}
	abs := w.absolute(p)
	key := history.Key(abs)
	l := &w.history
	l.mu.Lock()
	defer l.mu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("history store failed: %v", r)
		}
		if err != nil {
			l.failure = err
		}
	}()
	latest, ok := l.latest[key]
	if !ok {
		if all := l.list(key); len(all) > 0 {
			latest = &all[0]
		}
	}
	v := history.NewVersion(w.now(), reason, data)
	decision := history.Decide(latest, v, w.started)
	decision = history.Coalesce(decision, l.sealed[key], func() bool {
		previous, err := l.store.Read(key, latest.ID)
		anchor, anchored := l.anchors[key]
		return err != nil || !anchored || history.RemovesMuch(previous, data) || history.RemovesMuch(anchor, data)
	})
	if reason != history.Saved {
		l.seal(key)
	}
	if decision == history.Skip {
		return nil
	}
	if decision == history.Replace {
		v.Since = latest.Start()
		v = v.Retimed(v.At)
	}
	l.label(key, abs)
	if err := l.store.Write(key, v.ID, data); err != nil {
		return err
	}
	l.failure = nil
	if reason == history.Saved {
		delete(l.sealed, key)
	}
	l.anchor(key, decision, reason, data)
	if decision == history.Replace {
		l.store.Remove(key, latest.ID)
	}
	if l.latest == nil {
		l.latest = map[string]*history.Version{}
	}
	l.latest[key] = &v
	for _, old := range history.Prune(l.list(key), v.At) {
		l.store.Remove(key, old.ID)
	}
	return nil
}

func (l *versionLog) label(key, origin string) {
	if l.labelled[key] {
		return
	}
	if l.labelled == nil {
		l.labelled = map[string]bool{}
	}
	if l.store.Label(key, origin) == nil {
		l.labelled[key] = true
	}
}

func (l *versionLog) anchor(key string, decision history.Decision, reason history.Reason, data []byte) {
	if l.anchors == nil {
		l.anchors = map[string][]byte{}
	}
	switch {
	case reason != history.Saved:
		delete(l.anchors, key)
	case decision == history.Add:
		l.anchors[key] = slices.Clone(data)
	}
}

func (l *versionLog) seal(key string) {
	if l.sealed == nil {
		l.sealed = map[string]bool{}
	}
	l.sealed[key] = true
}

func (l *versionLog) forget(key string) {
	delete(l.latest, key)
	delete(l.labelled, key)
	delete(l.sealed, key)
	delete(l.anchors, key)
}

func (w *Workspace) HistoryError() error {
	if !w.KeepsVersions() {
		return nil
	}
	l := &w.history
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.failure
}

func (w *Workspace) ClearVersions(folder string) int {
	if w.history.store == nil || folder == "" {
		return 0
	}
	folder = w.absolute(folder)
	l := &w.history
	l.mu.Lock()
	defer l.mu.Unlock()
	keys := map[string]bool{}
	for key, origin := range l.store.Origins() {
		if origin != "" && isBelow(origin, folder) {
			keys[key] = true
		}
	}
	for _, note := range notesBelow(w.vault, folder) {
		if key := history.Key(note); len(l.list(key)) > 0 {
			keys[key] = true
		}
	}
	cleared := 0
	for key := range keys {
		if l.store.Drop(key) == nil {
			cleared++
		}
		l.forget(key)
	}
	return cleared
}

func (l *versionLog) list(key string) []history.Version {
	stored, _ := l.store.List(key)
	var out []history.Version
	for _, s := range stored {
		if v, ok := history.Parse(s.Name, s.Size); ok {
			out = append(out, v)
		}
	}
	return history.Newest(out)
}

func (w *Workspace) Versions(p string) []history.Version {
	if w.history.store == nil || p == "" {
		return nil
	}
	l := &w.history
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.list(history.Key(w.absolute(p)))
}

func (w *Workspace) ReadVersion(p string, v history.Version) ([]byte, error) {
	return w.history.store.Read(history.Key(w.absolute(p)), v.ID)
}

func (w *Workspace) moveHistory(from, to string) {
	if w.history.store == nil {
		return
	}
	l := &w.history
	l.mu.Lock()
	defer l.mu.Unlock()
	oldKey, newKey := history.Key(from), history.Key(to)
	l.store.Move(oldKey, newKey)
	l.forget(oldKey)
	l.forget(newKey)
	if len(l.list(newKey)) > 0 {
		l.label(newKey, to)
	}
}

func (w *Workspace) keepSaved(d *Document, data []byte) {
	d.historyStarted = w.keepVersion(d.path, data, history.Saved) == nil
	d.base = slices.Clone(data)
}

type MergeResult struct {
	Theirs    string
	Conflicts int
}

func (w *Workspace) MergeWithDisk(d *Document) (MergeResult, error) {
	if !w.owns(d) {
		return MergeResult{}, ErrForeignDoc
	}
	if target, moved := d.Retargeted(); moved {
		return MergeResult{}, &fs.PathError{Op: "merge", Path: d.path, Err: fmt.Errorf("%w: the name now points to %s", ErrRetargeted, target)}
	}
	data, info, enc, err := w.readText(d.path)
	if err != nil {
		return MergeResult{}, err
	}
	mine := gitstate.SplitText(d.buf.Bytes())
	base := d.base
	if w.lacksSavedEdits(d, data) {
		base = d.outside
	}
	r := merge.Three(gitstate.SplitText(base).Lines, mine.Lines, gitstate.SplitText(data).Lines, d.prose())
	w.KeepVersion(d.path, d.diskBytes(), history.BeforeMerge)
	w.KeepVersion(d.path, data, history.Theirs)
	merged := joinLines(r.Mine, mine.FinalNewline)
	if merged != d.buf.Text() {
		if err := d.replaceAll(merged); err != nil {
			return MergeResult{}, err
		}
	}
	d.base = data
	d.outside = data
	d.encoding = enc
	d.disk = snapshotOf(data, info)
	d.externallyChanged = false
	d.savedEditsAtRisk = false
	d.putBackByGit = false
	d.autosaveHeld = r.Conflicts > 0
	d.heldForConflicts = d.autosaveHeld
	w.indexNote(d.path, []byte(merged), info)
	return MergeResult{Theirs: joinLines(r.Theirs, mine.FinalNewline), Conflicts: r.Conflicts}, nil
}

func (d *Document) prose() bool {
	return merge.ProseLanguage(d.md.Language(), d.path)
}

func (w *Workspace) lacksSavedEdits(d *Document, data []byte) bool {
	if d.outside == nil || bytes.Equal(d.outside, d.base) {
		return false
	}
	theirs := gitstate.SplitText(data).Lines
	r := merge.Three(gitstate.SplitText(d.outside).Lines, gitstate.SplitText(d.base).Lines, theirs, d.prose())
	return r.Conflicts > 0 || !slices.Equal(r.Mine, theirs)
}

func (w *Workspace) mergeOutside(d *Document, data []byte) bool {
	mine := gitstate.SplitText(d.buf.Bytes())
	r := merge.Three(gitstate.SplitText(d.outside).Lines, mine.Lines, gitstate.SplitText(data).Lines, d.prose())
	if r.Conflicts > 0 || r.Shared > 0 {
		return false
	}
	before := d.buf.Text()
	if w.keepVersion(d.path, d.diskBytes(), history.BeforeMerge) != nil || w.keepVersion(d.path, data, history.Theirs) != nil {
		return false
	}
	if err := d.replaceAll(joinLines(r.Mine, mine.FinalNewline)); err != nil {
		return false
	}
	if err := w.write(d); err != nil {
		return false
	}
	d.outside = slices.Clone(data)
	d.mergedOutside = &before
	return true
}

func (w *Workspace) ConflictsResolved(d *Document) {
	if !w.owns(d) || !d.heldForConflicts || d.externallyChanged || d.deletedOnDisk {
		return
	}
	d.autosaveHeld = false
	d.heldForConflicts = false
}

func joinLines(lines []string, finalNewline bool) string {
	text := strings.Join(lines, "\n")
	if finalNewline && len(lines) > 0 {
		text += "\n"
	}
	return text
}
