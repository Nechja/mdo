package rig

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func (tm *Term) failf(format string, args ...any) {
	tm.t.Helper()
	tm.t.Fatalf("rig: %s\n%s", fmt.Sprintf(format, args...), tm.failureContext())

	runtime.Goexit()
}

func (tm *Term) failureContext() string {
	s := tm.s
	scr := tm.Screen()
	var b strings.Builder
	s.mu.Lock()
	if s.exited {
		s.exitSeen = true
		fmt.Fprintf(&b, "the program has exited with %s\n", describeExit(s.exitCode))
	}
	if trace := crashTrace(s.transcript); trace != "" && !s.opts.AllowCrash {
		s.crashSeen = true
		fmt.Fprintf(&b, "the program crashed:\n%s\n", trace)
	}
	s.mu.Unlock()
	b.WriteString(scr.Dump())
	return b.String()
}

func (tm *Term) timeout(override []time.Duration) time.Duration {
	if len(override) > 0 && override[0] > 0 {
		return override[0]
	}
	return tm.s.timeout
}

const unframedFrameGap = 25 * time.Millisecond

func (tm *Term) wait(timeout time.Duration, pred func(*Screen) bool) (scr *Screen, ok bool, why string) {
	s := tm.s
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		s.mu.Lock()
		scr = s.snapshotLocked()
		changed := s.changed
		done := s.outputDone && s.exited

		midFrame := s.modes[ansi.ModeSynchronizedOutput.Mode()] && !done
		settling := time.Duration(0)
		if !s.framed && !done && !s.lastOutput.IsZero() {
			settling = unframedFrameGap - time.Since(s.lastOutput)
		}
		s.mu.Unlock()

		satisfied := pred(scr)
		if satisfied && !midFrame && settling <= 0 {
			return scr, true, ""
		}
		if done {
			return scr, false, "the program exited"
		}
		gap := time.NewTimer(max(settling, 0))
		settled := gap.C
		if !satisfied || midFrame {
			settled = nil
		}
		select {
		case <-changed:
		case <-settled:
		case <-timer.C:
			gap.Stop()
			if satisfied {
				return scr, true, ""
			}
			return scr, false, fmt.Sprintf("timed out after %v", timeout)
		}
		gap.Stop()
	}
}

func (tm *Term) WaitForFunc(desc string, pred func(*Screen) bool, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	scr, ok, why := tm.wait(tm.timeout(timeout), pred)
	if !ok {
		tm.failf("%s waiting for %s", why, desc)
	}
	return scr
}

func (tm *Term) WaitFor(text string, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	return tm.WaitForFunc(fmt.Sprintf("text %q", text), func(s *Screen) bool { return s.Contains(text) }, timeout...)
}

func (tm *Term) WaitGone(text string, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	return tm.WaitForFunc(fmt.Sprintf("text %q to disappear", text), func(s *Screen) bool { return !s.Contains(text) }, timeout...)
}

func (tm *Term) WaitCursor(x, y int, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	return tm.WaitForFunc(fmt.Sprintf("the cursor at (%d,%d)", x, y), func(s *Screen) bool {
		return s.Cursor == Pos{X: x, Y: y}
	}, timeout...)
}

func (tm *Term) WaitStable(quiet time.Duration, timeout ...time.Duration) *Screen {
	tm.t.Helper()
	s := tm.s
	limit := tm.timeout(timeout)
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	for {
		s.mu.Lock()
		last := s.lastOutput
		if last.IsZero() {
			last = s.started
		}
		if s.lastInput.After(last) {
			last = s.lastInput
		}
		changed := s.changed
		done := s.outputDone
		s.mu.Unlock()

		rest := quiet - time.Since(last)
		if rest <= 0 || done {
			return tm.Screen()
		}
		quietTimer := time.NewTimer(rest)
		select {
		case <-changed:
		case <-quietTimer.C:
		case <-deadline.C:
			quietTimer.Stop()
			tm.failf("timed out after %v waiting for the output to be quiet for %v", limit, quiet)
		}
		quietTimer.Stop()
	}
}

func (tm *Term) WaitExit(timeout ...time.Duration) int {
	tm.t.Helper()
	s := tm.s
	s.mu.Lock()
	s.exitWanted = true
	s.mu.Unlock()

	limit := tm.timeout(timeout)
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-s.exitedCh:
	case <-timer.C:
		tm.failf("timed out after %v waiting for the program to exit", limit)
	}

	select {
	case <-s.pumpDone:
	case <-time.After(time.Second):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitCode
}
