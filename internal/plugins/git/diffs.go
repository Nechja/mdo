package git

import (
	"context"
	"os"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/merge"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/diffview"
)

type diffRequest struct {
	title     string
	before    string
	after     string
	start     int
	empty     string
	detail    string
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
		req.current, req.fromDisk = gitstate.TrimCR(ds.doc.Buffer().Lines()), false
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
	req.title, req.detail = rel, renamedFrom(e.Orig)
	if staged {
		req.newRev, req.before, req.after = "", lastCommit, "Staged"
		if e.X == 'D' {
			req.hasNew = false
		}
	} else {
		req.fromDisk, req.before, req.after = true, lastCommit, workingCopy
		if !e.Conflict() {
			req.oldRev, req.oldPath = "", rel
			if e.Staged() {
				req.before = "Staged"
			}
		}
		if e.Y == 'D' {
			req.hasNew = false
		}
	}
	switch {
	case e.Untracked():
		req.hasOld, req.untracked, req.title, req.before = false, true, rel, "Not in git yet"
	case staged && (e.X == 'A' || r.status.Branch.Initial):
		req.hasOld = false
	}
	return req
}

const (
	lastCommit  = "Last commit"
	workingCopy = "Now"
)

func renamedFrom(orig string) string {
	if orig == "" {
		return ""
	}
	return "renamed from " + orig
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
	p.openDiff(r, diffRequest{title: path, before: "Before " + c.Short, after: c.Short + " " + c.Subject, oldRev: c.Hash + "^", oldPath: path, newRev: c.Hash, newPath: path, line: -1, hasOld: true, hasNew: true})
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
	name := nonEmpty(req.newPath, req.oldPath)
	lang := languageOf(name, res.cur.Lines, res.old.Lines)
	prose := lang == "" || lang == markdown.LanguageMarkdown || lang == markdown.LanguageText
	layout := diffview.LayoutFrom(p.h)
	opts := diffview.Options{
		Title: req.title, Before: req.before, After: req.after, Old: res.old.Lines, New: res.cur.Lines, Binary: res.binary,
		Line: req.line, Start: req.start, Empty: req.empty, Detail: req.detail, Language: lang, Prose: prose, Path: name,
		SideBySide:  layout.Side(prose),
		IgnoreSpace: p.ignoreSpace,
		OnLayout:    layout.Set,
		OnSpace:     func(ignore bool) { p.ignoreSpace = ignore },
		OnCopy: func(ref string) {
			p.h.CopyText(ref)
			p.h.Toast(plugin.ToastInfo, "Copied "+ref)
		},
	}
	if list := req.list; list != nil {
		if list.side == nil {
			list.side = &opts.SideBySide
		}
		opts.SideBySide = *list.side
		opts.OnLayout = func(side bool) {
			layout.Set(side)
			list.side = &side
		}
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
			if d := p.openLine(req, line); d != nil {
				diffview.BackFrom(p.h).Arm(d, o.reopen)
				p.h.SetStatusMessage("Alt+Left returns to the changes")
			}
		}
	}
	if o.workingFile() {
		opts.Actions = append(opts.Actions,
			diffview.Action{Key: "b", Label: "take back", Run: o.takeBack},
			diffview.Action{Key: "a", Label: "keep both", Run: o.keepBoth},
			diffview.Action{Key: "r", Label: "restore all", Minor: true, Run: o.restoreAll})
	}
	if list := req.list; list != nil && len(list.reqs) > 1 {
		opts.Position = filePosition(req.at, len(list.reqs))
		opts.OnStep = o.step
		opts.AtEnd = req.at == len(list.reqs)-1
	}
	return opts
}

func (o *diffOverlay) reopen() {
	req := o.req
	req.line, req.start = -1, max(o.view.Current().Index, 0)
	o.p.showDiff(req, o.res)
}

func (o *diffOverlay) workingFile() bool {
	req := o.req
	return req.repo != nil && req.hasNew && !req.staged && !o.res.binary && (req.fromDisk || req.current != nil) && req.newRev == "" && !req.plain
}

func (o *diffOverlay) takeBack(c diffview.Change) {
	if d := o.document(c); d != nil {
		o.replace(d, c, o.res.old.Lines[c.OldStart:c.OldEnd], "Took the change back")
	}
}

