package git

import (
	"context"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

type sinceChoice struct {
	label string
	from  time.Time
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func sinceChoices(now time.Time) []sinceChoice {
	today := startOfDay(now)
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	return []sinceChoice{
		{"Today", today},
		{"Yesterday", today.AddDate(0, 0, -1)},
		{"This week (since Monday)", monday},
		{"Last week (since Monday a week ago)", monday.AddDate(0, 0, -7)},
		{"The last 30 days", today.AddDate(0, 0, -30)},
	}
}

func (p *Plugin) changesSince() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	now := p.now()
	var items []plugin.PickItem
	for _, c := range sinceChoices(now) {
		items = append(items, plugin.PickItem{Label: c.label, Detail: c.from.Format("Mon 2 Jan 2006"), Data: c})
	}
	items = append(items, plugin.PickItem{Label: "A Date…", Detail: "YYYY-MM-DD", Data: sinceChoice{}})
	p.h.Pick(plugin.PickOptions{
		Title: "Changes Since…", Placeholder: "What changed in this repository since when?", Items: items,
		OnAccept: func(item plugin.PickItem) {
			c := item.Data.(sinceChoice)
			if c.from.IsZero() {
				p.askSinceDate(r)
				return
			}
			p.compareSince(r, c.from)
		},
	})
}

func (p *Plugin) askSinceDate(r *repoState) {
	p.h.Prompt(plugin.PromptOptions{
		Title: "Changes Since a Date", Label: "Date", Placeholder: p.now().AddDate(0, 0, -7).Format(time.DateOnly),
		Validate: func(v string) string {
			if _, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(v), time.Local); err != nil {
				return "Type a date like " + p.now().Format(time.DateOnly)
			}
			return ""
		},
		OnAccept: func(v string) {
			if t, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(v), time.Local); err == nil {
				p.compareSince(r, t)
			}
		},
	})
}

func (p *Plugin) compareSince(r *repoState, from time.Time) {
	repo := r.repo
	label := from.Format("Mon 2 Jan")
	plugin.Async(p.h, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		rev, err := repo.CommitBefore(ctx, from.Format("2006-01-02 15:04:05 -0700"))
		if err != nil || rev == "" {
			return emptyTree, err
		}
		return rev, nil
	}, func(rev string, err error) {
		if err != nil && !r.status.Branch.Initial {
			p.fail(r, "rev-list", err)
			return
		}
		spec := comparison{base: label, head: "now", since: rev, uncommitted: true}
		p.compareRange(r, spec, "Nothing changed since "+label+".", nil)
	})
}

func (p *Plugin) openCommitChanges(r *repoState, c gitstate.Commit) {
	repo := r.repo
	plugin.Async(p.h, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if repo.Exists(ctx, c.Hash+"^", "") {
			return c.Hash + "^", nil
		}
		return emptyTree, nil
	}, func(parent string, _ error) {
		spec := comparison{base: "before " + c.Short, head: c.Short + " " + c.Subject, since: parent, rev: c.Hash}
		p.compareRange(r, spec, c.Short+" changes no files.", func(*comparison) {
			p.openFromList(p.compareList(r), 0)
		})
	})
}
