package git_test

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func probePid(t *testing.T, marker string) string {
	t.Helper()
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		env, err := os.ReadFile(filepath.Join("/proc", e.Name(), "environ"))
		if err != nil || !strings.Contains(string(env), marker+"\x00") {
			continue
		}
		if comm, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "comm")); strings.TrimSpace(string(comm)) == "mdo" {
			return e.Name()
		}
	}
	return ""
}

func inotifyWatches(pid string, ino uint64) bool {
	fds, _ := os.ReadDir(filepath.Join("/proc", pid, "fd"))
	want := "ino:" + strconv.FormatUint(ino, 16) + " "
	for _, fd := range fds {
		if link, _ := os.Readlink(filepath.Join("/proc", pid, "fd", fd.Name())); link != "anon_inode:inotify" {
			continue
		}
		f, err := os.Open(filepath.Join("/proc", pid, "fdinfo", fd.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "inotify ") && strings.Contains(sc.Text(), want) {
				_ = f.Close()
				return true
			}
		}
		_ = f.Close()
	}
	return false
}

func TestClosingTheLastFileOfARepoReleasesItsWatcher(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("inspects /proc")
	}
	s := newSandbox(t)
	s.write(filepath.Join("sub", "n.md"), "note\n")
	s.write("plain.md", "plain\n")
	sub := filepath.Join(s.dir, "sub")
	s.gitIn(sub, "init", "-q")
	s.gitIn(sub, "add", "-A")
	s.gitIn(sub, "commit", "-qm", "init")
	info, err := os.Stat(filepath.Join(sub, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	ino := info.Sys().(*syscall.Stat_t).Ino
	marker := "MDO_GIT_LEAK_PROBE=" + strconv.FormatInt(int64(os.Getpid()), 10) + t.Name()
	tm := s.start(harness.Launch{Args: []string{".", "plain.md", filepath.Join("sub", "n.md")}, Env: []string{marker}})
	waitStatus(tm, "main")
	pid := ""
	tm.WaitForFunc("the repo watcher", func(*rig.Screen) bool {
		if pid == "" {
			pid = probePid(t, marker)
		}
		return pid != "" && inotifyWatches(pid, ino)
	})
	tm.Press("ctrl+w")
	tm.WaitForFunc("the watcher to be released", func(*rig.Screen) bool { return !inotifyWatches(pid, ino) })
	tm.Press("ctrl+p")
	tm.Type("n.md")
	tm.Press("enter")
	waitStatus(tm, "main")
	tm.WaitForFunc("a fresh watcher", func(*rig.Screen) bool { return inotifyWatches(pid, ino) })
}

func TestDisablingThePluginReleasesEveryRepoWatcher(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" {
		t.Skip("inspects /proc")
	}
	s := newRepo(t, map[string]string{"a.md": "a\n"})
	info, err := os.Stat(filepath.Join(s.dir, ".git"))
	if err != nil {
		t.Fatal(err)
	}
	ino := info.Sys().(*syscall.Stat_t).Ino
	marker := "MDO_GIT_LEAK_PROBE=" + strconv.FormatInt(int64(os.Getpid()), 10) + t.Name()
	tm := s.open("a.md", harness.Launch{Env: []string{marker, "MDO_DEBUG_PANIC_PLUGIN=git"}})
	waitStatus(tm, "main")
	pid := ""
	tm.WaitForFunc("the repo watcher", func(*rig.Screen) bool {
		if pid == "" {
			pid = probePid(t, marker)
		}
		return pid != "" && inotifyWatches(pid, ino)
	})
	tm.Press("ctrl+f12")
	tm.Type("x")
	tm.WaitFor("Plugin Git crashed")
	tm.WaitForFunc("the watcher to be released on disable", func(*rig.Screen) bool { return !inotifyWatches(pid, ino) })
}
