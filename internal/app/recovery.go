package app

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	recoveryFolder       = "recovery"
	recoveryTextSuffix   = ".md"
	recoveryRecordSuffix = ".json"
	recoveryNameLimit    = 48
)

type Recovery struct {
	File         string
	OriginalPath string
	SavedAt      time.Time
	Vault        string
	pid          int
	session      string
}

type recoveryRecord struct {
	Path    string `json:"path"`
	SavedAt string `json:"saved_at"`
	PID     int    `json:"pid,omitempty"`
	Vault   string `json:"vault,omitempty"`
	Session string `json:"session,omitempty"`
}

func (w *Workspace) recoveryDir() string {
	return path.Join(w.stateDir, recoveryFolder)
}

func recoveryRecordFile(textFile string) string {
	return strings.TrimSuffix(textFile, recoveryTextSuffix) + recoveryRecordSuffix
}

func (w *Workspace) recoveryFileFor(d *Document) string {
	identity := d.path
	if d.Untitled() {
		identity = fmt.Sprintf("untitled:%d:%d", w.started.UnixNano(), d.id)
	}
	if w.pid != 0 {
		identity += fmt.Sprintf("\x00%d\x00%s", w.pid, w.session)
	}
	hash := pathHash(identity)
	name := sanitiseRecoveryName(strings.TrimSuffix(d.Name(), recoveryTextSuffix))
	return path.Join(w.recoveryDir(), name+"-"+hex.EncodeToString(hash[:4])+recoveryTextSuffix)
}

