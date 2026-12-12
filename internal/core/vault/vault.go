package vault

import (
	"context"
	"io/fs"
	"path"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/ports"
)

type NoteInfo struct {
	Path string

	Title   string
	Aliases []string

	Tags []string

	ModTime time.Time
}

type note struct {
	path    string
	relPath string
	relFold string
	rel     string
	relDir  string
	base    string
	depth   int

	content   string
	lineOff   []int32
	doc       *mdlink.Doc
	title     string
	titleFold string
	aliases   []string
	tags      []string
	tagsFold  []string
	modTime   time.Time

	links []linkRef
	out   []*note
}

type linkRef struct {
	target           string
	line, start, end int32
	kind             mdlink.Kind
	external         bool
}

func refsOf(links []mdlink.Link) []linkRef {
	if len(links) == 0 {
		return nil
	}
	out := make([]linkRef, len(links))
	for i, l := range links {
		out[i] = linkRef{target: l.Target, line: int32(l.Line), start: int32(l.Start), end: int32(l.End), kind: l.Kind, external: l.External}
	}
	return out
}

func (n *note) fullLinks() []mdlink.Link {
	return mdlink.Parse(n.content).Links
}

func (n *note) linkAt(i int) mdlink.Link {
	r := n.links[i]
	if r.line > 0 {
		d := &mdlink.Doc{}
		mdlink.ParseLine(d, n.line(int(r.line)), int(r.line), mdlink.State{})
		for _, l := range d.Links {
			if l.Start != int(r.start) || l.End != int(r.end) || l.Kind != r.kind {
				continue
			}
			if l.Ref != "" {
				def, ok := n.doc.Refs[l.Ref]
				if !ok {
					break
				}
				mdlink.ResolveRef(&l, def)
			}
			if l.Target == r.target && l.External == r.external {
				return l
			}
			break
		}
	}
	return n.fullLinks()[i]
}

type Vault struct {
	fs   ports.FS
	root string

	mu      sync.RWMutex
	notes   map[string]*note
	byPath  map[string]*note
	byName  map[string][]*note
	byAlias map[string][]*note

	back map[*note][]*note

	stamps map[string]uint64

	exclude func(p string) bool
}

func (v *Vault) SetExclude(exclude func(p string) bool) {
	v.mu.Lock()
	v.exclude = exclude
	v.mu.Unlock()
}

func (v *Vault) excluder() func(p string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.exclude == nil {
		return func(string) bool { return false }
	}
	return v.exclude
}

func New(fsys ports.FS, root string) *Vault {
	root = path.Clean(root)
	if root == "." {
		root = ""
	}
	return &Vault{
		fs:      fsys,
		root:    root,
		notes:   map[string]*note{},
		byPath:  map[string]*note{},
		byName:  map[string][]*note{},
		byAlias: map[string][]*note{},
		back:    map[*note][]*note{},
		stamps:  map[string]uint64{},
	}
}

func IsNote(p string) bool {
	return len(p) > 3 && strings.EqualFold(p[len(p)-3:], ".md")
}

func trimMD(p string) string {
	if IsNote(p) {
		return p[:len(p)-3]
	}
	return p
}

func fold(s string) string {
	i := 0
	for ; i < len(s); i++ {
		if c := s[i]; c >= utf8.RuneSelf || (c >= 'A' && c <= 'Z') {
			break
		}
	}
	if i == len(s) {
		return s
	}
	b := make([]byte, i, len(s))
	copy(b, s)
	for i < len(s) {
		c := s[i]
		if c < utf8.RuneSelf {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			b = append(b, c)
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		lr := unicode.ToLower(r)
		if lr == r || utf8.RuneLen(lr) != size {
			b = append(b, s[i:i+size]...)
		} else {
			b = utf8.AppendRune(b, lr)
		}
		i += size
	}
	return string(b)
}

func cleanPath(p string) string {
	return path.Clean(p)
}

func (v *Vault) relOf(p string) string {
	if v.root != "" && strings.HasPrefix(p, v.root+"/") {
		return p[len(v.root)+1:]
	}
	return strings.TrimPrefix(p, "/")
}

func (v *Vault) fullPath(rel string) string {
	if v.root == "" {
		return rel
	}
	return v.root + "/" + rel
}

func dirOf(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return ""
}

func (n *note) setPath(v *Vault, p string) {
	n.path = p
	n.relPath = v.relOf(p)
	n.relFold = fold(n.relPath)
	n.rel = trimMD(n.relFold)
	n.relDir = dirOf(n.rel)
	n.base = path.Base(n.rel)
	n.depth = strings.Count(n.rel, "/")
}

func (n *note) setContent(content string) {
	n.content = content
	n.doc = mdlink.Parse(content)
	n.links = refsOf(n.doc.Links)
	n.doc.Links = nil
	n.lineOff = n.lineOff[:0]
	n.lineOff = append(n.lineOff, 0)
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			n.lineOff = append(n.lineOff, int32(i+1))
		}
	}
	n.aliases = nil
	for _, a := range n.doc.FrontMatter.Aliases {
		n.aliases = append(n.aliases, fold(a))
	}
	n.tags = n.doc.AllTags()
	n.tagsFold = nil
	for _, t := range n.tags {
		n.tagsFold = append(n.tagsFold, fold(t))
	}
	n.out = nil
}

