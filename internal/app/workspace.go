package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/ports"
)

const maxDocumentBytes = vault.MaxNoteBytes

var (
	ErrUntitled      = errors.New("document has no file path yet")
	ErrIsDirectory   = errors.New("path is a directory")
	ErrBinaryFile    = errors.New("file looks binary (contains NUL bytes)")
	ErrNotRegular    = errors.New("not a regular file")
	ErrFileTooBig    = errors.New("file is larger than 64 MiB")
	ErrAlreadyOpen   = errors.New("another open document already uses that path")
	ErrExists        = errors.New("path already exists")
	ErrChangedOnDisk = errors.New("the file was changed outside MDO")
	ErrForeignDoc    = errors.New("document does not belong to this workspace")
	ErrVirtual       = errors.New("document is a read-only view with no file of its own")
	ErrStillWriting  = errors.New("an earlier save of this vault is still being written; try again in a moment")
	ErrNotKept       = errors.New("the file on disk could not be kept in history first")
	ErrMineNotKept   = errors.New("your version could not be kept in history first")
	ErrRetargeted    = errors.New("the link now points to a different file")
	ErrLooksBinary   = errors.New("it does not look like text, so it opened read-only")
)

type EventKind int

const (
	DocOpened EventKind = iota
	DocChanged
	DocSaved
	DocClosed
	DocRenamed
)

type Event struct {
	Kind      EventKind
	Doc       *Document
	Change    buffer.Change
	Autosaved bool
}

type Options struct {
	FS       ports.FS
	Clock    ports.Clock
	Root     string
	Settings func() settings.Settings
	StateDir string
	PID      int
	Alive    func(pid int) bool
	Ceilings []string
	History  ports.History
	Git      gitstate.Git
}

type Workspace struct {
	listings listings
	fs       ports.FS
	clock    ports.Clock
	root     string
	settings func() settings.Settings
	stateDir string
	started  time.Time
	pid      int
	alive    func(pid int) bool
	ceilings []string
	git      gitstate.Git
	queue    *writeQueue

	vault       *vault.Vault
	docs        []*Document
	nextID      int
	listeners   []func(Event)
	folders     map[string]struct{}
	autosaves   sync.WaitGroup
	autosaveMu  sync.Mutex
	finished    map[*Document]AutosaveResult
	settled     map[*Document]bool
	recoveryErr error
	session     string
	history     versionLog
	verified    time.Time
	showHidden  atomic.Bool
}

func NewWorkspace(o Options) *Workspace {
	w := &Workspace{
		fs:       o.FS,
		clock:    o.Clock,
		root:     cleanPath(o.Root),
		settings: o.Settings,
		nextID:   1,
		folders:  map[string]struct{}{},
		pid:      o.PID,
		alive:    o.Alive,
		ceilings: o.Ceilings,
		git:      o.Git,
		history:  versionLog{store: o.History},
	}
	if w.settings == nil {
		w.settings = settings.Default
	}
	if o.StateDir != "" {
		w.stateDir = cleanPath(o.StateDir)
	}
	w.history.exists = w.existsExactly
	w.started = w.now()
	w.session = newSessionID()
	w.vault = vault.New(decodingFS{w.fs}, w.root)
	w.syncVaultExclude()
	return w
}

func (w *Workspace) syncVaultExclude() {
	notes := w.settings().Notes
	w.vault.SetExclude(func(p string) bool {
		rel, ok := w.relative(p)
		return ok && notes.InTemplates(rel)
	})
}

func cleanPath(p string) string {
	return path.Clean(filepath.ToSlash(p))
}

func (w *Workspace) absolute(p string) string {
	p = filepath.ToSlash(p)
	if !path.IsAbs(p) && !filepath.IsAbs(p) {
		p = path.Join(w.root, p)
	}
	return path.Clean(p)
}

func (w *Workspace) now() time.Time {
	if w.clock == nil {
		return time.Now()
	}
	return w.clock.Now()
}

func (w *Workspace) Root() string { return w.root }

func (w *Workspace) Vault() *vault.Vault { return w.vault }

func (w *Workspace) ScanVault(ctx context.Context) error { return w.vault.Scan(ctx) }