func sanitiseRecoveryName(name string) string {
	var b strings.Builder
	for _, r := range name {
		if b.Len() >= recoveryNameLimit {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "document"
	}
	return b.String()
}

func (w *Workspace) WriteRecovery() (written []string) {
	defer func() { recover() }()
	if w.stateDir == "" {
		return nil
	}
	w.recoveryErr = nil
	var docs []*Document
	for _, d := range slices.Clone(w.docs) {
		if file, ok := w.writeRecoveryFor(d); ok {
			written = append(written, file)
			docs = append(docs, d)
		} else if d != nil && d.Modified() && w.recoveryErr == nil {
			w.recoveryErr = fmt.Errorf("could not keep %s", d.Name())
		}
	}
	w.FlushRecovery()
	if w.queue == nil {
		return written
	}
	kept := written[:0]
	for i, file := range written {
		if err := w.queue.failure(file, recoveryRecordFile(file)); err != nil {
			if w.recoveryErr == nil {
				w.recoveryErr = err
			}
			docs[i].recoveryFile, docs[i].recoveryVersion = "", 0
			continue
		}
		kept = append(kept, file)
	}
	return kept
}

func (w *Workspace) RecoveryError() error { return w.recoveryErr }

func (w *Workspace) ReleaseRecovery() {
	defer func() { recover() }()
	w.FlushRecovery()
	for _, d := range w.docs {
		if d == nil || d.recoveryFile == "" {
			continue
		}
		record := recoveryRecordFile(d.recoveryFile)
		data, err := w.fs.ReadFile(record)
		if err != nil {
			continue
		}
		var r recoveryRecord
		if json.Unmarshal(data, &r) != nil {
			continue
		}
		r.PID, r.Session = 0, ""
		if out, err := json.Marshal(r); err == nil {
			_ = w.fs.WriteFile(record, out)
		}
	}
}

func (w *Workspace) SnapshotRecovery() (written []string) {
	defer func() { recover() }()
	if w.stateDir == "" {
		return nil
	}
	w.recoveryErr = nil
	if w.queue != nil {
		for _, d := range w.docs {
			if d == nil || d.recoveryFile == "" {
				continue
			}
			if err := w.queue.failure(d.recoveryFile, recoveryRecordFile(d.recoveryFile)); err != nil {
				w.recoveryErr = err
				d.recoveryVersion = 0
			}
		}
	}
	for _, d := range slices.Clone(w.docs) {
		switch {
		case d.Modified() && d.recoveryVersion != d.buf.Version():
			if file, ok := w.writeRecoveryFor(d); ok {
				written = append(written, file)
			}
		case !d.Modified() && d.recoveryFile != "":
			w.forgetRecovery(d)
		}
	}
	return written
}

func (w *Workspace) RecoveryInBackground() {
	if w.queue == nil {
		w.queue = newWriteQueue(w.fs)
	}
}

func (w *Workspace) FlushRecovery() {
	if w.queue != nil {
		w.queue.wait()
	}
}

func (w *Workspace) DiscardAllRecovery() {
	for _, d := range w.docs {
		w.forgetRecovery(d)
	}
	w.FlushRecovery()
}

func (w *Workspace) writeFiles(jobs ...fileJob) {
	if w.queue != nil {
		w.queue.push(jobs...)
		return
	}
	for _, job := range jobs {
		job.run(w.fs)
	}
}

func (w *Workspace) writeRecoveryFor(d *Document) (file string, ok bool) {
	defer func() {
		if recover() != nil {
			file, ok = "", false
		}
	}()
	if d == nil || !d.Modified() {
		return "", false
	}
	file = w.recoveryFileFor(d)
	record, err := json.Marshal(recoveryRecord{Path: d.path, SavedAt: w.now().Format(time.RFC3339), PID: w.pid, Vault: w.root, Session: w.session})
	if err != nil {
		return "", false
	}
	if err := w.fs.MkdirAll(w.recoveryDir()); err != nil {
		w.recoveryErr = err
		return "", false
	}
	if w.queue == nil {
		if err := w.fs.WriteFile(file, d.buf.Bytes()); err != nil {
			w.recoveryErr = err
			return "", false
		}
		if err := w.fs.WriteFile(recoveryRecordFile(file), record); err != nil {
			w.fs.Remove(file)
			w.recoveryErr = err
			return "", false
		}
	} else {
		w.writeFiles(fileJob{path: file, render: d.buf.Snapshot().Bytes}, fileJob{path: recoveryRecordFile(file), data: record})
	}
	d.recoveryFile = file
	d.recoveryVersion = d.buf.Version()
	return file, true
}

func (w *Workspace) Recoveries() []Recovery {
	if w.stateDir == "" {
		return nil
	}
	var out []Recovery
	w.fs.Walk(w.recoveryDir(), func(p string, _ fs.FileInfo) error {
		if r, ok := w.readRecovery(cleanPath(p)); ok && !w.liveElsewhere(r) {
			out = append(out, r)
		}
		return nil
	})
	slices.SortFunc(out, func(a, b Recovery) int { return strings.Compare(a.File, b.File) })
	return out
}

func (w *Workspace) readRecovery(recordFile string) (Recovery, bool) {
	if !strings.HasSuffix(recordFile, recoveryRecordSuffix) {
		return Recovery{}, false
	}
	textFile := strings.TrimSuffix(recordFile, recoveryRecordSuffix) + recoveryTextSuffix
	if !w.exists(textFile) {
		return Recovery{}, false
	}
	data, err := w.fs.ReadFile(recordFile)
	if err != nil {
		return Recovery{}, false
	}
	var record recoveryRecord
	if json.Unmarshal(data, &record) != nil {
		return Recovery{}, false
	}
	savedAt, _ := time.Parse(time.RFC3339, record.SavedAt)
	return Recovery{File: textFile, OriginalPath: record.Path, SavedAt: savedAt, Vault: record.Vault, pid: record.PID, session: record.Session}, true
}

func (w *Workspace) liveElsewhere(r Recovery) bool {
	if r.pid == 0 || w.pid == 0 {
		return false
	}
	if r.pid == w.pid {
		return r.session == "" || r.session == w.session
	}
	return w.alive != nil && w.alive(r.pid)
}

func (w *Workspace) RecoveryFor(p string) (Recovery, bool) {
	if p == "" {
		return Recovery{}, false
	}
	p = w.absolute(p)
	var newest Recovery
	found := false
	for _, r := range w.Recoveries() {
		if r.OriginalPath == p && (!found || r.SavedAt.After(newest.SavedAt)) {
			newest, found = r, true
		}
	}
	return newest, found
}

func (w *Workspace) ApplyRecovery(d *Document, r Recovery) error {
	if !w.owns(d) {
		return ErrForeignDoc
	}
	data, err := w.fs.ReadFile(r.File)
	if err != nil {
		return err
	}
	if recovered := strings.TrimPrefix(string(data), "\uFEFF"); recovered != d.buf.Text() {
		if err := d.replaceAll(recovered); err != nil {
			return err
		}
	}
	if d.recoveryFile == r.File {
		d.recoveryFile = ""
	}
	if d.Modified() && !w.keptSafetyCopy(d, r.File) {
		return nil
	}
	return w.DiscardRecovery(r)
}

func (w *Workspace) keptSafetyCopy(d *Document, old string) bool {
	file, ok := w.writeRecoveryFor(d)
	if !ok || file == old {
		return false
	}
	w.FlushRecovery()
	if w.queue != nil && w.queue.failure(file, recoveryRecordFile(file)) != nil {
		d.recoveryFile, d.recoveryVersion = "", 0
		return false
	}
	return true
}

func (w *Workspace) DiscardRecovery(r Recovery) error {
	if w.stateDir == "" || !isBelow(cleanPath(r.File), w.recoveryDir()) {
		return fmt.Errorf("discard %s: not a recovery file", r.File)
	}
	w.fs.Remove(recoveryRecordFile(r.File))
	if err := w.fs.Remove(r.File); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (w *Workspace) discardRecoveryFile(file string) {
	if file == "" {
		return
	}
	w.writeFiles(fileJob{path: recoveryRecordFile(file), remove: true}, fileJob{path: file, remove: true})
}

func (w *Workspace) forgetRecovery(d *Document) {
	w.discardRecoveryFile(d.recoveryFile)
	d.recoveryFile, d.recoveryVersion = "", 0
	if w.stateDir != "" {
		w.discardRecoveryFile(w.recoveryFileFor(d))
	}
}

func newSessionID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b[:])
}
