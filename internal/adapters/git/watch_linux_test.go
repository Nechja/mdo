//go:build linux

package git

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/unix"
)

func TestWatcherRelevantRejectsTruncatedInotifyEvent(t *testing.T) {
	w := &Watcher{}
	buf := make([]byte, unix.SizeofInotifyEvent)
	// Set ev.Len to a value larger than remaining buffer bytes.
	binary.NativeEndian.PutUint32(buf[12:16], 1024)
	if !w.relevant(buf) {
		t.Fatal("expected truncated event to be treated conservatively as relevant without panicking")
	}
}