func (w *Workspace) VaultRefresher() func(ctx context.Context) (bool, error) {
	w.syncVaultExclude()
	held := map[string]bool{}
	for _, d := range w.docs {
		if d.Modified() && d.Path() != "" {
			held[cleanPath(d.Path())] = true
		}
	}
	return func(ctx context.Context) (bool, error) {
		return w.vault.Refresh(ctx, func(p string) bool { return held[p] })
	}
}

func (w *Workspace) OnEvent(fn func(Event)) (cancel func()) {
	w.listeners = append(w.listeners, fn)
	i := len(w.listeners) - 1
	return func() { w.listeners[i] = nil }
}

func (w *Workspace) emit(e Event) {
	for i := 0; i < len(w.listeners); i++ {
		if fn := w.listeners[i]; fn != nil {
			fn(e)
		}
	}
}

func (w *Workspace) emitDoc(kind EventKind, d *Document) {
	w.emit(Event{Kind: kind, Doc: d})
}

func (w *Workspace) Documents() []*Document { return slices.Clone(w.docs) }

func (w *Workspace) Document(id int) *Document {
	for _, d := range w.docs {
		if d.id == id {
			return d
		}
	}
	return nil
}

func (w *Workspace) Find(p string) *Document {
	if p == "" {
		return nil
	}
	p = w.absolute(p)
	for _, d := range w.docs {
		if d.path == p {
			return d
		}
	}
	return nil
}

func (w *Workspace) owns(d *Document) bool {
	return d != nil && slices.Contains(w.docs, d)
}

func (w *Workspace) bufferOptions() buffer.Options {
	e := w.settings().Editor
	return buffer.Options{TabWidth: e.TabWidth, IndentWidth: e.TabWidth, UseTabs: !e.SoftTabs}
}

func (w *Workspace) addDocument(data []byte) *Document {
	d := newDocument(w.nextID, data, w.bufferOptions(), w.documentChanged)
	w.nextID++
	w.docs = append(w.docs, d)
	return d
}

func (w *Workspace) documentChanged(d *Document, c buffer.Change) {
	w.emit(Event{Kind: DocChanged, Doc: d, Change: c})
}

func (w *Workspace) Open(p string) (*Document, error) {
	p = w.absolute(p)
	if d := w.Find(p); d != nil {
		return d, nil
	}
	data, info, enc, err := w.readText(p)
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return nil, err
	}
	d := w.addDocument(data)
	d.path = p
	d.encoding = enc
	d.detectLanguage()
	if !missing {
		d.finalNewline = endsWithNewline(data)
		d.disk = snapshotOf(data, info)
		d.base = data
		d.outside = data
		w.pinTarget(d)
		if looksBinary(data) {
			d.binary = true
			d.buf.SetReadOnly(true)
		}
	}
	w.emitDoc(DocOpened, d)
	return d, nil
}

func (w *Workspace) readDocumentFile(p string) ([]byte, fs.FileInfo, error) {
	data, info, _, err := w.readText(p)
	return data, info, err
}

func (w *Workspace) readText(p string) ([]byte, fs.FileInfo, textEncoding, error) {
	data, info, err := w.readRaw(p)
	if err != nil {
		return nil, nil, utf8Text, err
	}
	text, enc, ok := decodeText(data)
	if !ok || bytes.IndexByte(text, 0) >= 0 {
		return nil, nil, utf8Text, &fs.PathError{Op: "open", Path: p, Err: ErrBinaryFile}
	}
	return text, info, enc, nil
}

func (w *Workspace) readRaw(p string) ([]byte, fs.FileInfo, error) {
	info, err := w.fs.Stat(p)
	if err != nil {
		return nil, nil, err
	}
	if info.IsDir() {
		return nil, nil, &fs.PathError{Op: "open", Path: p, Err: ErrIsDirectory}
	}
	if !info.Mode().IsRegular() {
		return nil, nil, &fs.PathError{Op: "open", Path: p, Err: ErrNotRegular}
	}
	if info.Size() > maxDocumentBytes {
		return nil, nil, &fs.PathError{Op: "open", Path: p, Err: ErrFileTooBig}
	}
	data, err := w.fs.ReadFile(p)
	if err != nil {
		return nil, nil, err
	}
	if len(data) > maxDocumentBytes {
		return nil, nil, &fs.PathError{Op: "open", Path: p, Err: ErrFileTooBig}
	}
	return data, info, nil
}

func (w *Workspace) New(content string) *Document {
	d := w.addDocument([]byte(content))
	d.untitledNumber = w.lowestFreeUntitledNumber()
	w.emitDoc(DocOpened, d)
	return d
}

