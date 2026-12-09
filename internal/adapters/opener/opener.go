package opener

import (
	"os/exec"
	"runtime"
	"time"
)

const Env = "MDO_OPENER"

const patience = 3 * time.Second

type Port struct{ program string }

func NewPort(getenv func(string) string) Port {
	program := getenv(Env)
	if program == "" {
		program = "xdg-open"
		if runtime.GOOS == "darwin" {
			program = "open"
		}
	}
	return Port{program: program}
}

func (p Port) Open(target string) error {
	cmd := exec.Command(p.program, target)
	if err := cmd.Start(); err != nil {
		return err
	}
	finished := make(chan error, 1)
	go func() { finished <- cmd.Wait() }()
	select {
	case err := <-finished:
		return err
	case <-time.After(patience):
		return nil
	}
}
