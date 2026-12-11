package launch

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type instance struct {
	pid  int
	root string
}

type instanceLock struct {
	file   string
	others []instance
}

func instancesDir(stateDir string) string { return filepath.Join(stateDir, "instances") }

func acquireInstance(stateDir, root string) *instanceLock {
	lock := &instanceLock{}
	if stateDir == "" {
		return lock
	}
	dir := instancesDir(stateDir)
	if os.MkdirAll(dir, 0o700) != nil {
		return lock
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		pid, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".lock"))
		if err != nil || !strings.HasSuffix(e.Name(), ".lock") || pid == os.Getpid() {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if !processAlive(pid) {
			os.Remove(path)
			continue
		}
		data, _ := os.ReadFile(path)
		lock.others = append(lock.others, instance{pid: pid, root: strings.TrimSpace(string(data))})
	}
	file := filepath.Join(dir, strconv.Itoa(os.Getpid())+".lock")
	if writeWhole(file, []byte(root+"\n")) == nil {
		lock.file = file
	}
	return lock
}

func writeWhole(file string, data []byte) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(file), filepath.Base(file)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

func (l *instanceLock) release() {
	if l.file != "" {
		os.Remove(l.file)
	}
}

func (l *instanceLock) sameVault(root string) []int {
	var pids []int
	for _, other := range l.others {
		if other.root == root {
			pids = append(pids, other.pid)
		}
	}
	return pids
}

func sessionKeyFor(root string, sharing int) string {
	if sharing == 0 {
		return ""
	}
	return root + "#" + strconv.Itoa(sharing+1)
}

func sharedVaultWarning(pids []int) string {
	if len(pids) == 0 {
		return ""
	}
	return "MDO is already open on this vault (process " + strconv.Itoa(pids[0]) + "). This window keeps its own tabs and recovery copies; edits to the same file in both windows will conflict."
}