func (w *Workspace) OpenVirtual(key, name, content, languageHint string) *Document {
	for _, d := range w.docs {
		if d.virtualKey == key {
			d.virtualName = name
			d.buf.SetReadOnly(false)
			if d.buf.Text() != content {
				d.buf.Load([]byte(content))
			}
			d.buf.MarkSaved()
			d.buf.SetReadOnly(true)
			return d
		}
	}
	d := w.addDocument([]byte(content))
	d.virtualKey, d.virtualName = key, name
	d.SetLanguage(markdown.DetectLanguage(languageHint, d.buf.Line(0)))
	d.buf.MarkSaved()
	d.buf.SetReadOnly(true)
	w.emitDoc(DocOpened, d)
	return d
}

func (w *Workspace) lowestFreeUntitledNumber() int {
	used := map[int]bool{}
	for _, d := range w.docs {
		if d.Untitled() {
			used[d.untitledNumber] = true
		}
	}
	n := 1
	for used[n] {
		n++
	}
	return n
}

func (w *Workspace) Save(d *Document) error { return w.save(d, false) }

func (w *Workspace) SaveAutomatically(d *Document) error { return w.save(d, true) }

func (w *Workspace) save(d *Document, automatic bool) error {
	if !w.owns(d) {
		return ErrForeignDoc
	}
	if d.virtualKey != "" {
		return ErrVirtual
	}
	if d.Untitled() {
		return ErrUntitled
	}
	if d.binary {
		return &fs.PathError{Op: "save", Path: d.path, Err: ErrLooksBinary}
	}
	if !w.WaitAutosaves() {
		return ErrStillWriting
	}
	if d.externallyChanged || (w.retargeted(d) || w.changedSince(d.path, d.disk)) && w.absorbDiskState(d, false, true) {
		return &fs.PathError{Op: "save", Path: d.path, Err: ErrChangedOnDisk}
	}
	if err := w.write(d); err != nil {
		return err
	}
	w.emit(Event{Kind: DocSaved, Doc: d, Autosaved: automatic})
	return nil
}

func (w *Workspace) write(d *Document) error {
	if !w.WaitAutosaves() {
		return ErrStillWriting
	}
	data := d.diskBytes()
	if err := w.keepTarget(d, d.path, data); err != nil {
		return err
	}
	if err := w.fs.MkdirAll(path.Dir(d.path)); err != nil {
		return err
	}
	if err := w.fs.WriteFile(d.path, encodeText(data, d.encoding)); err != nil {
		w.adoptFailedWrite(d, d.disk)
		return err
	}
	info, _ := w.fs.Stat(d.path)
	d.buf.MarkSaved()
	d.disk = snapshotOf(data, info)
	w.pinTarget(d)
	d.finalNewline = endsWithNewline(data)
	d.markInSyncWithDisk()
	w.indexNote(d.path, data, info)
	w.listings.added(d.path)
	w.forgetRecovery(d)
	w.keepSaved(d, data)
	return nil
}

func (w *Workspace) adoptFailedWrite(d *Document, before diskSnapshot) {
	if !w.changedSince(d.path, before) {
		return
	}
	data, info, err := w.readDocumentFile(d.path)
	if err != nil {
		return
	}
	d.disk = snapshotOf(data, info)
	d.diskIncomplete = true
	d.divergedFromDisk = true
}

func (w *Workspace) keepTarget(d *Document, p string, data []byte) error {
	if !w.KeepsVersions() || d.overwriteUnkept {
		d.overwriteUnkept = false
		return nil
	}
	if info, err := w.fs.Stat(p); errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || err == nil && info.IsDir() {
		return nil
	}
	theirs, _, err := w.readDocumentFile(p)
	if err != nil {
		return &fs.PathError{Op: "save", Path: p, Err: errors.Join(ErrNotKept, err)}
	}
	if bytes.Equal(theirs, data) {
		return nil
	}
	reason := history.Theirs
	if p == d.path && d.base != nil && bytes.Equal(theirs, d.base) {
		if d.historyStarted {
			return nil
		}
		reason = history.BeforeEditing
	}
	if err := w.keepVersion(p, theirs, reason); err != nil {
		return &fs.PathError{Op: "save", Path: p, Err: errors.Join(ErrNotKept, err)}
	}
	return nil
}

