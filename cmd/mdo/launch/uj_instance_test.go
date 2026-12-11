package launch

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestUJInstanceLockHoldsTheWholeRootAndNoTempFiles(t *testing.T) {
	state := t.TempDir()
	root := "/home/Zoë/Notizen mit Leerzeichen"
	lock := acquireInstance(state, root)
	defer lock.release()
	want := filepath.Join(instancesDir(state), strconv.Itoa(os.Getpid())+".lock")
	if lock.file != want {
		t.Fatalf("lock file = %q", lock.file)
	}
	if got, _ := os.ReadFile(want); string(got) != root+"\n" {
		t.Fatalf("lock = %q", got)
	}
	entries, _ := os.ReadDir(instancesDir(state))
	if len(entries) != 1 {
		t.Fatalf("instances folder holds %d entries", len(entries))
	}
}
