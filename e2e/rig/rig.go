package rig

import (
	"encoding/base64"
	"errors"
	"fmt"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

const (
	DefaultCols = 120
	DefaultRows = 36
)

type Keyboard int

const (
	KeyboardDefault Keyboard = iota

	KeyboardLegacy

	KeyboardKitty
)

type Options struct {
	Cmd string

	Args []string

	Dir string

	Env []string

	Home string

	Cols, Rows int

	Timeout time.Duration

	Keyboard Keyboard

	Foreground, Background Color

	Clipboard string

	AllowCrash bool
}

type Term struct {
	t testing.TB
	s *session
}

type session struct {
	opts    Options
	timeout time.Duration
	name    string
	home    string
	dir     string
	started time.Time

	cmd  *exec.Cmd
	ptmx *os.File

	mu         sync.Mutex
	em         *vt.Emulator
	changed    chan struct{}
	seq        uint64
	snap       *Screen
	snapSeq    uint64
	lastOutput time.Time
	lastInput  time.Time
	framed     bool
	modes      map[int]bool
	title      string
	clipboard  []ClipboardWrite
	graphics   []string
	clipText   string
	kitty      []int
	cols, rows int
	raw        bool
	outputDone bool
	exited     bool
	exitCode   int
	exitWanted bool
	killed     bool
	exitSeen   bool
	crashSeen  bool
	transcript []byte
	rec        recorder
	lastEsc    time.Time

	in *inputQueue
	wg sync.WaitGroup

	exitedCh chan struct{}
	pumpDone chan struct{}

	closeOnce sync.Once
	slot      *slot
}

func Start(t testing.TB, opts Options) *Term {
	t.Helper()
	if opts.Cmd == "" {
		t.Fatalf("rig.Start: Options.Cmd is empty")
	}
	if opts.Cols <= 0 {
		opts.Cols = DefaultCols
	}
	if opts.Rows <= 0 {
		opts.Rows = DefaultRows
	}
	if opts.Keyboard == KeyboardDefault {
		opts.Keyboard = defaultKeyboard(t)
	}

	s := &session{
		opts:     opts,
		timeout:  defaultTimeout(t, opts.Timeout),
		name:     t.Name(),
		cols:     opts.Cols,
		rows:     opts.Rows,
		modes:    map[int]bool{},
		changed:  make(chan struct{}),
		exitedCh: make(chan struct{}),
		pumpDone: make(chan struct{}),
		clipText: opts.Clipboard,
		in:       newInputQueue(),
	}
	s.rec.init(opts.Cols, opts.Rows)

	s.home = opts.Home
	if s.home == "" {
		s.home = filepath.Join(t.TempDir(), "home")
	}
	s.dir = opts.Dir
	if s.dir == "" {
		s.dir = filepath.Join(t.TempDir(), "work")
	}
	env, dirs := isolatedEnv(s.home)
	for _, d := range append(dirs, s.dir) {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("rig.Start: %v", err)
		}
	}
	if dir := os.Getenv(envCoverDir); dir != "" {
		abs, err := filepath.Abs(dir)
		if err == nil {
			err = os.MkdirAll(abs, 0o755)
		}
		if err != nil {
			t.Fatalf("rig.Start: %s: %v", envCoverDir, err)
		}
		env = append(env, "GOCOVERDIR="+abs)
	}
	env = append(env, opts.Env...)

	s.em = newEmulator(s)

	cmd := exec.Command(opts.Cmd, opts.Args...)
	cmd.Dir = s.dir
	cmd.Env = env
	s.slot = acquireSlot()
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(opts.Cols), Rows: uint16(opts.Rows)})
	if err != nil {
		s.slot.release()
		_ = s.em.Close()
		t.Fatalf("rig.Start: starting %s: %v", opts.Cmd, err)
	}
	s.cmd, s.ptmx = cmd, ptmx
	s.started = time.Now()

	s.wg.Add(4)
	go s.pump()
	go s.forwardReplies()
	go s.writeInput()
	go s.reap()

	tm := &Term{t: t, s: s}
	t.Cleanup(func() { tm.cleanup() })
	return tm
}