func (w *Workspace) OverwriteUnkept(d *Document) {
	if w.owns(d) {
		d.overwriteUnkept = true
	}
}

func (w *Workspace) indexNote(p string, data []byte, info fs.FileInfo) {
	if !w.indexable(p) {
		return
	}
	w.vault.Update(p, string(data))
	if info != nil {
		w.vault.SetModTime(p, info.ModTime())
	}
}

func (w *Workspace) indexable(p string) bool {
	return vault.IsNote(p) && w.inRoot(p)
}

func (w *Workspace) inRoot(p string) bool {
	return isBelow(p, w.root)
}

func isBelow(p, dir string) bool {
	if dir == "/" {
		return len(p) > 1 && strings.HasPrefix(p, "/")
	}
	return len(p) > len(dir)+1 && p[len(dir)] == '/' && strings.HasPrefix(p, dir)
}

func isAtOrBelow(p, dir string) bool {
	return p == dir || isBelow(p, dir)
}

func (w *Workspace) SaveAs(d *Document, p string) error {
	if !w.owns(d) {
		return ErrForeignDoc
	}
	if d.virtualKey != "" {
		return ErrVirtual
	}
	if p == "" {
		return ErrUntitled
	}
	p = w.absolute(p)
	if p == d.path {
		return w.Save(d)
	}
	if other := w.Find(p); other != nil {
		return fmt.Errorf("save as %s: %w", p, ErrAlreadyOpen)
	}
	if info, err := w.fs.Stat(p); err == nil && info.IsDir() {
		return fmt.Errorf("save as %s: %w", p, ErrIsDirectory)
	}
	previous := *d
	d.path, d.untitledNumber = p, 0
	if previous.Untitled() {
		d.finalNewline = true
	}
	if err := w.write(d); err != nil {
		d.path, d.untitledNumber, d.finalNewline = previous.path, previous.untitledNumber, previous.finalNewline
		return err
	}
	w.discardRecoveryFile(previous.recoveryFile)
	d.detectLanguage()
	w.emitDoc(DocRenamed, d)
	w.emitDoc(DocSaved, d)
	return nil
}

func (w *Workspace) SaveCopy(d *Document, p string) error {
	if !w.owns(d) {
		return ErrForeignDoc
	}
	if p == "" {
		return ErrUntitled
	}
	p = w.absolute(p)
	if w.Find(p) != nil {
		return fmt.Errorf("save a copy as %s: %w", p, ErrAlreadyOpen)
	}
	if info, err := w.fs.Stat(p); err == nil && info.IsDir() {
		return fmt.Errorf("save a copy as %s: %w", p, ErrIsDirectory)
	}
	data := d.buf.Bytes()
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, d.buf.LineEnding().String()...)
	}
	if err := w.keepTarget(d, p, data); err != nil {
		return err
	}
	if err := w.fs.MkdirAll(path.Dir(p)); err != nil {
		return err
	}
	if err := w.fs.WriteFile(p, encodeText(data, d.encoding)); err != nil {
		return err
	}
	info, _ := w.fs.Stat(p)
	w.indexNote(p, data, info)
	return nil
}

func (w *Workspace) Close(d *Document) {
	i := slices.Index(w.docs, d)
	if d == nil || i < 0 {
		return
	}
	w.docs = slices.Delete(w.docs, i, i+1)
	d.unsubscribe()
	w.discardRecoveryFile(d.recoveryFile)
	d.recoveryFile, d.recoveryVersion = "", 0
	w.emitDoc(DocClosed, d)
}

func (w *Workspace) CheckExternalChanges() []*Document {
	return w.CheckExternalChangesHolding(nil)
}

func (w *Workspace) CheckExternalChangesHolding(held func(*Document) bool) []*Document {
	w.settleAutosaves()
	verify := w.now().Sub(w.verified) >= verifyEvery
	if verify {
		w.verified = w.now()
	}
	var conflicted []*Document
	for _, d := range slices.Clone(w.docs) {
		if !d.Untitled() && !d.autosaving && w.owns(d) && w.absorbDiskState(d, held != nil && held(d), verify) {
			conflicted = append(conflicted, d)
		}
	}
	return conflicted
}

const verifyEvery = 15 * time.Second

