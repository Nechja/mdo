package gitstate

import (
	"strings"
	"testing"
	"time"
)

func TestUJBackupMessagesDoNotSayVault(t *testing.T) {
	now := time.Date(2026, 12, 8, 14, 3, 0, 0, time.UTC)
	if got := AutoCommitMessage(now, []Entry{{Path: "b.md"}}); got != "backup: 2026-12-08 14:03 (b.md)" {
		t.Fatal(got)
	}
	if strings.Contains(strings.ToLower(BackupStart), "vault") {
		t.Fatal(BackupStart)
	}
}

func TestUJBackupCommitsAreRecognisedOldAndNew(t *testing.T) {
	mdo := func(subject string) Commit { return Commit{Author: BackupName, Email: BackupEmail, Subject: subject} }
	ada := func(subject string) Commit { return Commit{Author: "Ada", Subject: subject} }
	for _, c := range []Commit{mdo("backup: 2026-12-09 10:00 (a.md)"), mdo(BackupStart), mdo("anything")} {
		if !c.MadeByBackup(false) {
			t.Errorf("%+v not recognised as a backup commit", c)
		}
	}
	for _, c := range []Commit{ada("vault backup: 2026-12-09 10:00 (a.md)"), ada("Start vault backup"), ada("backup: 2026-12-09 10:00 (a.md)")} {
		if c.MadeByBackup(false) || !c.MadeByBackup(true) {
			t.Errorf("%+v: legacy subjects count only when migrating", c)
		}
	}
	for _, c := range []Commit{ada("backup: nightly db dump script"), ada("Fix intro")} {
		if c.MadeByBackup(true) {
			t.Errorf("%+v taken for a backup commit", c)
		}
	}
	if VersionNote(mdo("backup: 2026-12-09 10:00 (a.md)")) != "Backed up" || VersionNote(ada("backup: db script")) != "backup: db script" {
		t.Error("VersionNote")
	}
	if VersionNote(mdo(BackupStart)) != "Backup started" || VersionNote(ada("Start vault backup")) != "Backup started" {
		t.Error("VersionNote start")
	}
}
