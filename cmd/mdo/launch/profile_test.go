package launch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStartProfileWritesCPUHeapAllocsAndGoroutineProfiles(t *testing.T) {
	dir := t.TempDir()
	stop := startProfile(dir)
	stop()

	for _, name := range []string{"cpu.pprof", "heap.pprof", "allocs.pprof", "goroutine.pprof"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("missing profile %s: %v", name, err)
		}
		if info.Size() == 0 {
			t.Fatalf("profile %s is empty", name)
		}
	}
}
