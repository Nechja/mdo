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
	switch {
	case p.canSetUpBackup():
		return plugin.VersionOffer{
			Action: plugin.PickAction{Label: "Also back up with git", Detail: "Set Up Backup…", Key: "ctrl+b", Run: p.setUpBackup},
			Toast:  "To also keep a backup in git, set up Backup.",
			Label:  "Set Up Backup",
		}, true
	case p.canCopyElsewhere():
		return plugin.VersionOffer{
			Action: plugin.PickAction{Label: "Also keep copies off this computer", Detail: "Copy Backup to Another Place…", Key: "ctrl+b", Run: p.copyElsewhere},
			Toast:  "To also keep copies off this computer, copy the backup to another place.",
			Label:  "Copy Backup",
		}, true
	}
	return plugin.VersionOffer{}, false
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
			note := gitstate.VersionNote(c)
			if note != c.Subject {
				note = strings.ToLower(note)
			}
			when := gitstate.VersionTime(now, c.When)
			hash := c.Hash
			label := when + " · " + note
			if !c.ByMDO() && c.Author != "" {
				label += " · " + c.Author
			}
			versions = append(versions, plugin.EarlierVersion{At: c.When, When: when, Label: label, Load: func() ([]byte, error) {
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
