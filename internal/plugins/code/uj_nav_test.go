package code

import (
	"context"
	"errors"
	"testing"
)

func TestUJServerProblemsReadPlainly(t *testing.T) {
	for raw, want := range map[string]string{
		"language server error 0: no identifier found":                           "no name under the cursor",
		`language server error 0: references to builtin "len" are not supported`: "len is built into the language, so it has no references here",
		"language server error -32601: unknown":                                  "unknown",
	} {
		if got := serverProblem(errors.New(raw)); got != want {
			t.Errorf("serverProblem(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := serverProblem(context.DeadlineExceeded); got != "it took too long to answer" {
		t.Errorf("timeout reads %q", got)
	}
}
