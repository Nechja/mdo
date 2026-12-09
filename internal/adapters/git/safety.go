package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

var readGuards = []string{"-c", "core.untrackedCache=false", "-c", "core.hooksPath=" + os.DevNull}

const commandKeys = `^(filter|diff)\..*\.(clean|smudge|process|textconv|command)$`

type override struct{ key, value string }

type guardCache struct {
	mu    sync.Mutex
	stamp string
	args  []override
}

var errOldGit = errors.New("this git is too old to read the repository safely (2.31 or newer is needed)")

const minEnvConfig = 2*1000 + 31

func (c *Client) envConfig(ctx context.Context) error {
	c.verMu.Lock()
	defer c.verMu.Unlock()
	if !c.verKnown {
		out, err := c.run(ctx, call{args: []string{"version"}, readOnly: true})
		if err != nil {
			return err
		}
		c.verKnown, c.envOK = true, versionAtLeast(string(out), minEnvConfig)
	}
	if !c.envOK {
		return errOldGit
	}
	return nil
}

func versionAtLeast(out string, want int) bool {
	fields := strings.Fields(out)
	if len(fields) < 3 {
		return false
	}
	parts := strings.SplitN(fields[2], ".", 3)
	if len(parts) < 2 {
		return false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return err1 == nil && err2 == nil && major*1000+minor >= want
}

func (r *Repo) configStamp() string {
	var b strings.Builder
	for _, p := range []string{filepath.Join(r.CommonDir, "config"), filepath.Join(r.GitDir, "config.worktree"), filepath.Join(r.CommonDir, "config.worktree")} {
		if info, err := os.Stat(p); err == nil {
			b.WriteString(strconv.FormatInt(info.ModTime().UnixNano(), 10))
			b.WriteByte('/')
			b.WriteString(strconv.FormatInt(info.Size(), 10))
		}
		b.WriteByte('|')
	}
	return b.String()
}

func (r *Repo) guards(ctx context.Context) ([]override, error) {
	if r.guard == nil {
		return nil, nil
	}
	stamp := r.configStamp()
	r.guard.mu.Lock()
	defer r.guard.mu.Unlock()
	if r.guard.args != nil && r.guard.stamp == stamp {
		return r.guard.args, nil
	}
	if err := r.c.envConfig(ctx); err != nil {
		return nil, err
	}
	args, err := r.repoCommands(ctx)
	if err != nil {
		return nil, err
	}
	r.guard.stamp, r.guard.args = stamp, args
	return args, nil
}

func (r *Repo) repoCommands(ctx context.Context) ([]override, error) {
	out, err := r.c.run(ctx, call{dir: r.Root, readOnly: true, args: []string{"config", "--show-scope", "--name-only", "-z", "--get-regexp", commandKeys}})
	if err != nil && exitCode(err) != 1 {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	args := []override{}
	for i := 0; i < len(fields); i++ {
		if i+1 >= len(fields) {
			break
		}
		scope, name := fields[i], fields[i+1]
		i++
		if scope != "local" && scope != "worktree" {
			continue
		}
		if name == "" {
			continue
		}
		args = append(args, override{name, ""})
		if strings.HasPrefix(name, "filter.") {
			args = append(args, override{name[:strings.LastIndexByte(name, '.')] + ".required", "false"})
		}
	}
	return args, nil
}

var ErrRepoRemoteCommands = errors.New("this repository's own config sets commands for remote access")

const remoteCommandKeys = `^(core\.(sshcommand|gitproxy|askpass)|credential\..*|remote\..*\.(uploadpack|receivepack|proxy)|url\..*|protocol\..*|http\..*|ssh\..*|gpg\..*)$`

func (r *Repo) refuseRemoteCommands(ctx context.Context) error {
	out, err := r.c.run(ctx, call{dir: r.Root, readOnly: true, args: []string{"config", "--show-scope", "--name-only", "-z", "--get-regexp", remoteCommandKeys}})
	if err != nil && exitCode(err) != 1 {
		return err
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		if fields[i] == "local" || fields[i] == "worktree" {
			return ErrRepoRemoteCommands
		}
	}
	return nil
}

func exitCode(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return -1
}
