package grammar

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const paragraphReach = 200

type job struct {
	docID   int
	lines   []string
	lineMap []int
	offsets []int
	text    string
	model   bool
	manual  bool
	name    string
	cancel  context.CancelFunc
	stopped bool
	finish  func()

	progress func(ports.GrammarProgress)
}

type jobResult struct {
	issues []ports.GrammarIssue
	err    error
}

func newJob(d plugin.Document, first, last int) *job {
	b := d.Buffer()
	j := &job{docID: d.ID()}
	offset := 0
	for line := first; line <= last; line++ {
		text := b.Line(line)
		j.lines = append(j.lines, text)
		j.lineMap = append(j.lineMap, line)
		j.offsets = append(j.offsets, offset)
		offset += len(text) + 1
	}
	j.text = strings.Join(j.lines, "\n")
	return j
}

func (j *job) track(change buffer.Change) {
	for i, line := range j.lineMap {
		if line < 0 {
			continue
		}
		if shifted, ok := shiftLine(line, change); ok {
			j.lineMap[i] = shifted
		} else {
			j.lineMap[i] = -1
		}
	}
}

func (j *job) alive() bool {
	for _, line := range j.lineMap {
		if line >= 0 {
			return true
		}
	}
	return false
}

func (j *job) locate(offset int) (index, col int) {
	index = sort.Search(len(j.offsets), func(i int) bool { return j.offsets[i] > offset }) - 1
	index = max(0, index)
	return index, min(offset-j.offsets[index], len(j.lines[index]))
}

func (j *job) place(found ports.GrammarIssue) (issue, bool) {
	if found.Start < 0 || found.End > len(j.text) || found.Start >= found.End {
		return issue{}, false
	}
	startIndex, startCol := j.locate(found.Start)
	endIndex, endCol := j.locate(found.End)
	startLine := j.lineMap[startIndex]
	for i := startIndex; i <= endIndex; i++ {
		if j.lineMap[i] < 0 || j.lineMap[i]-startLine != i-startIndex {
			return issue{}, false
		}
	}
	return issue{
		rng: buffer.Range{
			Start: buffer.Pos{Line: startLine, Col: startCol},
			End:   buffer.Pos{Line: j.lineMap[endIndex], Col: endCol},
		},
		original: j.text[found.Start:found.End], message: found.Message, replacement: found.Replacement,
	}, true
}

func (p *Plugin) launch(d plugin.Document, j *job, checker ports.GrammarChecker) {
	st := p.state(d)
	ctx, cancel := context.WithCancel(context.Background())
	if j.progress != nil && p.port != nil {
		ctx = p.port.WithProgress(ctx, j.progress)
	}
	j.cancel = cancel
	st.jobs = append(st.jobs, j)
	text := j.text
	p.h.Go(func() any {
		issues, err := checker.Check(ctx, text)
		return jobResult{issues: issues, err: err}
	}, func(result any) {
		cancel()
		p.finish(j, result.(jobResult))
	})
}

func (p *Plugin) detach(j *job) {
	if j.finish != nil {
		j.finish()
		j.finish = nil
	}
	if p.modelRun == j {
		p.modelRun = nil
	}
	st := p.docs[j.docID]
	if st == nil {
		return
	}
	for i, other := range st.jobs {
		if other == j {
			st.jobs = append(st.jobs[:i], st.jobs[i+1:]...)
			return
		}
	}
}

func (p *Plugin) relabel(j *job, label string) {
	if j.finish == nil {
		return
	}
	previous := j.finish
	j.finish = p.h.Busy(label)
	previous()
}

func (p *Plugin) stop(j *job) {
	j.stopped = true
	j.cancel()
	p.detach(j)
}

