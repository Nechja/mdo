package rig

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

const (
	slotPatience = 45 * time.Second
	slotRetry    = 10 * time.Millisecond
)

type slot struct{ file *os.File }

func (s *slot) release() {
	if s == nil || s.file == nil {
		return
	}
	_ = syscall.Flock(int(s.file.Fd()), syscall.LOCK_UN)
	_ = s.file.Close()
	s.file = nil
}

func slotCount() int { return max(2, runtime.NumCPU()) }

func acquireSlot() *slot {
	dir := filepath.Join(os.TempDir(), "mdo-e2e-slots-"+strconv.Itoa(os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil
	}
	deadline := time.Now().Add(slotPatience)
	for {
		for i := range slotCount() {
			f, err := os.OpenFile(filepath.Join(dir, strconv.Itoa(i)), os.O_CREATE|os.O_RDWR, 0o600)
			if err != nil {
				return nil
			}
			if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
				return &slot{file: f}
			}
			_ = f.Close()
		}
		if time.Now().After(deadline) {
			return nil
		}
		time.Sleep(slotRetry)
	}
}
