package app

import (
	"crypto/sha256"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
)

type diskSnapshot struct {
	exists     bool
	modTime    time.Time
	size       int64
	hash       [sha256.Size]byte
	identified bool
	inode      uint64
	ctime      int64
}

func snapshotOf(data []byte, info fs.FileInfo) diskSnapshot {
	s := diskSnapshot{exists: true, size: int64(len(data)), hash: sha256.Sum256(data)}
	if info != nil {
		s.modTime = info.ModTime()
		s.inode, s.ctime, s.identified = fileIdentity(info)
	}
	return s
}

func statSnapshot(info fs.FileInfo) diskSnapshot {
	s := diskSnapshot{exists: true, size: info.Size(), modTime: info.ModTime()}
	s.inode, s.ctime, s.identified = fileIdentity(info)
	return s
}

func (s diskSnapshot) same(o diskSnapshot) bool {
	return s.exists == o.exists && s.size == o.size && s.hash == o.hash && s.modTime.Equal(o.modTime)
}

func (s diskSnapshot) sameStat(info fs.FileInfo) bool {
	if !s.exists || s.size != info.Size() || !s.modTime.Equal(info.ModTime()) {
		return false
	}
	inode, ctime, ok := fileIdentity(info)
	return !ok || !s.identified || inode == s.inode && ctime == s.ctime
}

const verifyContentBelow = 8 << 20

func (s diskSnapshot) trustStat(info fs.FileInfo, verify bool) bool {
	return s.sameStat(info) && ((!verify && s.identified) || info.Size() > verifyContentBelow)
}

type bufferLines struct{ b *buffer.Buffer }

func (s bufferLines) Len() int          { return s.b.LineCount() }
func (s bufferLines) Line(i int) string { return s.b.Line(i) }

type Document struct {
	id             int
	path           string
	untitledNumber int
	virtualKey     string
	virtualName    string

	buf *buffer.Buffer
	md  *markdown.Cache

	finalNewline      bool
	encoding          textEncoding
	disk              diskSnapshot
	externallyChanged bool
	divergedFromDisk  bool
	deletedOnDisk     bool
	recoveryFile      string
	recoveryVersion   uint64
	autosaving        bool
	autosaveHeld      bool
	heldForConflicts  bool
	base              []byte
	outside           []byte
	historyStarted    bool
	overwriteUnkept   bool
	autosaveUnkept    bool
	reloadedFrom      *string
	mergedOutside     *string
	savedEditsAtRisk  bool
	putBackByGit      bool
	diskIncomplete    bool
	target            string
	draft             bool
	retargetedTo      string
	binary            bool

	unsubscribe func()
}

func newDocument(id int, data []byte, opts buffer.Options, notify func(*Document, buffer.Change)) *Document {
	d := &Document{id: id, buf: buffer.NewFromBytes(data, opts), finalNewline: true}
	d.md = markdown.NewCache(bufferLines{d.buf})
	d.unsubscribe = d.buf.OnChange(func(c buffer.Change) {
		d.md.Invalidate(c.FirstLine, c.OldLastLine, c.NewLastLine)
		notify(d, c)
	})
	return d
}

func (d *Document) ID() int { return d.id }

func (d *Document) Path() string { return d.path }

func (d *Document) Name() string {
	if d.virtualKey != "" {
		return d.virtualName
	}
	if d.Untitled() {
		return "Untitled-" + strconv.Itoa(d.untitledNumber)
	}
	return path.Base(d.path)
}

func (d *Document) Untitled() bool { return d.path == "" }

func (d *Document) Virtual() string { return d.virtualKey }

func (d *Document) AutosaveWaitsToKeep() bool { return d.autosaveUnkept }

func (d *Document) Modified() bool {
	if d.virtualKey != "" {
		return false
	}
	if d.buf.Modified() || d.divergedFromDisk {
		return true
	}
	return d.Untitled() && !d.empty() && !d.draft
}

func (d *Document) MarkDraft() { d.draft = true }

func (d *Document) empty() bool {
	return d.buf.LineCount() == 1 && d.buf.Line(0) == ""
}

func (d *Document) Buffer() *buffer.Buffer { return d.buf }

func (d *Document) Markdown() *markdown.Cache { return d.md }

func (d *Document) detectLanguage() {
	d.SetLanguage(markdown.DetectLanguage(d.path, d.buf.Line(0)))
}

func (d *Document) SetLanguage(lang string) {
	d.md.SetLanguage(lang)
	if markdown.WantsHardTabs(lang) {
		opts := d.buf.Options()
		opts.UseTabs = true
		d.buf.SetOptions(opts)
	}
}