func (p *Plugin) finish(j *job, result jobResult) {
	if j.stopped {
		return
	}
	p.detach(j)
	d := p.document(j.docID)
	st := p.docs[j.docID]
	if d == nil || st == nil || errors.Is(result.err, context.Canceled) {
		return
	}
	var errKind ports.GrammarErrorKind
	if result.err != nil && p.port != nil {
		errKind = p.port.ErrorKind(result.err)
	}
	failed := j.model && result.err != nil && errKind != ports.GrammarErrBadOutput
	placed, skipped := 0, 0
	if !failed {
		placed, skipped = p.merge(d, st, j, result.issues)
	}
	p.revision++
	switch {
	case j.model && result.err != nil:
		p.lastError = result.err.Error()
		missing := errKind == ports.GrammarErrModelNotFound
		problem := p.h.Settings().Grammar.Model + " is not on " + hostOf(p.h.Settings().Grammar.BaseURL)
		switch {
		case missing && j.manual:
			p.h.Toast(plugin.ToastError, "Grammar: "+result.err.Error())
			p.offerOtherModels(problem)
		case missing:
			p.missingModel = problem
			p.h.Toast(plugin.ToastError, "Grammar: "+problem+". Choose another in the status bar.")
		default:
			p.h.Toast(plugin.ToastError, "Grammar: "+result.err.Error())
		}
	case j.model:
		p.lastError, p.missingModel = "", ""
	}
	if (j.manual || j.model) && result.err == nil {
		p.h.SetStatusMessage(summary(placed, skipped))
	}
	p.h.Redraw()
}

func summary(placed, skipped int) string {
	text := "Grammar: " + plural(placed, "issue")
	if placed == 0 {
		text = "Grammar: no issues found"
	}
	if skipped > 0 {
		text += " (" + plural(skipped, "result") + " on edited lines skipped)"
	}
	return text
}

func (p *Plugin) mergePart(j *job, step ports.GrammarProgress) {
	d, st := p.document(j.docID), p.docs[j.docID]
	if d == nil || st == nil {
		return
	}
	first, _ := j.locate(step.Start)
	last, _ := j.locate(step.End - 1)
	p.place(d, st, j, first, last, step.Issues)
	p.revision++
}

func (p *Plugin) merge(d plugin.Document, st *docIssues, j *job, found []ports.GrammarIssue) (placed, skipped int) {
	return p.place(d, st, j, 0, len(j.lineMap)-1, found)
}

func (p *Plugin) place(d plugin.Document, st *docIssues, j *job, first, last int, found []ports.GrammarIssue) (placed, skipped int) {
	b := d.Buffer()
	cleared := map[int]bool{}
	for _, line := range j.lineMap[first : last+1] {
		if line >= 0 {
			cleared[line] = true
		}
	}
	st.clearLines(cleared)
	for _, f := range found {
		is, ok := j.place(f)
		if !ok || is.rng.End.Line >= b.LineCount() || b.TextRange(is.rng) != is.original {
			skipped++
			continue
		}
		if st.dismissed[is.key()] {
			continue
		}
		st.issues = append(st.issues, is)
		placed++
	}
	st.sort()
	return placed, skipped
}

func (p *Plugin) document(id int) plugin.Document {
	for _, d := range p.h.Documents() {
		if d.ID() == id {
			return d
		}
	}
	return nil
}

func (p *Plugin) checkWithRules(d plugin.Document, first, last int, manual bool) {
	if d.Buffer().LineCount() == 0 || last < first {
		return
	}
	j := newJob(d, first, last)
	j.manual = manual
	p.launch(d, j, p.rules)
}

func (p *Plugin) checkWholeWithRules(d plugin.Document, manual bool) {
	st := p.state(d)
	st.checked, st.dirty = true, false
	p.checkWithRules(d, 0, d.Buffer().LineCount()-1, manual)
}

func blank(d plugin.Document, line int) bool {
	return strings.TrimSpace(d.Buffer().Line(line)) == ""
}

