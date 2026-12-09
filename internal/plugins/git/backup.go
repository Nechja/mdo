package git

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	backupRemote  = "origin"
	backupMessage = "Start vault backup"
)

func (p *Plugin) registerBackup() {
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".backup", Side: plugin.SideLeft, Priority: 72, Role: theme.StatusMuted, HasRole: true,
		Text: p.backupText, OnClick: p.autoCommitNow,
	})
	p.auto.on = p.boolOption(optionAutoCommit, false)
	p.h.AddSettingsListener(func(settings.Settings) { p.autoCommitToggled() })
}

func (p *Plugin) backupText() string {
	if p.auto.last.IsZero() || !p.boolOption(optionAutoCommit, false) || p.vault == nil || p.vault.repo == nil {
		return ""
	}
	now, when := p.now(), p.auto.last.Local()
	stamp := when.Format("15:04")
	if y, m, d := now.Date(); when.Year() != y || when.Month() != m || when.Day() != d {
		stamp = when.Format("Jan 2 15:04")
	}
	return p.h.Icons().Glyph(icons.Clock) + " last backup " + stamp
}

func (p *Plugin) loadLastBackup(r *repoState) {
	repo := r.repo
	plugin.Async(p.h, func() ([]gitstate.Commit, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return repo.Log(ctx, "", 1)
	}, func(commits []gitstate.Commit, err error) {
		if err == nil && len(commits) > 0 && commits[0].When.After(p.auto.last) {
			p.auto.last = commits[0].When
			p.h.Redraw()
		}
	})
}

func (p *Plugin) autoCommitToggled() {
	on := p.boolOption(optionAutoCommit, false)
	turnedOn := on && !p.auto.on
	p.auto.on = on
	if turnedOn && p.canSetUpBackup() {
		p.offerSetUp("Auto-commit needs the vault to be a git repository.")
	}
}

func (p *Plugin) canSetUpBackup() bool {
	root := p.h.VaultRoot()
	if root == "" || p.vault != nil || !p.client.Available() {
		return false
	}
	r, known := p.dirs[filepath.Clean(root)]
	return !known || r == nil
}

func (p *Plugin) offerSetUp(text string) {
	if !p.canSetUpBackup() {
		p.h.Toast(plugin.ToastInfo, text)
		return
	}
	p.h.ToastWithAction(plugin.ToastInfo, text, plugin.ToastAction{Label: "Set Up Vault Backup", Run: p.setUpBackup})
}

func (p *Plugin) setUpBackup() {
	if !p.canSetUpBackup() {
		p.h.Toast(plugin.ToastInfo, "The vault is already a git repository.")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:       "Set Up Vault Backup",
		Label:       "Remote URL to push to (optional). Leave empty to keep the history on this computer.",
		Placeholder: "git@example.com:me/notes.git",
		OnAccept:    func(url string) { p.initVault(strings.TrimSpace(url)) },
	})
}

type backupResult struct {
	committed bool
	pushErr   error
}

func (p *Plugin) initVault(url string) {
	root := filepath.Clean(p.h.VaultRoot())
	p.saveAll()
	client := p.client
	done := p.h.Busy("Setting up vault backup…")
	plugin.Async(p.h, func() (backupResult, error) {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		return initBackup(ctx, client, root, url)
	}, func(res backupResult, err error) {
		done()
		if err != nil {
			p.fail(nil, "init", err)
			return
		}
		delete(p.dirs, root)
		p.vault = p.discover(root)
		_ = p.h.SetOption(optionAutoCommit, true)
		if url != "" {
			_ = p.h.SetOption(optionPushAfter, true)
		}
		if res.committed {
			p.auto.last = p.now()
		}
		switch {
		case res.pushErr != nil:
			p.h.Toast(plugin.ToastWarn, "Vault backup is set up and auto-commit is on, but the first push failed: "+lastLine(gitstate.Output(res.pushErr)))
		case url != "":
			p.h.Toast(plugin.ToastSuccess, "Vault backup is set up: committed, pushed to "+backupRemote+", auto-commit is on.")
		default:
			p.h.Toast(plugin.ToastSuccess, "Vault backup is set up: committed, auto-commit is on.")
		}
	})
}

func initBackup(ctx context.Context, client gitstate.Git, root, url string) (backupResult, error) {
	var res backupResult
	repo, err := client.Init(ctx, root)
	if err != nil {
		return res, err
	}
	if err := repo.StageAll(ctx); err != nil {
		return res, err
	}
	s, err := repo.Status(ctx)
	if err != nil {
		return res, err
	}
	if len(s.Staged()) > 0 {
		if _, err := repo.Commit(ctx, gitstate.CommitOptions{Message: backupMessage}); err != nil {
			return res, err
		}
		res.committed = true
	}
	if url == "" {
		return res, nil
	}
	if err := repo.AddRemote(ctx, backupRemote, url); err != nil {
		return res, err
	}
	if res.committed {
		s, _ = repo.Status(ctx)
		res.pushErr = repo.Publish(ctx, backupRemote, s.Branch.Head)
	}
	return res, nil
}

func (p *Plugin) saveAll() {
	for _, d := range p.h.Documents() {
		if d.Modified() && !d.Untitled() && d.Path() != "" {
			_ = p.h.SaveDocument(d)
		}
	}
}