func (o *diffOverlay) keepBoth(c diffview.Change) {
	d := o.document(c)
	if d == nil {
		return
	}
	if c.OldStart == c.OldEnd {
		o.p.h.Toast(plugin.ToastInfo, "Nothing to keep from "+lastCommit+" here: this change only adds text.")
		return
	}
	old, cur := o.res.old.Lines, o.res.cur.Lines
	sentences := merge.ProseLanguage(d.Markdown().Language(), d.Path()) && allProse(old, c.OldStart, c.OldEnd) && allProse(cur, c.NewStart, c.NewEnd)
	o.replace(d, c, merge.Both(old[c.OldStart:c.OldEnd], cur[c.NewStart:c.NewEnd], sentences), "Kept both versions")
}

func allProse(lines []string, start, end int) bool {
	return !slices.Contains(merge.ProseLines(lines)[start:end], false)
}

func (o *diffOverlay) restoreAll(diffview.Change) {
	p := o.p
	d := o.document(diffview.Change{})
	if d == nil {
		return
	}
	from := o.req.before
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Restore This Version",
		Message: "Replace the text of " + d.Name() + " with the version from " + from + "? You can undo this.",
		Buttons: []plugin.Button{{Label: "Restore", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			text := strings.Join(o.res.old.Lines, "\n")
			if o.res.old.FinalNewline {
				text += "\n"
			}
			kept := plugin.KeepBeforeReplacing(p.h, d, history.BeforeRestore)
			if kept == plugin.ReplaceRefused {
				p.h.Toast(plugin.ToastWarn, plugin.NotUpdated(d.Name()))
				return
			}
			if err := d.Apply([]buffer.Edit{{Range: buffer.Range{End: d.Buffer().End()}, Text: text}}); err != nil {
				p.h.Toast(plugin.ToastError, "Could not restore: "+plugin.ErrorReason(err))
				return
			}
			o.handle.Close()
			if kept == plugin.VersionNotKept {
				p.h.Toast(plugin.ToastWarn, plugin.VersionNotSaved(d.Name()))
			}
			p.h.SetStatusMessage("Restored the version from " + from + p.undoHint())
		},
	})
}

func (o *diffOverlay) document(c diffview.Change) plugin.Document {
	p, req := o.p, o.req
	if c.Index < 0 {
		p.h.Toast(plugin.ToastInfo, "There is no change here: press n to go to the next one.")
		return nil
	}
	d, err := p.h.OpenDocument(req.repo.repo.Abs(req.newPath))
	if err != nil {
		p.h.Toast(plugin.ToastError, "Could not open "+req.newPath+": "+plugin.ErrorReason(err))
		return nil
	}
	if !slices.Equal(textOf(gitstate.TrimCR(d.Buffer().Lines()), false).Lines, o.res.cur.Lines) {
		p.h.Toast(plugin.ToastWarn, d.Name()+" has edits this view does not show yet. Open the changes again first.")
		return nil
	}
	return d
}

func (p *Plugin) undoHint() string {
	if k := p.h.CommandKeys("editor.undo"); k != "" {
		return " · " + k + " undoes it"
	}
	return ""
}

func (o *diffOverlay) replace(d plugin.Document, c diffview.Change, lines []string, done string) {
	p, req := o.p, o.req
	if err := diffview.TakeBack(d, lines, c); err != nil {
		p.h.Toast(plugin.ToastError, "Could not take the change back: "+plugin.ErrorReason(err))
		return
	}
	p.h.SetStatusMessage(done + p.undoHint())
	next := req
	next.current, next.fromDisk, next.line, next.start = gitstate.TrimCR(d.Buffer().Lines()), false, -1, c.Index
	if next.list != nil {
		next.list.reqs[next.at] = next
	}
	o.seq++
	seq := o.seq
	p.loadDiff(req.repo, next, func(req diffRequest, res diffResult, err error) {
		if o.closed || seq != o.seq {
			return
		}
		if err != nil {
			p.diffFailed(req.repo, err)
			return
		}
		o.req, o.res = req, res
		o.view.Replace(o.options())
		p.h.Redraw()
	})
}

func (o *diffOverlay) step(delta int) {
	list := o.req.list
	n := len(list.reqs)
	o.target = (o.target + delta + n) % n
	o.seq++
	seq := o.seq
	next := list.reqs[o.target]
	next.list, next.at = list, o.target
	o.view.Placeholder(next.title, filePosition(o.target, n), "Loading…", o.target == n-1)
	o.p.loadDiff(list.repo, next, func(req diffRequest, res diffResult, err error) {
		if o.closed || seq != o.seq {
			return
		}
		if err != nil {
			o.view.Placeholder(req.title, filePosition(req.at, n), "Could not load this file", req.at == n-1)
			o.p.diffFailed(list.repo, err)
			return
		}
		o.req, o.res = req, res
		o.view.Replace(o.options())
		o.p.h.Redraw()
	})
}
