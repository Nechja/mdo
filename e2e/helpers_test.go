package e2e

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const autosaveOff = "[autosave]\nmode = \"off\"\n"

type launch struct {
	args     []string
	env      []string
	cols     int
	rows     int
	config   string
	home     string
	dir      string
	keyboard rig.Keyboard
	motion   bool
	empty    bool
	noConfig bool
	crash    bool
	cmd      string
	bin      string
}

var (
	copyTree    = harness.CopyTree
	sampleVault = harness.SampleVault
	writeFile   = harness.WriteFile
	readFile    = harness.ReadFile
	quit        = harness.Quit
)

func start(t testing.TB, l launch) *rig.Term {
	t.Helper()
	return harness.Start(t, harness.Launch{
		Args: l.args, Env: l.env, Cols: l.cols, Rows: l.rows, Config: l.config, Home: l.home, Dir: l.dir,
		Keyboard: l.keyboard, Motion: l.motion, Empty: l.empty, NoConfig: l.noConfig, Crash: l.crash, Cmd: l.cmd, Bin: l.bin,
	})
}
