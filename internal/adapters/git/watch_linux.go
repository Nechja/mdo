//go:build linux

package git

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

type Watcher struct {
	fd     int
	stop   [2]int
	events chan struct{}
	once   sync.Once
}

const (
	watchMask    = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MODIFY | unix.IN_MOVED_FROM | unix.IN_MOVED_TO | unix.IN_CLOSE_WRITE | unix.IN_ATTRIB
	maxWatchDirs = 512
)

func Watch(gitPaths []string, worktree string) (*Watcher, error) {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, err
	}
	w := &Watcher{fd: fd, events: make(chan struct{}, 1)}
	if err := unix.Pipe2(w.stop[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	for _, p := range gitPaths {
		_, _ = unix.InotifyAddWatch(fd, p, watchMask)
	}
	if worktree != "" {
		w.addTree(worktree)
	}
	go w.loop()
	return w, nil
}

func (w *Watcher) addTree(root string) {
	count := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		name := d.Name()
		if p != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || name == "target") {
			return filepath.SkipDir
		}
		if count >= maxWatchDirs {
			return filepath.SkipAll
		}
		count++
		_, _ = unix.InotifyAddWatch(w.fd, p, watchMask&^unix.IN_ATTRIB)
		return nil
	})
}

func (w *Watcher) loop() {
	defer func() {
		_ = unix.Close(w.fd)
		_ = unix.Close(w.stop[0])
		close(w.events)
	}()
	buf := make([]byte, 64<<10)
	fds := []unix.PollFd{{Fd: int32(w.fd), Events: unix.POLLIN}, {Fd: int32(w.stop[0]), Events: unix.POLLIN}}
	for {
		if _, err := unix.Poll(fds, -1); err != nil && err != unix.EINTR {
			return
		}
		if fds[1].Revents != 0 {
			return
		}
		n, err := unix.Read(w.fd, buf)
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil {
			return
		}
		if n <= 0 || !w.relevant(buf[:n]) {
			continue
		}
		select {
		case w.events <- struct{}{}:
		default:
		}
	}
}

func (w *Watcher) relevant(buf []byte) bool {
	for off := 0; off+unix.SizeofInotifyEvent <= len(buf); {
		ev := (*unix.InotifyEvent)(unsafe.Pointer(&buf[off]))
		nameLen := int(ev.Len)
		if nameLen < 0 || off+unix.SizeofInotifyEvent+nameLen > len(buf) {
			return true
		}
		name := strings.TrimRight(string(buf[off+unix.SizeofInotifyEvent:off+unix.SizeofInotifyEvent+nameLen]), "\x00")
		off += unix.SizeofInotifyEvent + nameLen
		if ev.Mask&unix.IN_Q_OVERFLOW != 0 || !ignoredName(name) {
			return true
		}
	}
	return false
}

func ignoredName(name string) bool {
	return strings.HasSuffix(name, ".lock") || strings.HasPrefix(name, ".#") || strings.HasSuffix(name, "~") || strings.HasSuffix(name, ".swp") || name == "FETCH_HEAD" || strings.HasPrefix(name, "tmp_")
}

func (w *Watcher) Events() <-chan struct{} { return w.events }

func (w *Watcher) Close() {
	w.once.Do(func() { _ = unix.Close(w.stop[1]) })
}
