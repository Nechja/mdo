package gitstate

import (
	"strings"
	"time"
)

func VersionTime(now, then time.Time) string {
	then = then.In(now.Location())
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	days := int(day(now).Sub(day(then)).Hours()/24 + 0.5)
	clock := then.Format("15:04")
	switch {
	case days == 0:
		return "Today " + clock
	case days == 1:
		return "Yesterday " + clock
	case days > 1 && days < 7:
		return then.Format("Monday") + " " + clock
	case then.Year() == now.Year():
		return then.Format("2 Jan") + " " + clock
	}
	return then.Format("2 Jan 2006") + " " + clock
}

const (
	BackupName  = "MDO backup"
	BackupEmail = "mdo@localhost"
	BackupStart = "Start backup"
	backupHead  = "backup: "
	legacyHead  = "vault backup:"
	legacyStart = "Start vault backup"
)

func (c Commit) ByBackup() bool {
	return c.Author == BackupName || strings.HasPrefix(c.Subject, legacyHead) || c.Subject == legacyStart
}

func VersionNote(c Commit) string {
	switch {
	case c.Subject == legacyStart || c.Subject == BackupStart && c.ByBackup():
		return "Backup started"
	case strings.HasPrefix(c.Subject, legacyHead) || strings.HasPrefix(c.Subject, backupHead) && c.ByBackup():
		return "Backed up"
	}
	return c.Subject
}
