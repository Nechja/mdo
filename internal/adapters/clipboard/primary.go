package clipboard

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

const primaryTimeout = 300 * time.Millisecond

var errNoPrimary = errors.New("no primary selection available")

func (c *Clipboard) ReadPrimary() (string, error) {
	if c.backend == nil {
		return "", errNoPrimary
	}
	for _, command := range primaryCommands() {
		if _, err := exec.LookPath(command[0]); err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), primaryTimeout)
		out, err := exec.CommandContext(ctx, command[0], command[1:]...).Output()
		cancel()
		if err == nil {
			return string(out), nil
		}
	}
	return "", errNoPrimary
}

func primaryCommands() [][]string {
	var commands [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		commands = append(commands, []string{"wl-paste", "--primary", "--no-newline"})
	}
	if os.Getenv("DISPLAY") != "" {
		commands = append(commands, []string{"xclip", "-o", "-selection", "primary"}, []string{"xsel", "-o", "-p"})
	}
	return commands
}
