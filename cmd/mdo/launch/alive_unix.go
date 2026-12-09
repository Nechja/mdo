//go:build unix

package launch

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	if stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		if end := strings.LastIndexByte(string(stat), ')'); end >= 0 && end+2 < len(stat) && stat[end+2] == 'Z' {
			return false
		}
	}
	return sameExecutable(pid)
}
