package opener

import (
	"errors"
	"testing"
)

func TestOpenRejectsEmptyAndFlagTargets(t *testing.T) {
	p := Port{program: "nonexistent-opener-binary"}
	for _, bad := range []string{"", "-", "--help", "-o=/tmp/evil"} {
		if err := p.Open(bad); !errors.Is(err, ErrInvalidTarget) {
			t.Fatalf("Open(%q) = %v, want ErrInvalidTarget", bad, err)
		}
	}
}