func (d *Document) ExternallyChanged() bool { return d.externallyChanged }

func (d *Document) DeletedOnDisk() bool { return d.deletedOnDisk }

func (d *Document) Apply(edits []buffer.Edit) error {
	d.buf.BreakUndo()
	err := d.buf.ApplyEdits(edits)
	d.buf.BreakUndo()
	return err
}

func (d *Document) ReplaceLines(first, last int, lines []string) error {
	if first < 0 || last < first || last >= d.buf.LineCount() {
		return buffer.ErrBadRange
	}
	cursor := d.buf.Cursor()
	if err := d.Apply([]buffer.Edit{d.lineReplacement(first, last, lines)}); err != nil {
		return err
	}
	if cursor.Line >= first && cursor.Line <= last {
		d.buf.MoveTo(buffer.Pos{Line: replacedCursorLine(cursor.Line, first, len(lines)), Col: cursor.Col}, false)
	}
	return nil
}

func replacedCursorLine(line, first, replacementCount int) int {
	if replacementCount == 0 {
		return first
	}
	return min(line, first+replacementCount-1)
}

func (d *Document) lineReplacement(first, last int, lines []string) buffer.Edit {
	start := buffer.Pos{Line: first}
	end := buffer.Pos{Line: last, Col: len(d.buf.Line(last))}
	if len(lines) > 0 {
		return buffer.Edit{Range: buffer.Range{Start: start, End: end}, Text: strings.Join(lines, "\n")}
	}
	switch {
	case last < d.buf.LineCount()-1:
		end = buffer.Pos{Line: last + 1}
	case first > 0:
		start = buffer.Pos{Line: first - 1, Col: len(d.buf.Line(first - 1))}
	}
	return buffer.Edit{Range: buffer.Range{Start: start, End: end}}
}

func (d *Document) replaceAll(text string) error {
	return d.Apply([]buffer.Edit{{Range: buffer.Range{End: d.buf.End()}, Text: text}})
}

func (d *Document) load(data []byte) {
	cursor := d.buf.Cursor()
	d.buf.Load(data)
	d.buf.MoveTo(cursor, false)
	d.buf.BreakUndo()
	d.loaded(data)
}

func (d *Document) loadUndoably(data []byte) {
	fresh := buffer.NewFromBytes(data, d.buf.Options())
	if d.buf.HasByteOrderMark() != fresh.HasByteOrderMark() || d.buf.LineEnding() != fresh.LineEnding() || d.buf.MixedLineEndings() || fresh.MixedLineEndings() || d.buf.ReadOnly() {
		d.load(data)
		return
	}
	cursor := d.buf.Cursor()
	d.buf.BreakUndo()
	if d.replaceAll(fresh.Text()) != nil {
		d.load(data)
		return
	}
	d.buf.MoveTo(d.buf.Clamp(cursor), false)
	d.buf.MarkSaved()
	d.loaded(data)
}

func (d *Document) loaded(data []byte) {
	d.finalNewline = endsWithNewline(data)
	d.base = slices.Clone(data)
	d.outside = d.base
	d.markInSyncWithDisk()
}

func (d *Document) TakeMergedOutside() (string, bool) {
	if d.mergedOutside == nil {
		return "", false
	}
	text := *d.mergedOutside
	d.mergedOutside = nil
	return text, true
}

func (d *Document) TakeReloadedFrom() (string, bool) {
	if d.reloadedFrom == nil {
		return "", false
	}
	text := *d.reloadedFrom
	d.reloadedFrom = nil
	return text, true
}

func (d *Document) Base() string { return string(d.base) }

func (d *Document) DiskIncomplete() bool { return d.diskIncomplete }

func (d *Document) LooksBinary() bool { return d.binary }

func (d *Document) Retargeted() (string, bool) { return d.retargetedTo, d.retargetedTo != "" }

func (d *Document) SavedEditsAtRisk() bool { return d.savedEditsAtRisk }

func (d *Document) PutBackByGit() bool { return d.savedEditsAtRisk && d.putBackByGit }

func (d *Document) markInSyncWithDisk() {
	d.savedEditsAtRisk = false
	d.putBackByGit = false
	d.autosaveHeld = false
	d.heldForConflicts = false
	d.externallyChanged = false
	d.divergedFromDisk = false
	d.deletedOnDisk = false
	d.diskIncomplete = false
}

func (d *Document) diskBytes() []byte {
	data := d.buf.Bytes()
	if d.finalNewline && len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, d.buf.LineEnding().String()...)
	}
	return data
}

func endsWithNewline(data []byte) bool {
	return len(data) == 0 || data[len(data)-1] == '\n'
}
