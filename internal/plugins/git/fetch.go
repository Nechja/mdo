package git

import (
	"context"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

const fetchTick = 5 * time.Second

func (p *Plugin) startFetching() {
	p.stopFetch = p.h.After(fetchTick, func() {
		p.fetchDue()
		p.startFetching()
	})
}

func (p *Plugin) fetchDue() {
	minutes := p.intOption(optionFetchMinutes, 0)
	if minutes <= 0 {
		return
	}
	every := time.Duration(minutes) * time.Minute
	now := p.now()
	for _, r := range p.repos {
		if r.repo == nil || r.repo.Bare() || r.busy() || r.fetching || !r.loaded || r.status.Branch.Upstream == "" || now.Sub(r.fetchedAt) < every {
			continue
		}
		p.backgroundFetch(r, now)
	}
}

func (p *Plugin) backgroundFetch(r *repoState, now time.Time) {
	r.fetching, r.fetchedAt = true, now
	repo := p.automatic(r)
	plugin.Async(p.h, func() (gitstate.Upstream, error) {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		if err := repo.Fetch(ctx); err != nil {
			return gitstate.Upstream{}, err
		}
		return repo.Upstream(ctx)
	}, func(u gitstate.Upstream, err error) {
		r.fetching = false
		if err != nil {
			p.h.Logf("git: background fetch: %v", err)
			return
		}
		r.scheduleRefresh()
		if u.Rewritten && u.Tip != r.rewriteSeen {
			r.rewriteSeen = u.Tip
			p.h.ToastWithAction(plugin.ToastWarn, nonEmpty(u.Author, "Someone")+" rewrote "+u.Branch()+" on the server.", plugin.ToastAction{Label: "Review", Run: func() { p.offerRewrite(r, u) }})
		}
	})
}
