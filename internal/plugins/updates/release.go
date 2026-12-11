package updates

import (
	"regexp"
	"strings"

	"mdoffice/internal/ports"
)

const dayLayout = "20060102"

var releaseVersion = regexp.MustCompile(`-(\d{8})\.([0-9a-f]{7,40})$`)

func parseRelease(version string) (day, commit string, ok bool) {
	m := releaseVersion.FindStringSubmatch(strings.TrimSpace(version))
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func isRelease(version string) bool {
	_, _, ok := parseRelease(version)
	return ok
}

func newer(current string, latest ports.Release) bool {
	day, commit, ok := parseRelease(current)
	if !ok {
		return false
	}
	latestDay, latestCommit, versioned := parseRelease(latest.Version)
	if strings.HasPrefix(strings.ToLower(latest.Commit), commit) || versioned && latestCommit == commit {
		return false
	}
	built := latestDay
	if !latest.BuiltAt.IsZero() {
		built = latest.BuiltAt.UTC().Format(dayLayout)
	}
	if built == "" || latest.Commit == "" && !versioned {
		return false
	}
	return built >= day
}
