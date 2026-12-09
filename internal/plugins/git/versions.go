package git

import (
	"context"
	"errors"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerVersions() {
	plugin.AddVersionSource(p.h, plugin.VersionSource{Owner: ID, Versions: p.gitVersions, Offer: p.backupOffer})
}

func (p *Plugin) backupOffer() (plugin.VersionOffer, bool) {
	if !p.canSetUpBackup() {
		return plugin.VersionOffer{}, false
	}
	return plugin.VersionOffer{
		Action: plugin.PickAction{Label: "Also keep copies off this computer", Detail: "Set Up Vault Backup…", Run: p.setUpBackup},
		Toast:  "To also keep copies off this computer, set up Vault Backup.",
		Label:  "Set Up Vault Backup",
	}, true
}

func (p *Plugin) gitVersions(d plugin.Document, done func([]plugin.EarlierVersion)) {
	ds, ok := p.docState(d)
	if !ok {
		done(nil)
		return
	}
	repo, rel := ds.repo.repo, ds.rel
	now := p.now()
	plugin.Async(p.h, func() ([]gitstate.Commit, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.Log(ctx, rel, historyLimit)
	}, func(commits []gitstate.Commit, err error) {
		if err != nil {
			done(nil)
			return
		}
		versions := make([]plugin.EarlierVersion, 0, len(commits))
		for _, c := range commits {
			note := gitstate.VersionNote(c.Subject)
			if note != c.Subject {
				note = strings.ToLower(note)
			}
			when := gitstate.VersionTime(now, c.When)
			hash := c.Hash
			versions = append(versions, plugin.EarlierVersion{At: c.When, When: when, Label: when + " · " + note, Load: func() ([]byte, error) {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				data, err := repo.Show(ctx, hash, rel)
				if err != nil {
					return nil, errors.New(lastLine(gitstate.Output(err)))
				}
				return data, nil
			}})
		}
		done(versions)
	})
}
