package git

import (
	"context"
	"os"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/diffview"
)

type diffRequest struct {
	title     string
	oldRev    string
	oldPath   string
	newRev    string
	newPath   string
	fromDisk  bool
	plain     bool
	line      int
	current   []string
	hasOld    bool
	hasNew    bool
	untracked bool
	key       string
	repo      *repoState
	src       *docState
	asTab     bool
	staged    bool
	refresh   bool
	stamp     string
	list      *fileList
	at        int
}

const (
	headRev      = "HEAD"
	errNoCommits = sentinel("no commits yet")
)

func (p *Plugin) openActiveDiff(staged bool) {
	_, ds, ok := p.activeEntry()
	if !ok {
		return
	}
	p.openDiffFor(ds, staged, ds.doc.Buffer().Cursor().Line)
}

func (p *Plugin) openActiveDiffTab() {
	if p.refreshTab(p.h.ActiveDocument(), true) {
		return
	}
	_, ds, ok := p.activeEntry()
	if !ok {
		return
	}
	p.openDiffIn(ds, false, ds.doc.Buffer().Cursor().Line, true)
}

func (p *Plugin) openDiffFor(ds *docState, staged bool, line int) {
	p.openDiffIn(ds, staged, line, false)
}

func (p *Plugin) openDiffIn(ds *docState, staged bool, line int, asTab bool) {
	entry, _ := ds.repo.status.Lookup(ds.rel)
	req := p.entryRequest(ds.repo, entry, ds.rel, staged)
	req.line, req.asTab, req.src, req.staged = line, asTab, ds, staged
	if !staged {
		req.current, req.fromDisk = gitstate.TrimCR(snapshot(ds.doc.Buffer())), false
	}
	entries := ds.repo.status.Unstaged()
	if staged {
		entries = ds.repo.status.Staged()
	}
	for at, e := range entries {
		if e.Path == ds.rel {
			req.list, req.at = p.entryList(ds.repo, entries, staged), at
			req.list.reqs[at] = req
		}
	}
	p.openDiff(ds.repo, req)
}

func (p *Plugin) entryRequest(r *repoState, e gitstate.Entry, rel string, staged bool) diffRequest {
	oldPath := rel
	if e.Orig != "" {
		oldPath = e.Orig
	}
	req := diffRequest{oldRev: headRev, oldPath: oldPath, newPath: rel, line: -1, hasOld: true, hasNew: true}
	label := entryLabel(e, rel)
	if staged {
		req.newRev, req.title = "", label+" · Index ↔ HEAD"
		if e.X == 'D' {
			req.hasNew = false
		}
	} else {
		req.fromDisk, req.title = true, label+" · Working Tree ↔ HEAD"
		if !e.Conflict() {
			req.oldRev, req.oldPath, req.title = "", rel, label+" · Working Tree ↔ Index"
		}
		if e.Y == 'D' {
			req.hasNew = false
		}
	}
	switch {
	case e.Untracked():
		req.hasOld, req.untracked, req.title = false, true, rel+" · Untracked"
	case staged && (e.X == 'A' || r.status.Branch.Initial):
		req.hasOld = false
	}
	return req
}

func entryLabel(e gitstate.Entry, rel string) string {
	if e.Orig != "" {
		return e.Orig + " → " + rel
	}
	return rel
}

func (p *Plugin) openActiveAtHead() {
	r, ds, ok := p.activeEntry()
	if !ok {
		return
	}
	p.openRevision(r, headRev, ds.rel, "")
}

func (p *Plugin) openRevision(r *repoState, rev, path, label string) {
	if label == "" {
		label = rev
	}
	p.openDiff(r, diffRequest{title: path + " @ " + label, key: r.repo.Root() + "\x00" + rev + "\x00" + path, newRev: rev, newPath: path, plain: true, line: 0, hasNew: true})
}

func (p *Plugin) openCommitDiff(r *repoState, c gitstate.Commit, path string) {
	p.openDiff(r, diffRequest{title: path + " · " + c.Short + " " + c.Subject, oldRev: c.Hash + "^", oldPath: path, newRev: c.Hash, newPath: path, line: -1, hasOld: true, hasNew: true})
}

type diffResult struct {
	old, cur gitstate.Text
	binary   bool
}

func (p *Plugin) openDiff(r *repoState, req diffRequest) {
	p.loadDiff(r, req, func(req diffRequest, res diffResult, err error) {
		if err != nil {
			p.diffFailed(r, err)
			return
		}
		p.showDiff(req, res)
	})
}

