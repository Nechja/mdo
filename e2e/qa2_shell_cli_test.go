package e2e

import (
	"bytes"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestQA2WithoutATerminalMdoExplainsAndExitsNonZero(t *testing.T) {
	t.Parallel()
	bin := rig.Build(t, "./cmd/mdo")
	home := t.TempDir()
	cmd := exec.Command(bin, "README.md")
	cmd.Dir = sampleVault(t)
	cmd.Env = []string{"HOME=" + home, "TERM=xterm-256color", "PATH=/usr/bin:/bin", "MDO_CLIPBOARD=memory"}
	cmd.Stdin = strings.NewReader("")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() == 0 {
		t.Fatalf("want a non-zero exit, got %v", err)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if len(lines) != 1 || !strings.Contains(lines[0], "needs an interactive terminal") || strings.Contains(lines[0], "bubbletea") {
		t.Fatalf("stderr = %q, want one plain line about the terminal", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want nothing", stdout.String())
	}
	expectNoFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))
	version := exec.Command(bin, "--version")
	version.Env = cmd.Env
	if out, err := version.Output(); err != nil || !strings.HasPrefix(string(out), "mdo ") {
		t.Fatalf("--version without a terminal printed %q, %v", out, err)
	}
}