func (tm *Term) With(t testing.TB) *Term {
	return &Term{t: t, s: tm.s}
}

func (tm *Term) Uptime() time.Duration { return time.Since(tm.s.started) }

func (tm *Term) Home() string { return tm.s.home }

func (tm *Term) ConfigDir() string { return filepath.Join(tm.s.home, ".config", "mdo") }

func (tm *Term) Dir() string { return tm.s.dir }

func (tm *Term) Folder() string { return filepath.Base(tm.s.dir) }

func isolatedEnv(home string) (env, dirs []string) {
	config := filepath.Join(home, ".config")
	data := filepath.Join(home, ".local", "share")
	state := filepath.Join(home, ".local", "state")
	cache := filepath.Join(home, ".cache")
	mdo := filepath.Join(config, "mdo")
	env = []string{
		"PATH=" + os.Getenv("PATH"),
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"LANG=C.UTF-8",
		"LC_ALL=C.UTF-8",
		"HOME=" + home,
		"XDG_CONFIG_HOME=" + config,
		"XDG_DATA_HOME=" + data,
		"XDG_STATE_HOME=" + state,
		"XDG_CACHE_HOME=" + cache,
		"MDO_CONFIG_DIR=" + mdo,
	}
	if tmp := os.Getenv("TMPDIR"); tmp != "" {
		env = append(env, "TMPDIR="+tmp)
	}
	return env, []string{home, config, data, state, cache, mdo}
}

func newEmulator(s *session) *vt.Emulator {
	em := vt.NewEmulator(s.opts.Cols, s.opts.Rows)
	if !s.opts.Foreground.isZero() {
		em.SetDefaultForegroundColor(s.opts.Foreground.rgba())
	}
	if !s.opts.Background.isZero() {
		em.SetDefaultBackgroundColor(s.opts.Background.rgba())
	}
	em.SetCallbacks(vt.Callbacks{
		Title: func(title string) { s.title = title },
		EnableMode: func(m ansi.Mode) {
			s.modes[m.Mode()] = true
			if m.Mode() == ansi.ModeSynchronizedOutput.Mode() {
				s.framed = true
			}
		},
		DisableMode: func(m ansi.Mode) { s.modes[m.Mode()] = false },
	})

	_, _ = em.WriteString(ansi.ResetModeSynchronizedOutput + ansi.ResetModeUnicodeCore)

	em.RegisterApcHandler(func(data []byte) bool {
		control, _, _ := strings.Cut(string(data), ";")
		s.graphics = append(s.graphics, control)
		return true
	})
	em.RegisterDcsHandler('q', func(params ansi.Params, data []byte) bool {
		raster, _, _ := strings.Cut(string(data), "#")
		s.graphics = append(s.graphics, "sixel "+raster)
		return true
	})

	em.RegisterOscHandler(52, func(data []byte) bool {
		s.handleClipboard(data)
		return true
	})

	if s.opts.Keyboard == KeyboardKitty {
		s.kitty = []int{0}
		top := func() *int { return &s.kitty[len(s.kitty)-1] }
		em.RegisterCsiHandler(ansi.Command('?', 0, 'u'), func(ansi.Params) bool {
			s.in.push(fmt.Sprintf("\x1b[?%du", *top()))
			return true
		})
		em.RegisterCsiHandler(ansi.Command('>', 0, 'u'), func(p ansi.Params) bool {
			flags, _, _ := p.Param(0, 0)
			s.kitty = append(s.kitty, flags&kittySupported)
			return true
		})
		em.RegisterCsiHandler(ansi.Command('<', 0, 'u'), func(p ansi.Params) bool {
			n, _, _ := p.Param(0, 1)
			for ; n > 0 && len(s.kitty) > 1; n-- {
				s.kitty = s.kitty[:len(s.kitty)-1]
			}
			if n > 0 {

				*top() = 0
			}
			return true
		})
		em.RegisterCsiHandler(ansi.Command('=', 0, 'u'), func(p ansi.Params) bool {
			flags, _, _ := p.Param(0, 0)
			mode, _, _ := p.Param(1, 1)
			flags &= kittySupported
			switch mode {
			case 2:
				*top() |= flags
			case 3:
				*top() &^= flags
			default:
				*top() = flags
			}
			return true
		})
	}
	return em
}

