package vault

import (
	"strings"
	"testing"
)

func TestScanSkipsNotesTooLargeToOpen(t *testing.T) {
	saved := noteLimit
	noteLimit = 64
	defer func() { noteLimit = saved }()
	v, _ := build(t, map[string]string{"small.md": "# Small\n", "huge.md": "# Huge\n" + strings.Repeat("x", 100)})
	if v.Len() != 1 || v.Notes()[0].Path != "small.md" {
		t.Fatalf("indexed %d notes: %+v", v.Len(), v.Notes())
	}
}
