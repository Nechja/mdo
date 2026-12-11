package git

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

type repoState struct {
	p                *Plugin
	repo             gitstate.Repo
	opening          bool
	failed           string
	status           gitstate.Status
	loaded           bool
	loading          bool
	stale            bool
	gen              int
	cancel           context.CancelFunc
	refresh          func()
	watcher          gitstate.Watcher
	stamp            string
	baseGen          int
	badges           map[string]plugin.TreeBadge
	badgesGen        int
	statusSeq        int
	op               string
	opCancel         context.CancelFunc
	output           string
	closed           bool
	compare          *comparison
	operation        gitstate.Operation
	fetching         bool
	fetchedAt        time.Time
	rewriteSeen      string
	announceResolved bool
	finishResolved   bool
	unmarked         map[string]bool
	history          authorship
	starter          bool
	held             *dirtySync
	jumpTo           string
	exportsKept      bool
	heldPush         bool
}

const statusTimeout = 2 * time.Minute

func (r *repoState) scheduleRefresh() {
	if !r.closed && r.refresh != nil {
		r.refresh()
	}
}

func (r *repoState) load() {
	if r.closed {
		return
	}
	if r.repo == nil || r.repo.Bare() {
		r.loaded = r.repo != nil
		return
	}
	if r.cancel != nil {
		r.cancel()
	}
	r.gen++
	gen := r.gen
	ctx, cancel := context.WithTimeout(context.Background(), statusTimeout)
	r.cancel, r.loading = cancel, true
	repo := r.repo
	var op gitstate.Operation
	plugin.Async(r.p.h, func() (gitstate.Status, error) {
		defer cancel()
		s, err := repo.Status(ctx)
		if err == nil {
			op = repo.Operation(ctx)
		}
		return s, err
	}, func(s gitstate.Status, err error) {
		if gen != r.gen {
			return
		}
		r.loading, r.cancel = false, nil
		if err != nil {
			if ctx.Err() == nil {
				r.p.h.Logf("git status: %v", err)
				r.failed = lastLine(gitstate.Output(err))
			}
			return
		}
		r.failed = ""
		r.status, r.loaded = s, true
		r.p.operationState(r, op)
		r.statusSeq++
		stamp := r.indexStamp()
		if stamp != r.stamp {
			r.stamp = stamp
			r.baseGen++
		}
		r.p.statusChanged(r)
	})
}

func (r *repoState) indexStamp() string {
	var out []byte
	for _, name := range []string{"index", "HEAD", "MERGE_HEAD"} {
		if info, err := os.Stat(filepath.Join(r.repo.GitDir(), name)); err == nil {
			out = append(out, info.ModTime().String()...)
			out = append(out, byte(info.Size()))
		}
		out = append(out, '|')
	}
	return string(out)
}

func (r *repoState) checkStat() {
	if r.repo == nil || r.repo.Bare() {
		return
	}
	if r.watcher == nil || r.indexStamp() != r.stamp {
		r.scheduleRefresh()
	}
}

func (r *repoState) watch() {
	if r.repo.Bare() {
		return
	}
	repo, client := r.repo, r.p.client
	plugin.Async(r.p.h, func() (gitstate.Watcher, error) {
		return client.Watch(repo.WatchPaths(), repo.Root())
	}, func(w gitstate.Watcher, err error) {
		if err != nil {
			r.p.h.Logf("git watch: %v", err)
			return
		}
		if r.closed {
			w.Close()
			return
		}
		r.watcher = w
		r.awaitEvent()
	})
}

func (r *repoState) awaitEvent() {
	events := r.watcher.Events()
	r.p.h.Go(func() any {
		_, ok := <-events
		return ok
	}, func(result any) {
		if ok, _ := result.(bool); !ok {
			return
		}
		if r.closed {
			return
		}
		r.scheduleRefresh()
		r.awaitEvent()
	})
}

func (r *repoState) close() {
	r.closed = true
	r.gen++
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	if r.watcher != nil {
		r.watcher.Close()
		r.watcher = nil
	}
	r.refresh = nil
}

func (r *repoState) busy() bool { return r.op != "" }

func (r *repoState) run(label string, timeout time.Duration, work func(ctx context.Context) error, done func(err error)) {
	if r.busy() {
		r.p.h.Toast(plugin.ToastInfo, "Git is still busy: "+r.op)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	r.op, r.opCancel = label, cancel
	stop := r.p.h.Busy(label)
	release := r.p.h.HoldDiskChecks()
	r.p.h.Redraw()
	plugin.Async(r.p.h, func() (struct{}, error) {
		defer cancel()
		return struct{}{}, work(ctx)
	}, func(_ struct{}, err error) {
		defer release()
		stop()
		r.op, r.opCancel = "", nil
		defer r.p.prune()
		r.scheduleRefresh()
		if done != nil {
			done(err)
		}
		r.p.h.Redraw()
	})
}

func (r *repoState) cancelOp() bool {
	if r.opCancel == nil {
		return false
	}
	r.opCancel()
	return true
}
