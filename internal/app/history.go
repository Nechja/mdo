package app

import (
	"bytes"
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
	mu     sync.Mutex
	store  ports.History
	latest map[string]*history.Version
}

func (w *Workspace) SessionStarted() time.Time { return w.started }

func (w *Workspace) HasHistory() bool { return w.history.store != nil }

func (w *Workspace) KeepVersion(p string, data []byte, reason history.Reason) {
	if w.history.store == nil || p == "" {
		return
	}
	defer func() { recover() }()
	key := history.Key(w.absolute(p))
	l := &w.history
	l.mu.Lock()
	defer l.mu.Unlock()
	latest, ok := l.latest[key]
	if !ok {
		if all := l.list(key); len(all) > 0 {
			latest = &all[0]
		}
	}
	v := history.NewVersion(w.now(), reason, data)
	decision := history.Decide(latest, v, w.started)
	if decision == history.Skip {
		return
	}
	if decision == history.Replace {
		v = v.Retimed(latest.At)
	}
	if l.store.Write(key, v.ID, data) != nil {
		return
	}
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
	delete(l.latest, oldKey)
	delete(l.latest, newKey)
}

func (w *Workspace) keepSaved(d *Document, data []byte) {
	if !d.historyStarted && d.base != nil && !bytes.Equal(d.base, data) {
		w.KeepVersion(d.path, d.base, history.BeforeEditing)
	}
	d.historyStarted = true
	w.KeepVersion(d.path, data, history.Saved)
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
	data, info, err := w.readDocumentFile(d.path)
	if err != nil {
		return MergeResult{}, err
	}
	mine := gitstate.SplitText(d.buf.Bytes())
	r := merge.Three(gitstate.SplitText(d.base).Lines, mine.Lines, gitstate.SplitText(data).Lines)
	w.KeepVersion(d.path, d.diskBytes(), history.BeforeMerge)
	w.KeepVersion(d.path, data, history.Reloaded)
	merged := joinLines(r.Mine, mine.FinalNewline)
	if merged != d.buf.Text() {
		if err := d.replaceAll(merged); err != nil {
			return MergeResult{}, err
		}
	}
	d.base = data
	d.disk = snapshotOf(data, info)
	d.externallyChanged = false
	d.autosaveHeld = r.Conflicts > 0
	w.indexNote(d.path, []byte(merged), info)
	return MergeResult{Theirs: joinLines(r.Theirs, mine.FinalNewline), Conflicts: r.Conflicts}, nil
}

func joinLines(lines []string, finalNewline bool) string {
	text := strings.Join(lines, "\n")
	if finalNewline && len(lines) > 0 {
		text += "\n"
	}
	return text
}
