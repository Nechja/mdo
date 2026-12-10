package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"mdoffice/internal/core/gitstate"
)

var ErrNoGit = gitstate.ErrNoGit

var ErrTooLarge = errors.New("git output too large")

type Error struct {
	Args   []string
	Stderr string
	Stdout string
	Code   int
	Kind   gitstate.FailureKind
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = strings.TrimSpace(e.Stdout)
	}
	if msg == "" {
		msg = "exit status " + strconv.Itoa(e.Code)
	}
	return "git " + strings.Join(e.Args, " ") + ": " + msg
}

func (e *Error) FailureKind() gitstate.FailureKind { return e.Kind }

func (e *Error) FailureOutput() string {
	return strings.TrimSpace(strings.TrimSpace(e.Stdout) + "\n" + strings.TrimSpace(e.Stderr))
}

func KindOf(err error) gitstate.FailureKind { return gitstate.KindOf(err) }

func Output(err error) string { return gitstate.Output(err) }

type Client struct {
	once     sync.Once
	bin      string
	look     func(string) (string, error)
	verMu    sync.Mutex
	verKnown bool
	envOK    bool
}

func New() *Client { return &Client{look: exec.LookPath} }

func (c *Client) Available() bool {
	c.once.Do(func() {
		if path, err := c.look("git"); err == nil {
			c.bin = path
		}
	})
	return c.bin != ""
}

var baseEnv = []string{
	"GIT_TERMINAL_PROMPT=0",
	"GIT_PAGER=cat",
	"PAGER=cat",
	"LC_ALL=C",
	"LANGUAGE=C",
	"GIT_EDITOR=true",
	"GIT_SEQUENCE_EDITOR=true",
	"GIT_MERGE_AUTOEDIT=no",
	"GCM_INTERACTIVE=never",
}

var baseArgs = []string{"-c", "color.ui=never", "-c", "core.quotepath=off", "-c", "advice.detachedHead=false", "-c", "core.fsmonitor=false"}

type call struct {
	dir      string
	args     []string
	stdin    []byte
	limit    int
	readOnly bool
	guarded  bool
	extra    []override
	env      []string
	retry    bool
}

const (
	defaultLimit = 64 << 20
	lockRetries  = 6
)

func (c *Client) run(ctx context.Context, k call) ([]byte, error) {
	if !c.Available() {
		return nil, ErrNoGit
	}
	attempts := 1
	if k.retry {
		attempts = lockRetries
	}
	var out []byte
	var err error
	for i := range attempts {
		out, err = c.once1(ctx, k)
		if err == nil || KindOf(err) != gitstate.FailIndexLocked || i == attempts-1 {
			return out, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(50*(i+1)) * time.Millisecond):
		}
	}
	return out, err
}

type capped struct {
	buf    bytes.Buffer
	limit  int
	over   bool
	cancel func()
}

func (w *capped) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > w.limit {
		if !w.over {
			w.over = true
			w.cancel()
		}
		return len(p), nil
	}
	return w.buf.Write(p)
}

func (c *Client) once1(parent context.Context, k call) ([]byte, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	args := append([]string(nil), baseArgs...)
	if k.readOnly {
		args = append([]string{"--no-optional-locks"}, args...)
	}
	if k.readOnly || k.guarded {
		args = append(args, readGuards...)
	}
	env := append(os.Environ(), baseEnv...)
	if len(k.extra) > 0 {
		env = append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(len(k.extra)))
		for i, o := range k.extra {
			n := strconv.Itoa(i)
			env = append(env, "GIT_CONFIG_KEY_"+n+"="+o.key, "GIT_CONFIG_VALUE_"+n+"="+o.value)
		}
	}
	env = append(env, k.env...)
	args = append(args, k.args...)
	cmd := exec.CommandContext(ctx, c.bin, args...)
	cmd.Dir = k.dir
	cmd.Env = env
	detach(cmd)
	if k.stdin != nil {
		cmd.Stdin = bytes.NewReader(k.stdin)
	}
	limit := k.limit
	if limit <= 0 {
		limit = defaultLimit
	}
	stdout := &capped{limit: limit, cancel: cancel}
	stderr := &capped{limit: 1 << 20, cancel: func() {}}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	if stdout.over {
		return stdout.buf.Bytes(), ErrTooLarge
	}
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		code := -1
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else {
			return nil, err
		}
		text := stderr.buf.String()
		return stdout.buf.Bytes(), &Error{Args: k.args, Stderr: text, Stdout: stdout.buf.String(), Code: code, Kind: gitstate.Classify(text + "\n" + stdout.buf.String())}
	}
	return stdout.buf.Bytes(), nil
}
