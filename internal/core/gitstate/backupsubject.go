package gitstate

import (
	"strings"
	"time"
)

func (c Commit) BackupSubject() bool {
	switch {
	case c.Subject == BackupStart || c.Subject == legacyStart || strings.HasPrefix(c.Subject, legacyHead):
		return true
	case strings.HasPrefix(c.Subject, backupHead):
		return stampedBackup(strings.TrimPrefix(c.Subject, backupHead))
	}
	return false
}

func stampedBackup(rest string) bool {
	const layout = "2006-01-02 15:04"
	if len(rest) < len(layout) {
		return false
	}
	if _, err := time.Parse(layout, rest[:len(layout)]); err != nil {
		return false
	}
	tail := rest[len(layout):]
	return tail == "" || strings.HasPrefix(tail, " (") && strings.HasSuffix(tail, ")")
}
