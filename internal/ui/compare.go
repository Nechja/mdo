package ui

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/app"
	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/merge"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/diffview"
)

type compareExtra struct {
	base     []string
	settle   func(before string, open int)
	resolved func()
	undo     *[]compareStep
}

type compareStep struct {
	before string
	doc    bool
}

func (h *host) OpenCompare(r plugin.CompareRequest) plugin.OverlayHandle {
	return h.openCompare(r, compareExtra{})
}

func (h *host) openCompare(r plugin.CompareRequest, extra compareExtra) plugin.OverlayHandle {
	if extra.undo == nil {
		extra.undo = &[]compareStep{}
	}
	before := gitstate.SplitText([]byte(r.Before))
	afterText := r.After
	if r.Doc != nil {
		afterText = r.Doc.Buffer().Text()
	}
	after := gitstate.SplitText([]byte(afterText))
	lang := compareLanguage(r, before.Lines, after.Lines)
	prose := lang == "" || lang == markdown.LanguageMarkdown || lang == markdown.LanguageText
	var handle plugin.OverlayHandle
	reopening := false
	o := diffview.Options{
		Title: r.Title, Before: r.BeforeLabel, After: r.AfterLabel,
		Old: orEmpty(before.Lines), New: orEmpty(after.Lines), Binary: before.Binary || after.Binary,
		Language: lang, Line: -1, Start: r.StartChange, Prose: prose,
		SideBySide: diffview.LayoutFrom(h).Side(prose), OnLayout: diffview.LayoutFrom(h).Set,
		Base: extra.base,
	}
	if lang == markdown.LanguageMarkdown && !o.Binary {
		o.Detail = plugin.CompareNotesOf(h).For(r.Before, afterText)
	}
	var view *diffview.View
	reopen := func() {
		next := r
		next.StartChange = max(view.Current().Index, 0)
		h.openCompare(next, extra)
	}
	again := func(next plugin.CompareRequest, c diffview.Change) {
		reopening = true
		handle.Close()
		next.StartChange = c.Index
		h.openCompare(next, extra)
	}
	closeOverlay := func() { handle.Close() }
	h.configureCompareNavigation(&o, r, closeOverlay, reopen)
	for _, a := range r.Actions {
		run := a.Run
		o.Actions = append(o.Actions, diffview.Action{Key: a.Key, Label: a.Label, Run: func(c diffview.Change) { run(compareChange(c)) }})
	}
	if r.Doc != nil && !o.Binary {
		o.Actions = append(o.Actions, h.compareDocActions(r, extra, before, after, lang, closeOverlay, again)...)
	}
	view = diffview.New(o)
	if extra.resolved != nil && !o.Binary && len(gitstate.DiffLines(before.Lines, after.Lines)) == 0 {
		extra.resolved()
	}
	handle = h.OpenOverlay(plugin.Overlay{
		Component: view, Modal: true,
		Measure: func(maxW, maxH int) (int, int) { return maxW, maxH },
		OnClose: func() {
			if reopening {
				return
			}
			h.finishCompareOverlay(r, extra, before.Lines)
		},
	})
	return handle
}

func (h *host) configureCompareNavigation(o *diffview.Options, r plugin.CompareRequest, closeOverlay, reopen func()) {
	switch {
	case r.OnOpenLine != nil:
		o.OnOpenLine = func(line int) {
			closeOverlay()
			r.OnOpenLine(line)
			diffview.BackFrom(h).Arm(h.ActiveDocument(), reopen)
		}
	case r.Doc != nil:
		o.OnOpenLine = func(line int) {
			closeOverlay()
			h.ActivateDocument(r.Doc)
			h.RevealPosition(r.Doc, diffview.FirstNonBlank(r.Doc, line))
			diffview.BackFrom(h).Arm(r.Doc, reopen)
			h.m.setStatus("Alt+Left returns to the changes")
		}
	}
	if r.Doc == nil {
		return
	}
	o.Path = h.relativePath(r.Doc)
	o.OnCopy = func(ref string) {
		h.CopyText(ref)
		h.Toast(plugin.ToastInfo, "Copied "+ref)
	}
	if !o.Binary {
		o.OnOpenTab = func() {
			closeOverlay()
			h.openCompareTab(r, *o)
		}
	}
}

