package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const (
	studioBinary           = "./cmd/mdo"
	wideEnoughForThemeName = 150
	fileWaitLimit          = 5 * time.Second
	fileWaitStep           = 10 * time.Millisecond
)

func start(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Cmd = studioBinary
	return harness.Start(t, l)
}

func vaultWith(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := harness.SampleVault(t)
	harness.WriteTree(t, dir, files)
	return dir
}

var rigColor = harness.Color

var builtinTheme = harness.Theme

var find = harness.Find

var runFromPalette = harness.RunCommand

var clickMenu = harness.ClickMenu

func configFile(t testing.TB, tm *rig.Term) string {
	t.Helper()
	return harness.ReadFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))
}

func waitFile(tm *rig.Term, path, want string) {
	holds := func() bool {
		data, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(data), want)
	}
	deadline := time.NewTimer(fileWaitLimit)
	defer deadline.Stop()
	poll := time.NewTicker(fileWaitStep)
	defer poll.Stop()
	for !holds() {
		select {
		case <-poll.C:
		case <-deadline.C:
			tm.WaitForFunc("file "+filepath.Base(path)+" to contain "+want, func(*rig.Screen) bool { return holds() })
			return
		}
	}
}
