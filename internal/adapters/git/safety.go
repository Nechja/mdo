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

type guardCache struct {
	mu    sync.Mutex
	stamp string
	args  []string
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

func (r *Repo) guards(ctx context.Context) ([]string, error) {
	if r.guard == nil {
		return nil, nil
	}
	stamp := r.configStamp()
	r.guard.mu.Lock()
	defer r.guard.mu.Unlock()
	if r.guard.args != nil && r.guard.stamp == stamp {
		return r.guard.args, nil
	}
	args, err := r.repoCommands(ctx)
	if err != nil {
		return nil, err
	}
	r.guard.stamp, r.guard.args = stamp, args
	return args, nil
}

func (r *Repo) repoCommands(ctx context.Context) ([]string, error) {
	out, err := r.c.run(ctx, call{dir: r.Root, readOnly: true, args: []string{"config", "--show-scope", "--name-only", "-z", "--get-regexp", commandKeys}})
	scoped := true
	if err != nil && exitCode(err) != 1 {
		out, err = r.c.run(ctx, call{dir: r.Root, readOnly: true, args: []string{"config", "--name-only", "-z", "--get-regexp", commandKeys}})
		scoped = false
	}
	if err != nil && exitCode(err) != 1 {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	args := []string{}
	for i := 0; i < len(fields); i++ {
		name := fields[i]
		if scoped {
			if i+1 >= len(fields) {
				break
			}
			scope := name
			name = fields[i+1]
			i++
			if scope != "local" && scope != "worktree" {
				continue
			}
		}
		if name == "" {
			continue
		}
		args = append(args, "-c", name+"=")
		if strings.HasPrefix(name, "filter.") {
			args = append(args, "-c", name[:strings.LastIndexByte(name, '.')]+".required=false")
		}
	}
	return args, nil
}

func exitCode(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return -1
}