func (p *Plugin) diffFailed(r *repoState, err error) {
	if err == errNoCommits {
		p.h.Toast(plugin.ToastInfo, "No commits yet: commit something first to open it at HEAD.")
		return
	}
	p.fail(r, "show", err)
}

func (p *Plugin) loadDiff(r *repoState, req diffRequest, then func(diffRequest, diffResult, error)) {
	req.repo = r
	req.stamp = p.tabStamp(req)
	repo := r.repo
	done := p.h.Busy("Loading diff…")
	plugin.Async(p.h, func() (diffResult, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var res diffResult
		if req.hasOld {
			data, err := repo.Show(ctx, req.oldRev, req.oldPath)
			if err != nil && !strings.HasSuffix(req.oldRev, "^") {
				return res, err
			}
			res.old = gitstate.SplitText(data)
		}
		switch {
		case req.current != nil:
			res.cur = textOf(req.current, false)
		case !req.hasNew:
		case req.fromDisk:
			data, err := os.ReadFile(repo.Abs(req.newPath))
			if err != nil {
				return res, err
			}
			res.cur = gitstate.SplitText(data)
		default:
			data, err := repo.Show(ctx, req.newRev, req.newPath)
			if err != nil && req.newRev == headRev && !repo.HasHead(ctx) {
				return res, errNoCommits
			}
			if err != nil {
				return res, err
			}
			res.cur = gitstate.SplitText(data)
		}
		res.binary = res.old.Binary || res.cur.Binary
		return res, nil
	}, func(res diffResult, err error) {
		done()
		then(req, res, err)
	})
}

func languageOf(name string, lines ...[]string) string {
	first := ""
	for _, l := range lines {
		if len(l) > 0 {
			first = l[0]
			break
		}
	}
	return markdown.DetectLanguage(name, first)
}

func (p *Plugin) showDiff(req diffRequest, res diffResult) {
	if req.asTab {
		p.openDiffTab(req, res)
		return
	}
	if req.plain {
		p.openRevisionTab(req, res)
		return
	}
	o := &diffOverlay{p: p, req: req, res: res, target: req.at}
	o.view = diffview.New(o.options())
	o.handle = p.h.OpenOverlay(plugin.Overlay{
		Component: o.view, Modal: true,
		Measure: func(maxW, maxH int) (int, int) { return maxW, maxH },
		OnClose: func() { o.closed = true },
	})
}

type diffOverlay struct {
	p      *Plugin
	handle plugin.OverlayHandle
	view   *diffview.View
	req    diffRequest
	res    diffResult
	target int
	seq    int
	closed bool
}

func filePosition(at, n int) string { return "file " + itoa(at+1) + " of " + itoa(n) }

func (o *diffOverlay) options() diffview.Options {
	p, req, res := o.p, o.req, o.res
	opts := diffview.Options{
		Title: req.title, Old: res.old.Lines, New: res.cur.Lines, Binary: res.binary, Line: req.line,
		Language:    languageOf(nonEmpty(req.newPath, req.oldPath), res.cur.Lines, res.old.Lines),
		SideBySide:  p.boolOption(optionSideBySide, false),
		IgnoreSpace: p.ignoreSpace,
		OnLayout:    func(side bool) { _ = p.h.SetOption(optionSideBySide, side) },
		OnSpace:     func(ignore bool) { p.ignoreSpace = ignore },
	}
	if opts.Old == nil {
		opts.Old = []string{}
	}
	if opts.New == nil {
		opts.New = []string{}
	}
	opts.OnOpenTab = func() {
		o.handle.Close()
		p.openDiffTab(req, res)
	}
	if req.repo != nil && req.hasNew {
		opts.OnOpenLine = func(line int) {
			o.handle.Close()
			p.openLine(req, line)
		}
	}
	if list := req.list; list != nil && len(list.reqs) > 1 {
		opts.Position = filePosition(req.at, len(list.reqs))
		opts.OnStep = o.step
	}
	return opts
}

func (o *diffOverlay) step(delta int) {
	list := o.req.list
	n := len(list.reqs)
	o.target = (o.target + delta + n) % n
	o.seq++
	seq := o.seq
	next := list.reqs[o.target]
	next.list, next.at = list, o.target
	o.view.Placeholder(next.title, filePosition(o.target, n), "Loading…")
	o.p.loadDiff(list.repo, next, func(req diffRequest, res diffResult, err error) {
		if o.closed || seq != o.seq {
			return
		}
		if err != nil {
			o.view.Placeholder(req.title, filePosition(req.at, n), "Could not load this file")
			o.p.diffFailed(list.repo, err)
			return
		}
		o.req, o.res = req, res
		o.view.Replace(o.options())
		o.p.h.Redraw()
	})
}
