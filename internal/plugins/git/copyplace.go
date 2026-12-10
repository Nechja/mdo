package git

import (
	"context"
	"errors"
	"path"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

const (
	errOtherHistory = sentinel("that place already has its own history")
	errStarterFiles = sentinel("that place has only the files it was created with")
)

type copyTarget struct {
	branch string
	files  []string
}

func (t copyTarget) ref() string { return backupRemote + "/" + t.branch }

func (p *Plugin) startCopying(url string) {
	r := p.vault
	repo := r.repo
	var target copyTarget
	done := p.h.Busy("Copying your notes…")
	plugin.Async(p.h, func() (struct{}, error) {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		var err error
		target, err = copyBackup(ctx, repo, url)
		if err != nil && err != errStarterFiles {
			_ = repo.RemoveRemote(ctx, backupRemote)
		}
		return struct{}{}, err
	}, func(_ struct{}, err error) {
		done()
		switch {
		case err == errStarterFiles:
			p.confirmStarterFiles(r, target)
		case err == errOtherHistory:
			p.h.Toast(plugin.ToastWarn, "Nothing was copied: that place already has other notes or code in its history. Use a new, empty repository.")
		case err != nil:
			p.h.Toast(plugin.ToastWarn, "Could not copy your notes there: "+plainCopyError(err))
		default:
			p.copied()
		}
	})
}

func copyBackup(ctx context.Context, repo gitstate.Repo, url string) (copyTarget, error) {
	var target copyTarget
	switch existing := repo.RemoteURL(ctx, backupRemote); existing {
	case url:
	case "":
		if err := repo.AddRemote(ctx, backupRemote, url); err != nil {
			return target, err
		}
	default:
		if err := repo.RemoveRemote(ctx, backupRemote); err != nil {
			return target, err
		}
		if err := repo.AddRemote(ctx, backupRemote, url); err != nil {
			return target, err
		}
	}
	s, err := repo.Status(ctx)
	if err != nil || s.Branch.Detached || s.Branch.Head == "" {
		return target, err
	}
	target.branch = s.Branch.Head
	err = repo.Publish(ctx, backupRemote, target.branch)
	if gitstate.KindOf(err) != gitstate.FailRejected {
		return target, err
	}
	if err := repo.FetchRemote(ctx, backupRemote); err != nil {
		return target, err
	}
	if _, err := repo.MergeBase(ctx, "HEAD", target.ref()); err == nil {
		return target, errOtherHistory
	}
	target.files, err = repo.TreeFiles(ctx, target.ref())
	if err != nil || !gitstate.OnlyStarterFiles(target.files) {
		return target, errors.Join(errOtherHistory, err)
	}
	return target, errStarterFiles
}

func plainCopyError(err error) string {
	switch gitstate.KindOf(err) {
	case gitstate.FailAuth:
		return "it needs a sign-in MDO cannot give. Run `git push` in a terminal once, then try again."
	case gitstate.FailNetwork:
		return "it could not be reached. Check the address and your connection."
	case gitstate.FailNoRemote:
		return "nothing is at that address. Check it, or create the repository first."
	}
	if errors.Is(err, errOtherHistory) {
		return "that place already has other notes or code in its history. Use a new, empty repository."
	}
	return lastLine(gitstate.Output(err))
}

func (p *Plugin) copied() {
	_ = p.h.SetOption(optionPushAfter, true)
	p.dismissFailures(p.vault)
	p.h.Toast(plugin.ToastSuccess, "Your notes are copied there, and each new version will be too.")
}

func (p *Plugin) confirmStarterFiles(r *repoState, target copyTarget) {
	names := make([]string, len(target.files))
	for i, f := range target.files {
		names[i] = path.Base(f)
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Keep Its Files Too?",
		Message: "That place already has " + strings.Join(names, ", ") + " from when it was created. Keep those next to your notes and copy your notes there? Where both have a file with the same name, yours is kept.",
		Buttons: []plugin.Button{{Label: "Keep Both and Copy", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i != 0 {
				p.removeCopyPlace(r)
				return
			}
			p.mergeStarterFiles(r, target)
		},
	})
}

func (p *Plugin) removeCopyPlace(r *repoState) {
	repo := r.repo
	p.h.Go(func() any {
		ctx, cancel := context.WithTimeout(context.Background(), localTimeout)
		defer cancel()
		return repo.RemoveRemote(ctx, backupRemote)
	}, func(any) { p.h.SetStatusMessage("Nothing was copied") })
}

func (p *Plugin) mergeStarterFiles(r *repoState, target copyTarget) {
	repo := r.repo
	var start string
	r.run("Copying your notes…", remoteTimeout, func(ctx context.Context) error {
		if err := repo.MergeUnrelated(ctx, target.ref(), "Keep the files that were already there", backupName, backupEmail); err != nil {
			if repo.OperationInProgress() {
				_ = repo.AbortMerge(ctx)
			}
			_ = repo.RemoveRemote(ctx, backupRemote)
			return err
		}
		if head, err := repo.Log(ctx, "", 1); err == nil && len(head) > 0 {
			start = head[0].Hash
		}
		if err := repo.Publish(ctx, backupRemote, target.branch); err != nil {
			_ = repo.RemoveRemote(ctx, backupRemote)
			return err
		}
		return nil
	}, func(err error) {
		if start != "" {
			p.recordBackup(repo.Root(), start)
			r.history, r.starter = historyByMDO, false
			p.reloadAll(r)
		}
		if err != nil {
			p.h.Toast(plugin.ToastWarn, "Could not copy your notes there: "+plainCopyError(err))
			return
		}
		p.copied()
	})
}
