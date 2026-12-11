package git

import (
	"context"
	"path"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/diffview"
	"mdoffice/internal/ui/draw"
)

type comparison struct {
	base        string
	head        string
	since       string
	rev         string
	uncommitted bool
	files       []gitstate.ChangedFile
}

func (c *comparison) branches() string { return c.base + " → " + c.head }

func (c *comparison) title() string { return "Compare: " + c.branches() }

func (c *comparison) after() string {
	if c.uncommitted {
		return c.head + " + uncommitted"
	}
	return c.head
}

func displayName(f gitstate.ChangedFile) string {
	if f.Orig != "" {
		return path.Base(f.Orig) + " → " + path.Base(f.Path)
	}
	return path.Base(f.Path)
}

func sortForDisplay(files []gitstate.ChangedFile) {
	slices.SortStableFunc(files, func(a, b gitstate.ChangedFile) int {
		if c := strings.Compare(path.Dir(a.Path), path.Dir(b.Path)); c != 0 {
			return c
		}
		return strings.Compare(strings.ToLower(displayName(a)), strings.ToLower(displayName(b)))
	})
}

type fileList struct {
	repo *repoState
	reqs []diffRequest
	side *bool
}

func (p *Plugin) compareCommand() {
	r, ok := p.requireRepo()
	if !ok {
		return
	}
	p.loadRefs(r, func(refs []gitstate.Ref) {
		var current gitstate.Ref
		for _, ref := range refs {
			if ref.Current {
				current = ref
			}
		}
		var items []plugin.PickItem
		for _, it := range p.refItems(refs, true) {
			if ref := it.Data.(gitstate.Ref); !ref.Current {
				it.Current = false
				items = append(items, it)
			}
		}
		if len(items) == 0 {
			p.h.Toast(plugin.ToastInfo, "There is no other branch to compare with.")
			return
		}
		items = defaultBaseFirst(items, current.Upstream)
		p.h.Pick(plugin.PickOptions{
			Title: "Compare with Branch", Placeholder: "Base branch · the list shows what changed since it",
			Items: items,
			OnAccept: func(item plugin.PickItem) {
				p.compareWith(r, item.Data.(gitstate.Ref).Name, current.Name, false)
			},
		})
	})
}

func defaultBaseFirst(items []plugin.PickItem, upstream string) []plugin.PickItem {
	for _, name := range []string{"main", "master", upstream, "origin/main", "origin/master"} {
		for i, it := range items {
			if name != "" && it.Label == name {
				out := append([]plugin.PickItem{it}, items[:i]...)
				return append(out, items[i+1:]...)
			}
		}
	}
	return items
}

func (p *Plugin) compareWith(r *repoState, base, head string, uncommitted bool) {
	if head == "" {
		head = "HEAD"
	}
	p.compareRange(r, comparison{base: base, head: head, uncommitted: uncommitted}, head+" has no changes since it left "+base+".", nil)
}

func (p *Plugin) compareRange(r *repoState, spec comparison, empty string, then func(*comparison)) {
	repo := r.repo
	done := p.h.Busy("Comparing with " + spec.base + "…")
	plugin.Async(p.h, func() (*comparison, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		c := spec
		if c.since == "" {
			since, err := repo.MergeBase(ctx, c.base, "HEAD")
			if err != nil {
				return nil, err
			}
			c.since = since
		}
		to := nonEmpty(c.rev, headRev)
		if c.uncommitted {
			to = ""
		}
		files, err := repo.DiffNames(ctx, c.since, to)
		if err != nil {
			return nil, err
		}
		sortForDisplay(files)
		c.files = files
		return &c, nil
	}, func(c *comparison, err error) {
		done()
		if err != nil {
			p.fail(r, "merge-base", err)
			return
		}
		r.compare = c
		p.panel.showCompare()
		p.showPanel()
		if len(c.files) == 0 {
			p.h.Toast(plugin.ToastInfo, empty)
			return
		}
		p.h.SetStatusMessage(c.title() + " · " + plural(len(c.files), "file"))
		if then != nil {
			then(c)
		}
	})
}

func (p *Plugin) toggleUncommitted() {
	r := p.current()
	if r == nil || r.compare == nil {
		return
	}
	c := *r.compare
	if c.rev != "" {
		return
	}
	c.uncommitted, c.files = !c.uncommitted, nil
	p.compareRange(r, c, "No changes.", nil)
}

func (p *Plugin) closeCompare() {
	r := p.current()
	if r == nil || r.compare == nil {
		return
	}
	r.compare = nil
	p.panel.refresh()
	p.h.SetStatusMessage("Closed the branch comparison")
}

func (p *Plugin) comparing() bool {
	r := p.current()
	return r != nil && r.compare != nil
}

func (p *Plugin) compareRequest(r *repoState, f gitstate.ChangedFile) diffRequest {
	c := r.compare
	old := f.Path
	if f.Orig != "" {
		old = f.Orig
	}
	req := diffRequest{
		title: f.Path, detail: renamedFrom(f.Orig), before: c.base, after: c.after(),
		oldRev: c.since, oldPath: old, newRev: nonEmpty(c.rev, headRev), newPath: f.Path,
		line: -1, hasOld: f.Status != 'A', hasNew: f.Status != 'D',
	}
	if c.uncommitted {
		req.newRev, req.fromDisk = "", true
	}
	if f.Identical() {
		req.empty = "Renamed · content identical"
	}
	return req
}