func (w *Workspace) absorbDiskState(d *Document, held, verify bool) (conflict bool) {
	info, err := w.fs.Stat(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		w.noteDeletedOnDisk(d)
		return false
	}
	if err != nil || info.IsDir() {
		return false
	}
	retargeted := w.retargeted(d)
	if !retargeted && d.disk.trustStat(info, verify) {
		return false
	}
	data, read, enc, err := w.readText(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		w.noteDeletedOnDisk(d)
		return false
	}
	if err != nil || retargeted {
		d.disk = statSnapshot(info)
		if err == nil {
			d.disk = snapshotOf(data, read)
		}
		d.externallyChanged, d.autosaveHeld, d.divergedFromDisk = true, true, true
		d.heldForConflicts = false
		return true
	}
	seen := snapshotOf(data, read)
	if d.disk.exists && seen.hash == d.disk.hash {
		d.disk = seen
		return false
	}
	d.disk = seen
	if bytes.Equal(data, d.diskBytes()) {
		w.adoptMatchingDisk(d)
		d.base = data
		return false
	}
	if !d.Modified() && !held && w.lacksSavedEdits(d, data) {
		verdict := w.keptByGit(d.path, data)
		if verdict == mergeFreely && w.mergeOutside(d, data) {
			return false
		}
		d.savedEditsAtRisk = true
		d.putBackByGit = verdict == gitCopy
	} else if !d.Modified() && !held && w.keepVersion(d.path, d.diskBytes(), history.BeforeReload) == nil {
		before := d.buf.Text()
		d.loadUndoably(data)
		d.encoding = enc
		d.reloadedFrom = &before
		w.KeepVersion(d.path, data, history.Reloaded)
		w.indexNote(d.path, data, read)
		return false
	}
	d.externallyChanged = true
	d.autosaveHeld = true
	d.heldForConflicts = false
	d.divergedFromDisk = true
	return true
}

func (w *Workspace) noteDeletedOnDisk(d *Document) {
	if !d.disk.exists {
		return
	}
	d.disk = diskSnapshot{}
	d.divergedFromDisk = true
	d.deletedOnDisk = true
	d.externallyChanged = false
}

func (w *Workspace) adoptMatchingDisk(d *Document) {
	d.buf.MarkSaved()
	d.markInSyncWithDisk()
}

func (w *Workspace) Reload(d *Document) error {
	if !w.owns(d) {
		return ErrForeignDoc
	}
	if d.virtualKey != "" {
		return ErrVirtual
	}
	if d.Untitled() {
		return ErrUntitled
	}
	data, info, enc, err := w.readText(d.path)
	if err != nil {
		return err
	}
	if err := w.keepVersion(d.path, d.diskBytes(), history.BeforeReload); err != nil && !d.overwriteUnkept {
		return &fs.PathError{Op: "reload", Path: d.path, Err: errors.Join(ErrMineNotKept, err)}
	}
	d.overwriteUnkept = false
	w.KeepVersion(d.path, data, history.Reloaded)
	d.loadUndoably(data)
	d.encoding = enc
	d.disk = snapshotOf(data, info)
	w.pinTarget(d)
	w.indexNote(d.path, data, info)
	return nil
}

func (w *Workspace) KeepLocal(d *Document) {
	if d != nil {
		d.externallyChanged = false
		d.savedEditsAtRisk = false
		d.putBackByGit = false
		if d.retargetedTo != "" {
			w.pinTarget(d)
		}
	}
}

func (w *Workspace) resolvedTarget(p string) string {
	resolver, ok := w.fs.(pathResolver)
	if !ok {
		return ""
	}
	real, err := resolver.Resolve(p)
	if err != nil {
		return ""
	}
	return real
}

func (w *Workspace) pinTarget(d *Document) {
	d.target = w.resolvedTarget(d.path)
	d.retargetedTo = ""
}

func (w *Workspace) retargeted(d *Document) bool {
	if d.retargetedTo != "" {
		return true
	}
	if d.target == "" {
		return false
	}
	now := w.resolvedTarget(d.path)
	if now == "" || now == d.target {
		return false
	}
	d.retargetedTo = now
	return true
}

func (w *Workspace) AutosaveCandidates() []*Document {
	var out []*Document
	for _, d := range w.docs {
		if !d.Untitled() && d.Modified() && !d.externallyChanged && !d.deletedOnDisk && !d.autosaveHeld {
			out = append(out, d)
		}
	}
	return out
}

func pathHash(p string) [sha256.Size]byte { return sha256.Sum256([]byte(p)) }
