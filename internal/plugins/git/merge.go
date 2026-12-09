package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	mergeTitle    = "Merge in progress"
	finishLabel   = "Commit to finish"
	abortLabel    = "Abort"
	allResolved   = "All conflicts resolved · Commit to finish the merge"
	mergePanelRow = 2
)

func (p *Plugin) registerMerge() {
	merging := func() bool { r := p.current(); return r != nil && r.merging }
	keywords := []string{"merge", "conflict"}
	p.h.AddCommand(plugin.Command{ID: "git.commit-merge", Title: "Commit Merge", Category: category, Keywords: keywords, Enabled: merging, Run: p.finishMerge})
	p.h.AddCommand(plugin.Command{ID: "git.abort-merge", Title: "Abort Merge", Category: category, Keywords: keywords, Enabled: merging, Run: p.abortMerge})
}

func (p *Plugin) conflictLineFrom(d plugin.Document) int {
	line := d.Buffer().Cursor().Line
	ds, ok := p.docState(d)
	if !ok {
		return line
	}
	p.scanConflicts(ds)
	for _, c := range ds.conflicts {
		if c.End >= line {
			return max(c.Start, line)
		}
	}
	return line
}

func (p *Plugin) mergeState(r *repoState, merging bool) {
	started := merging && !r.merging
	r.merging = merging
	if started {
		p.prefillMergeMessage(r)
	}
	if r.announceResolved && len(r.status.Conflicts()) == 0 {
		r.announceResolved = false
		if merging {
			p.h.ToastWithAction(plugin.ToastSuccess, allResolved, plugin.ToastAction{Label: finishLabel, Run: p.finishMerge})
		}
	}
}

func mergeMessage(r *repoState) string {
	data, err := os.ReadFile(filepath.Join(r.repo.GitDir(), "MERGE_MSG"))
	if err != nil {
		return ""
	}
	var keep []string
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "#") {
			keep = append(keep, strings.TrimRight(line, "\r"))
		}
	}
	return firstLine(strings.TrimSpace(strings.Join(keep, "\n")))
}

func (p *Plugin) prefillMergeMessage(r *repoState) {
	if strings.TrimSpace(p.panel.message.Value()) == "" {
		p.panel.message.SetValue(mergeMessage(r))
		p.panel.message.SetCursor(0)
	}
}

func (p *Plugin) finishMerge() {
	r := p.current()
	if r == nil || !r.merging {
		return
	}
	if n := len(r.status.Conflicts()); n > 0 {
		p.h.Toast(plugin.ToastWarn, "Resolve "+plural(n, "conflicted file")+" first, then commit to finish the merge.")
		return
	}
	p.prefillMergeMessage(r)
	p.panel.commit()
}

func (p *Plugin) abortMerge() {
	r := p.current()
	if r == nil || !r.merging {
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Abort Merge",
		Message: "Stop the merge and put every file back the way it was before it started?",
		Buttons: []plugin.Button{{Label: "Abort Merge", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			repo := r.repo
			r.run("Aborting merge…", localTimeout, func(ctx context.Context) error { return repo.AbortMerge(ctx) }, func(err error) {
				if err != nil {
					p.fail(r, "merge", err)
					return
				}
				p.panel.message.Clear()
				p.h.SetStatusMessage("Merge aborted")
			})
		},
	})
}

func (p *Plugin) stageResolved(r *repoState, paths ...string) {
	left := 0
	for _, e := range r.status.Conflicts() {
		if !containsPath(paths, e.Path) {
			left++
		}
	}
	repo := r.repo
	r.run("Staging…", localTimeout, func(ctx context.Context) error { return repo.Stage(ctx, paths...) }, func(err error) {
		if err != nil {
			p.fail(r, "add", err)
			return
		}
		r.announceResolved = left == 0
	})
}

func containsPath(paths []string, path string) bool {
	for _, p := range paths {
		if p == path {
			return true
		}
	}
	return false
}

func (k *panel) drawMerge(c draw.Canvas, y, w int, r *repoState) int {
	if r == nil || !r.merging {
		return 0
	}
	c.TextTruncated(1, y, w-2, mergeTitle, c.StyleOn(theme.DiagWarning, theme.Sidebar).With(draw.Bold))
	link := c.StyleOn(theme.MDLinkText, theme.Sidebar)
	x := 1
	for i, a := range []struct {
		label string
		run   func()
	}{{finishLabel, k.p.finishMerge}, {abortLabel, k.p.abortMerge}} {
		if i > 0 {
			x += c.Text(x, y+1, " · ", c.StyleOn(theme.TextMuted, theme.Sidebar))
		}
		width := c.TextMax(x, y+1, max(0, w-1-x), a.label, link)
		run := a.run
		c.OnMouse(draw.Rect{X: x, Y: y + 1, W: width, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				run()
			}
		})
		x += width
	}
	return mergePanelRow
}