func (p *Plugin) compareList(r *repoState) *fileList {
	list := &fileList{repo: r}
	for _, f := range r.compare.files {
		list.reqs = append(list.reqs, p.compareRequest(r, f))
	}
	return list
}

func (p *Plugin) entryList(r *repoState, entries []gitstate.Entry, staged bool) *fileList {
	list := &fileList{repo: r}
	for _, e := range entries {
		req := p.entryRequest(r, e, e.Path, staged)
		if staged && e.X == 'A' {
			req.hasOld = false
		}
		list.reqs = append(list.reqs, req)
	}
	return list
}

func (p *Plugin) openFromList(list *fileList, at int) {
	if list == nil || at < 0 || at >= len(list.reqs) {
		return
	}
	req := list.reqs[at]
	req.list, req.at = list, at
	p.openDiff(list.repo, req)
}

func (p *Plugin) openLine(req diffRequest, line int) plugin.Document {
	if !req.hasNew || req.repo == nil {
		p.h.Toast(plugin.ToastInfo, req.oldPath+" no longer exists.")
		return nil
	}
	return p.openAt(req.repo, req.newPath, line)
}

func (p *Plugin) openAt(r *repoState, rel string, line int) plugin.Document {
	d, err := p.h.OpenDocumentAt(r.repo.Abs(rel), buffer.Pos{Line: line})
	if err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+rel+": "+plugin.ErrorReason(err))
		return nil
	}
	p.h.FocusEditor()
	p.h.RevealPosition(d, diffview.FirstNonBlank(d, line))
	return d
}

func (k *panel) addCompare(r *repoState) {
	c := r.compare
	if c == nil {
		return
	}
	k.rows = append(k.rows, row{header: true, group: groupCompare, count: len(c.files)})
	if k.collapsed[groupCompare] {
		return
	}
	for i, f := range c.files {
		k.rows = append(k.rows, row{group: groupCompare, entry: gitstate.Entry{Path: f.Path, Orig: f.Orig}, at: i})
	}
}

func (k *panel) showCompare() {
	k.collapsed[groupCompare] = false
	k.refresh()
	for i, rw := range k.rows {
		if rw.group == groupCompare && !rw.header {
			k.selected, k.onMessage = i, false
			break
		}
	}
	k.reveal = true
}

func (k *panel) groupTitle(g group) string {
	if g == groupCompare {
		if r := k.repo(); r != nil && r.compare != nil {
			return r.compare.title()
		}
	}
	return groupTitles[g]
}

func (k *panel) fitGroupTitle(g group, room int) string {
	title := k.groupTitle(g)
	r := k.repo()
	if g != groupCompare || r == nil || r.compare == nil || draw.TextWidth(title) <= room {
		return title
	}
	return r.compare.branches()
}

func (k *panel) rowStats(rw row) string {
	if rw.group != groupCompare {
		return ""
	}
	f := k.compareFile(rw)
	switch {
	case f.Identical():
		return "same"
	case f.Binary:
		return "binary"
	case f.Added == 0 && f.Deleted == 0:
		return ""
	}
	return "+" + itoa(f.Added) + " −" + itoa(f.Deleted)
}

func (k *panel) compareFile(rw row) gitstate.ChangedFile {
	if r := k.repo(); r != nil && r.compare != nil && rw.at < len(r.compare.files) {
		return r.compare.files[rw.at]
	}
	return gitstate.ChangedFile{}
}

func compareState(f gitstate.ChangedFile) gitstate.FileState {
	switch f.Status {
	case 'A':
		return gitstate.Added
	case 'D':
		return gitstate.Deleted
	case 'R':
		return gitstate.RenamedState
	}
	return gitstate.Modified
}

func (k *panel) compareKey(e plugin.KeyEvent) bool {
	rw, ok := k.rowAt(k.selected)
	if !ok || rw.group != groupCompare {
		return false
	}
	switch e.Key {
	case "x":
		k.p.closeCompare()
	case "u":
		k.p.toggleUncommitted()
	case "space", " ", "s", "+", "-", "d", "delete":
	default:
		return false
	}
	return true
}

func (k *panel) openCompared(rw row) {
	f := k.compareFile(rw)
	if f.Status == 'D' {
		k.p.h.Toast(plugin.ToastInfo, f.Path+" was deleted on this branch.")
		return
	}
	if r := k.repo(); r != nil {
		k.p.openAt(r, f.Path, 0)
	}
}

func (k *panel) compareMenu(index int, rw row) []plugin.MenuItem {
	var items []plugin.MenuItem
	if !rw.header {
		path := rw.entry.Path
		items = append(items,
			plugin.ActionItem("Open Changes", func() { k.activate(index) }),
			plugin.ActionItem("Open File", func() { k.openFile(index) }),
			plugin.ActionItem("Copy Path", func() { k.p.h.CopyText(path) }),
			plugin.Separator(),
		)
	}
	return append(items, plugin.ActionItem("Close Comparison", k.p.closeCompare))
}