func paragraphAround(d plugin.Document, from, to int) (first, last int) {
	n := d.Buffer().LineCount()
	first, last = max(0, min(from, n-1)), max(0, min(to, n-1))
	for reach := 0; first > 0 && !blank(d, first-1) && reach < paragraphReach; reach++ {
		first--
	}
	for reach := 0; last < n-1 && !blank(d, last+1) && reach < paragraphReach; reach++ {
		last++
	}
	return first, last
}

func (p *Plugin) recheckDirty() {
	if p.provider != settings.GrammarRules {
		return
	}
	for _, d := range p.h.Documents() {
		st := p.docs[d.ID()]
		if st == nil || !st.dirty {
			continue
		}
		st.dirty = false
		first, last := paragraphAround(d, st.dirtyFrom, st.dirtyTo)
		p.checkWithRules(d, first, last, false)
	}
}

func (p *Plugin) documentChanged(d plugin.Document, change buffer.Change) {
	st := p.docs[d.ID()]
	if st == nil {
		return
	}
	own := p.own
	if own != nil && (own.docID != d.ID() || change.FirstLine != own.line || change.OldLastLine != own.line || change.NewLastLine != own.line) {
		own = nil
	}
	st.track(change, own, d.Buffer().Line)
	p.revision++
	if run := p.modelRun; run != nil && run.docID == d.ID() && !run.alive() {
		p.stop(run)
		p.h.SetStatusMessage("Grammar check cancelled: the text changed")
	}
	if p.provider == settings.GrammarRules {
		p.recheckSoon()
	}
}

func (p *Plugin) cancelModelRun(message string) bool {
	run := p.modelRun
	if run == nil {
		return false
	}
	p.stop(run)
	if message != "" {
		p.h.SetStatusMessage(message)
	}
	return true
}

func (p *Plugin) checkWithModel(d plugin.Document, manual bool) {
	cfg := p.h.Settings().Grammar
	checker, err := p.modelChecker(cfg)
	if err != nil {
		p.lastError = err.Error()
		p.h.Toast(plugin.ToastError, "Grammar: "+err.Error())
		return
	}
	host := hostOf(checker.BaseURL())
	if isLoopback(checker.BaseURL()) || p.hostConfirmed(host) {
		p.startModelRun(d, checker, manual)
		return
	}
	docID := d.ID()
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Send Text to Another Computer?",
		Message: "Grammar checking will send the text of “" + d.Name() + "” to\n" + checker.BaseURL() +
			"\nfor the model " + cfg.Model + ".",
		Buttons: []plugin.Button{{Label: "Send", Default: true}, {Label: "Cancel"}},
		OnChoice: func(choice int) {
			target := p.document(docID)
			if choice != 0 || target == nil {
				p.h.SetStatusMessage("Grammar check cancelled: nothing was sent")
				return
			}
			p.rememberHost(host)
			p.startModelRun(target, checker, manual)
		},
	})
}

func (p *Plugin) startModelRun(d plugin.Document, checker ports.ModelGrammarChecker, manual bool) {
	p.cancelModelRun("")
	if d.Buffer().LineCount() == 0 {
		return
	}
	j := newJob(d, 0, d.Buffer().LineCount()-1)
	j.model, j.manual, j.name = true, manual, checker.Name()
	label := "Checking grammar · " + checker.Name()
	if checker.Warm() {
		j.finish = p.h.Busy(label)
	} else {
		j.finish = p.h.Busy(label + " · waiting for the model…")
	}
	j.progress = func(step ports.GrammarProgress) {
		p.h.Post(func() {
			if p.modelRun != j {
				return
			}
			if step.End > step.Start {
				p.mergePart(j, step)
			}
			if step.Done > 0 && step.Total > 1 {
				p.relabel(j, fmt.Sprintf("%s · %d/%d", label, step.Done, step.Total))
			}
			p.h.Redraw()
		})
	}
	p.modelRun = j
	p.lastError = ""
	p.launch(d, j, checker)
}
