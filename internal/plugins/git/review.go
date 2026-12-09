package git

import (
	"context"
	"os"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerReview() {
	p.h.AddCommand(plugin.Command{
		ID: "git.compare-in-editor", Title: "Open Comparison in Editor", Category: category,
		Keywords: []string{"review", "compare", "branch", "patch", "tab", "main pane"},
		Enabled:  p.comparing, Run: p.openComparison,
	})
	plugin.AddVersionSource(p.h, plugin.VersionSource{Owner: ID + ".history", Offer: p.fileHistoryOffer})
}

const comparePrevious = "compare.previous"

func (p *Plugin) historyLinks(rel string) []plugin.PickAction {
	if rel == "" {
		return nil
	}
	return []plugin.PickAction{{Label: "Also saved versions", Detail: "Compare with Previous Version…", Run: func() { p.h.RunCommand(comparePrevious) }}}
}

func (p *Plugin) fileHistoryOffer() (plugin.VersionOffer, bool) {
	if ds, ok := p.docState(p.h.ActiveDocument()); !ok || ds.rel == "" || !p.gitTools() {
		return plugin.VersionOffer{}, false
	}
	return plugin.VersionOffer{
		Action: plugin.PickAction{Label: "Just the commits", Detail: "File History…", Run: p.fileHistory},
		Toast:  "Its commits are in File History.",
		Label:  "File History",
	}, true
}

func (p *Plugin) openComparison() {
	r := p.current()
	if r == nil || r.compare == nil {
		return
	}
	c, repo := r.compare, r.repo
	reqs := p.compareList(r).reqs
	done := p.h.Busy("Loading the comparison…")
	plugin.Async(p.h, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var out []string
		for _, req := range reqs {
			old, cur, err := readSides(ctx, repo, req)
			if err != nil {
				return "", err
			}
			out = append(out, patchSection(req, old, cur)...)
		}
		return strings.Join(out, "\n") + "\n", nil
	}, func(text string, err error) {
		done()
		if err != nil {
			p.fail(r, "diff", err)
			return
		}
		p.h.OpenVirtualDocument(plugin.VirtualDocument{
			Key:  commitKind + repo.Root() + "\x00compare\x00" + c.base + "\x00" + c.after(),
			Name: c.title(), Content: text, LanguageHint: "compare.diff",
		})
	})
}

func readSides(ctx context.Context, repo gitstate.Repo, req diffRequest) (old, cur gitstate.Text, err error) {
	if req.hasOld {
		data, err := repo.Show(ctx, req.oldRev, req.oldPath)
		if err != nil {
			return old, cur, err
		}
		old = gitstate.SplitText(data)
	}
	if !req.hasNew {
		return old, cur, nil
	}
	var data []byte
	if req.fromDisk {
		data, err = os.ReadFile(repo.Abs(req.newPath))
	} else {
		data, err = repo.Show(ctx, req.newRev, req.newPath)
	}
	return old, gitstate.SplitText(data), err
}

func patchSection(req diffRequest, old, cur gitstate.Text) []string {
	lines := []string{"diff --git a/" + req.oldPath + " b/" + req.newPath}
	switch {
	case !req.hasOld:
		lines = append(lines, "new file mode 100644")
	case !req.hasNew:
		lines = append(lines, "deleted file mode 100644")
	case req.oldPath != req.newPath:
		lines = append(lines, "rename from "+req.oldPath, "rename to "+req.newPath)
	}
	if old.Binary || cur.Binary {
		return append(lines, "Binary files differ")
	}
	body, _ := gitstate.UnifiedDiff(req.oldPath, req.newPath, old.Lines, cur.Lines)
	return append(lines, body...)
}