func (n *note) setTitle() {
	n.title = n.doc.FrontMatter.Title
	if n.title == "" {
		for _, h := range n.doc.Headings {
			if h.Level == 1 && h.Text != "" {
				n.title = h.Text
				break
			}
		}
	}
	if n.title == "" {
		n.title = path.Base(trimMD(n.relPath))
	}
	n.titleFold = fold(n.title)
}

func (v *Vault) newNote(p, content string) *note {
	n := &note{}
	n.setPath(v, p)
	n.setContent(content)
	n.setTitle()
	return n
}

func (n *note) lineCount() int { return len(n.lineOff) }

func (n *note) line(i int) string {
	if i < 0 || i >= len(n.lineOff) {
		return ""
	}
	start, end := int(n.lineOff[i]), len(n.content)
	if i+1 < len(n.lineOff) {
		end = int(n.lineOff[i+1]) - 1
	}
	if end > start && n.content[end-1] == '\r' {
		end--
	}
	return n.content[start:end]
}

func (n *note) lineAt(off int) int {
	return sort.Search(len(n.lineOff), func(i int) bool { return int(n.lineOff[i]) > off }) - 1
}

func (n *note) info() NoteInfo {
	return NoteInfo{Path: n.path, Title: n.title, Aliases: n.doc.FrontMatter.Aliases, Tags: n.tags, ModTime: n.modTime}
}

func (v *Vault) Scan(ctx context.Context) error {
	type file struct {
		path string
		mod  time.Time
	}
	var files []file
	walkRoot := v.root
	if walkRoot == "" {
		walkRoot = "."
	}
	excluded := v.excluder()
	err := v.fs.Walk(walkRoot, func(p string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if IsNote(p) && info.Size() <= noteLimit && !excluded(cleanPath(p)) {
			files = append(files, file{cleanPath(p), info.ModTime()})
		}
		return nil
	})
	if err != nil {
		return err
	}

	built := make([]*note, len(files))
	var next atomic.Int64
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), max(len(files), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(files) || ctx.Err() != nil {
					return
				}
				data, err := v.fs.ReadFile(files[i].path)
				if err != nil || int64(len(data)) > noteLimit {
					continue
				}
				n := v.newNote(files[i].path, string(data))
				n.modTime = files[i].mod
				built[i] = n
			}
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return err
	}

	notes := make(map[string]*note, len(built))
	for _, n := range built {
		if n != nil {
			notes[n.path] = n
		}
	}
	v.mu.Lock()
	for p := range v.notes {
		v.stamps[p]++
	}
	for p := range notes {
		v.stamps[p]++
	}
	v.notes = notes
	v.relinkAll()
	v.mu.Unlock()
	return nil
}

func (v *Vault) Update(p, content string) {
	v.update(p, content, 0, false)
}

func (v *Vault) Stamp(p string) uint64 {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.stamps[cleanPath(p)]
}

func (v *Vault) UpdateAt(p, content string, stamp uint64) (uint64, bool) {
	return v.update(p, content, stamp, true)
}

func (v *Vault) RemoveAt(p string, stamp uint64) (uint64, bool) {
	p = cleanPath(p)
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.stamps[p] != stamp {
		return v.stamps[p], false
	}
	v.remove(p)
	return v.stamps[p], true
}

func (v *Vault) update(p, content string, stamp uint64, checked bool) (uint64, bool) {
	if !IsNote(p) {
		return 0, false
	}
	p = cleanPath(p)
	if v.excluder()(p) || int64(len(content)) > noteLimit {
		v.mu.Lock()
		defer v.mu.Unlock()
		if checked && v.stamps[p] != stamp {
			return v.stamps[p], false
		}
		if _, indexed := v.notes[p]; indexed {
			v.remove(p)
		}
		return v.stamps[p], false
	}
	v.mu.RLock()
	old := v.notes[p]
	same := old != nil && old.content == content
	v.mu.RUnlock()
	var fresh *note
	if !same {
		fresh = v.newNote(p, content)
	}

	v.mu.Lock()
	defer v.mu.Unlock()
	if checked && v.stamps[p] != stamp {
		return v.stamps[p], false
	}
	v.stamps[p]++
	old = v.notes[p]
	if old != nil && old.content == content {
		return v.stamps[p], true
	}
	if fresh == nil {
		fresh = v.newNote(p, content)
	}
	if old == nil {
		v.notes[p] = fresh
		v.relinkAll()
		return v.stamps[p], true
	}
	namesChanged := !slices.Equal(old.aliases, fresh.aliases)
	v.unlink(old)

	old.content, old.lineOff, old.doc, old.links = fresh.content, fresh.lineOff, fresh.doc, fresh.links
	old.title, old.titleFold = fresh.title, fresh.titleFold
	old.aliases, old.tags, old.tagsFold = fresh.aliases, fresh.tags, fresh.tagsFold
	old.out = nil
	if namesChanged {
		v.relinkAll()
	} else {
		v.link(old)
	}
	return v.stamps[p], true
}