const kittySupported = 1

type ClipboardWrite struct {
	Selection byte

	Text string
}

func (s *session) handleClipboard(data []byte) {
	parts := strings.SplitN(string(data), ";", 3)
	if len(parts) != 3 {
		return
	}
	sel := byte('c')
	if parts[1] != "" {
		sel = parts[1][0]
	}
	if parts[2] == "?" {
		enc := base64.StdEncoding.EncodeToString([]byte(s.clipText))
		s.in.push("\x1b]52;" + string(sel) + ";" + enc + "\x07")
		return
	}
	text, err := base64.StdEncoding.DecodeString(parts[2])
	if err != nil {
		return
	}
	s.clipboard = append(s.clipboard, ClipboardWrite{Selection: sel, Text: string(text)})
	if sel == 'c' {
		s.clipText = string(text)
	}
}

func (tm *Term) SetClipboard(text string) {
	tm.s.mu.Lock()
	tm.s.clipText = text
	tm.s.mu.Unlock()
}

func (s *session) pump() {
	defer s.wg.Done()
	defer close(s.pumpDone)
	buf := make([]byte, 32*1024)
	for {
		n, err := s.ptmx.Read(buf)
		if n > 0 {
			s.mu.Lock()

			_, _ = s.em.Write(buf[:n])
			s.transcript = append(s.transcript, buf[:n]...)
			s.rec.output(buf[:n])
			s.lastOutput = time.Now()
			if !s.raw {
				s.raw = s.isRaw()
			}
			s.seq++
			s.notifyLocked()
			s.mu.Unlock()
		}
		if err != nil {
			s.mu.Lock()
			s.outputDone = true
			s.notifyLocked()
			s.mu.Unlock()
			return
		}
	}
}

func (s *session) isRaw() bool {
	tio, err := unix.IoctlGetTermios(int(s.ptmx.Fd()), ioctlGetTermios)
	return err == nil && tio.Lflag&unix.ICANON == 0
}

func (s *session) notifyLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *session) forwardReplies() {
	defer s.wg.Done()
	buf := make([]byte, 4096)
	for {
		n, err := s.em.Read(buf)
		if n > 0 {
			s.in.push(string(buf[:n]))
		}
		if err != nil {
			return
		}
	}
}

func (s *session) writeInput() {
	defer s.wg.Done()
	for {
		data, ok := s.in.pop()
		if !ok {
			return
		}
		_, _ = s.ptmx.WriteString(data)
		s.mu.Lock()
		s.lastInput = time.Now()
		s.mu.Unlock()
	}
}

func (s *session) reap() {
	defer s.wg.Done()
	err := s.cmd.Wait()
	s.slot.release()
	code := 0
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		code = exitErr.ExitCode()
	case err != nil:
		code = -1
	}
	s.mu.Lock()
	s.exited = true
	s.exitCode = code
	s.seq++
	s.notifyLocked()
	s.mu.Unlock()
	close(s.exitedCh)
}

func (tm *Term) Close() {
	tm.s.close()
}

func (s *session) close() {
	s.closeOnce.Do(func() {

		pgid := s.cmd.Process.Pid
		select {
		case <-s.exitedCh:
		default:
			s.mu.Lock()
			s.killed = true
			s.mu.Unlock()
			if os.Getenv(envCoverDir) != "" {

				_ = syscall.Kill(-pgid, syscall.SIGTERM)
				select {
				case <-s.exitedCh:
				case <-time.After(3 * time.Second):
				}
			}
		}
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		<-s.exitedCh

		select {
		case <-s.pumpDone:
		case <-time.After(200 * time.Millisecond):
		}
		_ = s.ptmx.Close()
		<-s.pumpDone
		_ = s.em.Close()
		s.in.close()
		s.wg.Wait()
	})
}

