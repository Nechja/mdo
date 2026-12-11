package plugin

import "mdoffice/internal/core/history"

type VersionKeeper interface {
	KeepVersion(path string, data []byte, reason history.Reason) error
}

type Kept int

const (
	VersionKept Kept = iota
	VersionNotKept
	ReplaceRefused
)

func KeepBeforeReplacing(h VersionKeeper, d Document, reason history.Reason) Kept {
	if h.KeepVersion(d.Path(), d.Buffer().Bytes(), reason) == nil {
		return VersionKept
	}
	if d.Modified() {
		return ReplaceRefused
	}
	return VersionNotKept
}

func NotUpdated(name string) string { return name + " not updated: version not saved." }

func VersionNotSaved(name string) string { return "Earlier version of " + name + " not saved." }