func (h *host) compareDocActions(
	r plugin.CompareRequest,
	extra compareExtra,
	before, after gitstate.Text,
	lang string,
	closeOverlay func(),
	again func(plugin.CompareRequest, diffview.Change),
) []diffview.Action {
	key, label, done := "b", "take back", "Took the change back"
	if r.UseLabel != "" {
		key, label, done = "u", r.UseLabel, "Used the text from "+r.BeforeLabel
	}
	recordStep := func(doc bool) { *extra.undo = append(*extra.undo, compareStep{before: r.Before, doc: doc}) }
	actions := []diffview.Action{
		{Key: key, Label: label, Run: func(c diffview.Change) {
			if !h.onAChange(c) || !h.takeBack(r.Doc, before.Lines[c.OldStart:c.OldEnd], c, done) {
				return
			}
			recordStep(true)
			again(r, c)
		}},
		{Key: "ctrl+z", Run: func(c diffview.Change) {
			h.undoCompareStep(r, extra.undo, c, again)
		}},
	}
	if r.KeepLabel != "" {
		actions = append(actions, diffview.Action{Key: "k", Label: r.KeepLabel, Run: func(c diffview.Change) {
			if !h.onAChange(c) {
				return
			}
			recordStep(false)
			next := r
			next.Before = keepAfter(before, after.Lines[c.NewStart:c.NewEnd], c)
			again(next, c)
		}})
	}
	actions = append(actions, diffview.Action{Key: "a", Label: "keep both", Run: func(c diffview.Change) {
		h.keepBothCompareChange(r, before, after, lang, c, recordStep, again)
	}})
	if r.Restore {
		actions = append(actions, diffview.Action{Key: "r", Label: "restore all", Minor: true, Run: func(diffview.Change) {
			h.confirmRestore(r, before, closeOverlay)
		}})
	}
	return actions
}

func (h *host) undoCompareStep(r plugin.CompareRequest, undo *[]compareStep, c diffview.Change, again func(plugin.CompareRequest, diffview.Change)) {
	steps := *undo
	if len(steps) == 0 {
		h.m.setStatus("Nothing to undo in this comparison")
		return
	}
	last := steps[len(steps)-1]
	*undo = steps[:len(steps)-1]
	if last.doc {
		r.Doc.Buffer().Undo()
	}
	next := r
	next.Before = last.before
	h.m.setStatus("Undone")
	again(next, c)
}

func (h *host) keepBothCompareChange(
	r plugin.CompareRequest,
	before, after gitstate.Text,
	lang string,
	c diffview.Change,
	recordStep func(bool),
	again func(plugin.CompareRequest, diffview.Change),
) {
	if !h.onAChange(c) {
		return
	}
	if c.OldStart == c.OldEnd {
		h.Toast(plugin.ToastInfo, "Nothing to keep from "+r.BeforeLabel+" here: this change only adds text.")
		return
	}
	theirs, yours := before.Lines[c.OldStart:c.OldEnd], after.Lines[c.NewStart:c.NewEnd]
	sentences := merge.ProseLanguage(lang, r.Doc.Path()) && proseRange(before.Lines, c.OldStart, c.OldEnd) && proseRange(after.Lines, c.NewStart, c.NewEnd)
	both := merge.Both(theirs, yours, sentences)
	done := "Kept both versions"
	if len(both) == len(theirs)+len(yours) && r.AfterLabel != "" && r.BeforeLabel != "" {
		done = "Kept both: " + r.AfterLabel + " first, then " + r.BeforeLabel
	}
	if !h.takeBack(r.Doc, both, c, done) {
		return
	}
	recordStep(true)
	next := r
	if r.KeepLabel != "" {
		next.Before = keepAfter(before, both, c)
	}
	again(next, c)
}

func (h *host) finishCompareOverlay(r plugin.CompareRequest, extra compareExtra, beforeLines []string) {
	if extra.settle != nil && r.Doc != nil {
		now := gitstate.SplitText(r.Doc.Buffer().Bytes()).Lines
		extra.settle(r.Before, len(gitstate.DiffLines(beforeLines, now)))
	}
	if r.OnClose != nil {
		r.OnClose()
	}
}

func (h *host) onAChange(c diffview.Change) bool {
	if c.Index >= 0 {
		return true
	}
	h.Toast(plugin.ToastInfo, "There is no change here: press n to go to the next one.")
	return false
}

func keepAfter(before gitstate.Text, kept []string, c diffview.Change) string {
	lines := slices.Concat(before.Lines[:c.OldStart], kept, before.Lines[c.OldEnd:])
	text := strings.Join(lines, "\n")
	if before.FinalNewline {
		text += "\n"
	}
	return text
}

func compareLanguage(r plugin.CompareRequest, before, after []string) string {
	if r.Language != "" {
		return r.Language
	}
	name := r.Title
	if r.Doc != nil {
		name = r.Doc.Name()
	}
	first := ""
	for _, lines := range [][]string{after, before} {
		if len(lines) > 0 {
			first = lines[0]
			break
		}
	}
	return markdown.DetectLanguage(name, first)
}

