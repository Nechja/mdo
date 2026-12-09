package git

import (
	"os"
	"path/filepath"
	"strings"
)

func runningGitIn(dirs []string) bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return true
	}
	for _, e := range entries {
		pid := e.Name()
		if pid == "" || pid[0] < '0' || pid[0] > '9' {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", pid, "comm"))
		if err != nil {
			continue
		}
		name := strings.TrimSpace(string(comm))
		if name != "git" && !strings.HasPrefix(name, "git-") {
			continue
		}
		cwd, err := os.Readlink(filepath.Join("/proc", pid, "cwd"))
		if err != nil {
			return true
		}
		for _, d := range dirs {
			if d != "" && (cwd == d || strings.HasPrefix(cwd, d+string(filepath.Separator))) {
				return true
			}
		}
	}
	return false
}
