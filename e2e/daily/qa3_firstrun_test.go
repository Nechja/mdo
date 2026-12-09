package daily_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestQA3OpeningANoteDeepInAVaultFromTheShellOpensTheWholeVault(t *testing.T) {
	t.Parallel()
	dir := realVault(t)
	tm := start(t, harness.Launch{Dir: filepath.Join(dir, "garden"), Args: []string{"garden note 130.md"}})
	tm.WaitFor("# Garden note 130")
	waitStatus(tm, "garden/garden note 130.md")
	waitStatus(tm, "3 backlinks")
	tm.WaitFor("▸ kubernetes")
	tm.Press("alt+b")
	tm.WaitFor("ideas note 129")
	harness.Quit(t, tm)
}

func TestQA3WindowsNoteKeepsCRLFAndTheHugeLogStaysUsable(t *testing.T) {
	t.Parallel()
	dir := realVault(t)
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"windows.md", "logs/server log.md"}})
	tm.WaitFor("INFO request")
	tm.Press("ctrl+end")
	waitStatus(tm, "Col 1")
	tm.Type("2025-12-01 end of log")
	tm.WaitFor("end of log")
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(dir, "logs", "server log.md"), func(got string) bool {
		return strings.HasSuffix(strings.TrimRight(got, "\n"), "\n2025-12-01 end of log")
	})
	tm.Press("alt+1")
	tm.WaitFor("# From Windows")
	waitStatus(tm, "CRLF")
	tm.Press("ctrl+end")
	tm.Type("Line three")
	tm.WaitFor("Line three")
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(dir, "windows.md"), func(got string) bool {
		return got == "# From Windows\r\n\r\nLine one\r\nLine two\r\nLine three\r\n"
	})
	harness.Quit(t, tm)
}
