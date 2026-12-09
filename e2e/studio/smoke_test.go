package studio

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestStudioBinaryStarts(t *testing.T) {
	t.Parallel()
	tm := start(t, harness.Launch{Args: []string{"README.md"}})
	tm.WaitFor("README.md")
	harness.Quit(t, tm)
}
