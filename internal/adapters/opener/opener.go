package opener

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

const Env = "MDO_OPENER"

const patience = 3 * time.Second

var ErrInvalidTarget = errors.New("refusing to open an empty or flag-like target")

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
	if target == "" || strings.HasPrefix(target, "-") {
		return ErrInvalidTarget
	}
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
