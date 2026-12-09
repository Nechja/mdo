package git

import (
	"context"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type comparison struct {
	base  string
	head  string
	since string
	files []gitstate.ChangedFile
}

func (c *comparison) title() string { return "Compare: " + c.head + " vs " + c.base }

type fileList struct {
	repo *repoState
	reqs []diffRequest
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
				p.compareWith(r, item.Data.(gitstate.Ref).Name, current.Name)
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

func (p *Plugin) compareWith(r *repoState, base, head string) {
	if head == "" {
		head = "HEAD"
	}
	repo := r.repo
	done := p.h.Busy("Comparing with " + base + "…")
	plugin.Async(p.h, func() (*comparison, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		since, err := repo.MergeBase(ctx, base, "HEAD")
		if err != nil {
			return nil, err
		}
		files, err := repo.DiffNames(ctx, since, "HEAD")
		if err != nil {
			return nil, err
		}
		return &comparison{base: base, head: head, since: since, files: files}, nil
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
			p.h.Toast(plugin.ToastInfo, head+" has no changes since it left "+base+".")
			return
		}
		p.h.SetStatusMessage(c.title() + ": " + plural(len(c.files), "file") + " changed")
	})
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
	return diffRequest{
		title:  f.Label() + " · " + c.head + " vs " + c.base,
		oldRev: c.since, oldPath: old, newRev: headRev, newPath: f.Path,
		line: -1, hasOld: f.Status != 'A', hasNew: f.Status != 'D',
	}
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

func (p *Plugin) openLine(req diffRequest, line int) {
	if !req.hasNew || req.repo == nil {
		p.h.Toast(plugin.ToastInfo, req.oldPath+" no longer exists.")
		return
	}
	p.openAt(req.repo, req.newPath, line)
}

func (p *Plugin) openAt(r *repoState, rel string, line int) plugin.Document {
	d, err := p.h.OpenDocumentAt(r.repo.Abs(rel), buffer.Pos{Line: line})
	if err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+rel+": "+plugin.ErrorReason(err))
		return nil
	}
	p.h.FocusEditor()
	p.h.RevealPosition(d, d.Buffer().Clamp(buffer.Pos{Line: line}))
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
	case "space", " ", "s", "+", "-", "u", "d", "delete":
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

func truncateLeft(s string, width int) string {
	if width <= 0 || draw.TextWidth(s) <= width {
		return s
	}
	runes := []rune(s)
	for i := range runes {
		if tail := "…" + string(runes[i:]); draw.TextWidth(tail) <= width {
			return tail
		}
	}
	return ""
}