func (v *Vault) SetModTime(p string, t time.Time) {
	v.mu.Lock()
	if n := v.notes[cleanPath(p)]; n != nil {
		n.modTime = t
	}
	v.mu.Unlock()
}

func (v *Vault) Remove(p string) {
	p = cleanPath(p)
	v.mu.Lock()
	defer v.mu.Unlock()
	v.remove(p)
}

func (v *Vault) remove(p string) {
	v.stamps[p]++
	if _, ok := v.notes[p]; !ok {
		return
	}
	delete(v.notes, p)
	v.relinkAll()
}

func (v *Vault) Rename(oldPath, newPath string) bool {
	oldPath, newPath = cleanPath(oldPath), cleanPath(newPath)
	v.mu.Lock()
	defer v.mu.Unlock()
	n := v.notes[oldPath]
	if n == nil || !IsNote(newPath) {
		return false
	}
	v.stamps[oldPath]++
	v.stamps[newPath]++
	delete(v.notes, oldPath)
	n.setPath(v, newPath)
	n.setTitle()
	v.notes[newPath] = n
	v.relinkAll()
	return true
}

func (v *Vault) Len() int {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return len(v.notes)
}

func (v *Vault) Root() string { return v.root }

func (v *Vault) unlink(n *note) {
	for _, t := range n.out {
		if t != nil && t != n {
			if i := slices.Index(v.back[t], n); i >= 0 {
				v.back[t] = slices.Delete(v.back[t], i, i+1)
			}
		}
	}
}

func (v *Vault) link(n *note) {
	n.out = make([]*note, len(n.links))
	for i, l := range n.links {
		t, _ := v.resolveRef(n, l.kind, l.target, l.external)
		n.out[i] = t
		if t != nil && t != n {
			if srcs := v.back[t]; len(srcs) == 0 || srcs[len(srcs)-1] != n {
				v.back[t] = append(srcs, n)
			}
		}
	}
}

func (v *Vault) relinkAll() {
	v.byPath = make(map[string]*note, len(v.notes))
	v.byName = make(map[string][]*note, len(v.notes))
	v.byAlias = map[string][]*note{}
	for _, n := range v.notes {

		if cur := v.byPath[n.rel]; cur == nil || n.path < cur.path {
			v.byPath[n.rel] = n
		}
		v.byName[n.base] = append(v.byName[n.base], n)
		for _, a := range n.aliases {
			if !slices.Contains(v.byAlias[a], n) {
				v.byAlias[a] = append(v.byAlias[a], n)
			}
		}
	}
	v.back = make(map[*note][]*note, len(v.notes))
	for _, n := range v.notes {
		v.link(n)
	}
}

func (v *Vault) sortedNotes() []*note {
	out := make([]*note, 0, len(v.notes))
	for _, n := range v.notes {
		out = append(out, n)
	}
	slices.SortFunc(out, func(a, b *note) int { return strings.Compare(a.path, b.path) })
	return out
}

func sortedSet(set []*note) []*note {
	out := slices.Clone(set)
	slices.SortFunc(out, func(a, b *note) int { return strings.Compare(a.path, b.path) })
	return out
}

const MaxNoteBytes = 64 << 20

var noteLimit int64 = MaxNoteBytes

func (v *Vault) Refresh(ctx context.Context, skip func(p string) bool) (bool, error) {
	type file struct {
		path  string
		mod   time.Time
		stamp uint64
	}
	walkRoot := v.root
	if walkRoot == "" {
		walkRoot = "."
	}
	onDisk := map[string]time.Time{}
	excluded := v.excluder()
	err := v.fs.Walk(walkRoot, func(p string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if IsNote(p) && info.Size() <= noteLimit && !excluded(cleanPath(p)) {
			onDisk[cleanPath(p)] = info.ModTime()
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	var changed, gone []file
	v.mu.RLock()
	for p, mod := range onDisk {
		if n := v.notes[p]; (n == nil || !n.modTime.Equal(mod)) && !skip(p) {
			changed = append(changed, file{p, mod, v.stamps[p]})
		}
	}
	for p := range v.notes {
		if _, ok := onDisk[p]; !ok && !skip(p) {
			gone = append(gone, file{path: p, stamp: v.stamps[p]})
		}
	}
	v.mu.RUnlock()
	touched := false
	for _, f := range changed {
		if err := ctx.Err(); err != nil {
			return touched, err
		}
		data, err := v.fs.ReadFile(f.path)
		if err != nil || int64(len(data)) > noteLimit {
			continue
		}
		if v.content(f.path) != string(data) {
			if _, ok := v.UpdateAt(f.path, string(data), f.stamp); !ok {
				continue
			}
			touched = true
		}
		v.SetModTime(f.path, f.mod)
	}
	for _, f := range gone {
		if _, ok := v.RemoveAt(f.path, f.stamp); ok {
			touched = true
		}
	}
	return touched, nil
}

func (v *Vault) content(p string) string {
	v.mu.RLock()
	defer v.mu.RUnlock()
	if n := v.notes[p]; n != nil {
		return n.content
	}
	return "\x00missing"
}