func proseRange(lines []string, start, end int) bool {
	return !slices.Contains(merge.ProseLines(lines)[start:end], false)
}

func orEmpty(lines []string) []string {
	if lines == nil {
		return []string{}
	}
	return lines
}

func compareChange(c diffview.Change) plugin.CompareChange {
	return plugin.CompareChange{Index: c.Index, BeforeStart: c.OldStart, BeforeEnd: c.OldEnd, AfterStart: c.NewStart, AfterEnd: c.NewEnd}
}

func (h *host) takeBack(d plugin.Document, lines []string, c diffview.Change, done string) bool {
	if err := diffview.TakeBack(d, lines, c); err != nil {
		h.Toast(plugin.ToastError, "Could not take the change back: "+plugin.ErrorReason(err))
		return false
	}
	h.m.setStatus(done + h.m.undoHint())
	return true
}

func (h *host) relativePath(d plugin.Document) string {
	if d.Path() == "" {
		return d.Name()
	}
	if rel, err := filepath.Rel(h.VaultRoot(), d.Path()); err == nil && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return d.Path()
}

func (h *host) openCompareTab(r plugin.CompareRequest, o diffview.Options) {
	name := r.Title
	if r.Doc != nil {
		name = h.relativePath(r.Doc)
	}
	lines, _ := gitstate.UnifiedDiff(name, name, o.Old, o.New)
	title := path.Base(name) + " · " + r.BeforeLabel + " → " + r.AfterLabel
	h.OpenVirtualDocument(plugin.VirtualDocument{
		Key: "compare\x00" + name + "\x00" + r.BeforeLabel, Name: title,
		Content: strings.Join(lines, "\n") + "\n", LanguageHint: name + ".diff",
	})
}

func (m *Model) undoHint() string {
	if m.workspace.HistoryError() != nil {
		return ""
	}
	if keys := m.shownKeys("editor.undo"); keys != "" {
		return " · " + keys + " undoes it"
	}
	return ""
}

func (h *host) confirmRestore(r plugin.CompareRequest, before gitstate.Text, closeCompare func()) {
	d := r.Doc
	from := r.BeforeLabel
	if from == "" {
		from = "the other side"
	}
	h.m.confirm(h.Owner, plugin.ConfirmOptions{
		Title:   "Restore This Version",
		Message: "Replace the text of " + d.Name() + " with the version from " + from + "? You can undo this.",
		Buttons: []plugin.Button{{Label: "Restore", Default: true}, {Label: "Cancel"}},
		OnChoice: func(index int) {
			if index != 0 {
				return
			}
			text := strings.Join(before.Lines, "\n")
			if before.FinalNewline {
				text += "\n"
			}
			kept := plugin.KeepBeforeReplacing(h, d, history.BeforeRestore)
			if kept == plugin.ReplaceRefused {
				h.Toast(plugin.ToastWarn, plugin.NotUpdated(d.Name()))
				return
			}
			if err := d.Apply([]buffer.Edit{{Range: buffer.Range{End: d.Buffer().End()}, Text: text}}); err != nil {
				h.Toast(plugin.ToastError, "Could not restore: "+plugin.ErrorReason(err))
				return
			}
			closeCompare()
			if kept == plugin.VersionNotKept {
				h.Toast(plugin.ToastWarn, plugin.VersionNotSaved(d.Name()))
			}
			h.m.setStatus("Restored the version from " + from + h.m.undoHint())
		},
	})
}

const viewChangesLabel = "View Changes"

func (m *Model) compareWithDisk(d *app.Document, before, after string, onClose func()) {
	data, err := m.opts.FS.ReadFile(d.Path())
	if err != nil {
		m.toast(plugin.ToastError, "Could not read "+d.Name()+": "+m.pathProblem(err, d.Name()))
		onClose()
		return
	}
	m.hostFor(shellOwner).OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: before, AfterLabel: after, Before: string(data), Doc: d, OnClose: onClose})
}

func (m *Model) compareTheirs(d *app.Document, onClose func()) {
	data, err := m.opts.FS.ReadFile(d.Path())
	if err != nil {
		m.toast(plugin.ToastError, "Could not read "+d.Name()+": "+m.pathProblem(err, d.Name()))
		onClose()
		return
	}
	m.hostFor(shellOwner).openCompare(plugin.CompareRequest{
		Title: d.Name(), BeforeLabel: theirsLabel, AfterLabel: yoursLabel, Before: string(data), Doc: d, UseLabel: "use theirs", OnClose: onClose,
	}, compareExtra{base: orEmpty(gitstate.SplitText([]byte(d.Base())).Lines)})
}

const (
	theirsLabel = "Theirs (from disk)"
	yoursLabel  = "Yours"
)
