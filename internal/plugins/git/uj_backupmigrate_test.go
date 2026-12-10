package git

import (
	"testing"

	"mdoffice/internal/core/gitstate"
)

func TestUJBackupSubjectsUnderTheUsersNameStayMDOs(t *testing.T) {
	ada := func(subject string) gitstate.Commit { return gitstate.Commit{Author: "Ada", Subject: subject} }
	for name, c := range map[string]struct {
		commits []gitstate.Commit
		want    authorship
	}{
		"new backups":      {[]gitstate.Commit{ada("backup: 2026-12-08 14:03 (a.md)"), ada("backup: 2026-12-08 13:00 (3 files)"), ada("backup: 2026-12-08 12:00"), ada("Start backup")}, historyByMDO},
		"old backups":      {[]gitstate.Commit{ada("vault backup: 2026-01-02 03:04 (a.md)"), ada("Start vault backup")}, historyByMDO},
		"mixed authors":    {[]gitstate.Commit{{Author: backupName, Subject: "backup: 2026-12-09 10:00 (a.md)"}, ada("backup: 2026-12-08 14:03 (a.md)"), ada("Start backup")}, historyByMDO},
		"one human commit": {[]gitstate.Commit{ada("backup: 2026-12-08 14:03 (a.md)"), ada("Fix intro"), ada("Start backup")}, historyByPeople},
		"human root":       {[]gitstate.Commit{ada("backup: 2026-12-08 14:03 (a.md)"), ada("Initial commit")}, historyByPeople},
		"lookalike":        {[]gitstate.Commit{ada("backup: nightly db dump script"), ada("Start backup")}, historyByPeople},
		"start lookalike":  {[]gitstate.Commit{ada("backup: 2026-12-08 14:03 (a.md)"), ada("Start backup of prod")}, historyByPeople},
	} {
		if got := historyOf(c.commits); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