var (
	crashStart = regexp.MustCompile(`panic: |fatal error: |Caught panic:|WARNING: DATA RACE`)
	crashStack = regexp.MustCompile(`(?m)^(goroutine \d+ \[[^\]]+\]:$|Goroutine \d+ \(running\))`)
)

func crashTrace(output []byte) string {
	text := strings.ReplaceAll(ansi.Strip(string(output)), "\r", "")
	loc := crashStart.FindStringIndex(text)
	if loc == nil || !crashStack.MatchString(text[loc[0]:]) {
		return ""
	}
	trace := strings.TrimRight(text[loc[0]:], "\n ")
	const limit = 16 * 1024
	if len(trace) > limit {
		trace = trace[:limit] + "\n... (truncated)"
	}
	return trace
}

func (tm *Term) Output() string {
	tm.s.mu.Lock()
	defer tm.s.mu.Unlock()
	return string(tm.s.transcript)
}

func (tm *Term) CrashTrace() string {
	tm.s.mu.Lock()
	defer tm.s.mu.Unlock()
	return crashTrace(tm.s.transcript)
}

func (tm *Term) cleanup() {
	t, s := tm.t, tm.s
	t.Helper()

	s.mu.Lock()
	exitedEarly := s.exited && !s.exitWanted && !s.killed && !s.exitSeen
	code := s.exitCode
	s.mu.Unlock()

	s.close()

	s.mu.Lock()
	trace := ""
	if !s.opts.AllowCrash && !s.crashSeen {
		trace = crashTrace(s.transcript)
		s.crashSeen = trace != ""
	}
	s.mu.Unlock()

	switch {
	case trace != "":
		t.Errorf("rig: the program crashed:\n%s", trace)
	case exitedEarly && !s.opts.AllowCrash:
		t.Errorf("rig: the program exited on its own with %s, which the test did not wait for (call WaitExit when an exit is expected)\n%s",
			describeExit(code), tm.Screen().Dump())
	}

	if t.Failed() || snapshotsEnabled() {
		tm.saveArtifacts(t.Failed())
	}
}

func describeExit(code int) string {
	if code < 0 {
		return "a signal"
	}
	return fmt.Sprintf("exit code %d", code)
}

type inputQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	items  []string
	closed bool
}

func newInputQueue() *inputQueue {
	q := &inputQueue{}
	q.cond = sync.NewCond(&q.mu)
	return q
}

func (q *inputQueue) push(data string) {
	if data == "" {
		return
	}
	q.mu.Lock()
	if !q.closed {
		q.items = append(q.items, data)
	}
	q.mu.Unlock()
	q.cond.Signal()
}

func (q *inputQueue) pop() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.items) == 0 && !q.closed {
		q.cond.Wait()
	}
	if len(q.items) == 0 {
		return "", false
	}
	data := q.items[0]
	q.items = q.items[1:]
	return data, true
}

func (q *inputQueue) close() {
	q.mu.Lock()
	q.closed = true
	q.items = nil
	q.mu.Unlock()
	q.cond.Broadcast()
}

type Color struct {
	R, G, B uint8

	Default bool
}

var DefaultColor = Color{Default: true}

func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b} }

func Hex(s string) Color {
	var r, g, b uint8
	h := strings.TrimPrefix(s, "#")
	if n, err := fmt.Sscanf(h, "%02x%02x%02x", &r, &g, &b); err != nil || n != 3 || len(h) != 6 {
		panic(fmt.Sprintf("rig.Hex(%q): want #rrggbb", s))
	}
	return RGB(r, g, b)
}

func (c Color) String() string {
	if c.Default {
		return "default"
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
}

func (c Color) Near(o Color, tolerance int) bool {
	if c.Default || o.Default {
		return c.Default == o.Default
	}
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(c.R, o.R) <= tolerance && d(c.G, o.G) <= tolerance && d(c.B, o.B) <= tolerance
}

func (c Color) isZero() bool { return c == Color{} }

func (c Color) rgba() color.Color {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: 0xff}
}

func fromColor(c color.Color) Color {
	if c == nil {
		return DefaultColor
	}
	r, g, b, _ := c.RGBA()
	return Color{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8)}
}
