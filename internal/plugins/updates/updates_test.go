package updates

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	releaseBuild = "0.1.0-20261201.abc1234"
	newerVersion = "0.1.0-20261210.def5678"
)

var newerRelease = ports.Release{Version: newerVersion, Commit: "def5678bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", BuiltAt: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)}

type fakeUpdates struct {
	release    ports.Release
	err        error
	plan       ports.UpdatePlan
	installErr error
	latest     int
	installs   int
}

func (f *fakeUpdates) Latest(context.Context) (ports.Release, error) {
	f.latest++
	return f.release, f.err
}

func (f *fakeUpdates) Plan() ports.UpdatePlan { return f.plan }

func (f *fakeUpdates) Install(context.Context) error {
	f.installs++
	return f.installErr
}

type timer struct {
	wait time.Duration
	fn   func()
	off  bool
}

type job struct {
	work func() any
	done func(any)
}

type fakeHost struct {
	plugin.Host
	version     string
	updates     *fakeUpdates
	memory      map[string]any
	options     map[string]any
	setOption   []string
	confirms    []plugin.ConfirmOptions
	toasts      []string
	copied      string
	timers      []*timer
	jobs        []job
	segment     plugin.StatusSegment
	commands    []plugin.Command
	menu        []string
	settings    []func(settings.Settings)
	deactivates []func()
}

func newHost(version string) *fakeHost {
	return &fakeHost{version: version, updates: &fakeUpdates{}, memory: map[string]any{}, options: map[string]any{}}
}

func (h *fakeHost) Version() string        { return h.version }
func (h *fakeHost) Updates() ports.Updates { return h.updates }
func (h *fakeHost) AddDeactivateHook(fn func()) {
	h.deactivates = append(h.deactivates, fn)
}
func (h *fakeHost) Memory() plugin.Options {
	return plugin.NewOptions(func(k string) (any, bool) { v, ok := h.memory[k]; return v, ok })
}
func (h *fakeHost) Remember(key string, value any) { h.memory[key] = value }
func (h *fakeHost) Options() plugin.Options {
	return plugin.NewOptions(func(k string) (any, bool) { v, ok := h.options[k]; return v, ok })
}
func (h *fakeHost) SetOption(key string, value any) error {
	h.setOption = append(h.setOption, key)
	h.options[key] = value
	for _, l := range h.settings {
		l(settings.Default())
	}
	return nil
}
func (h *fakeHost) DeclareOptions(...plugin.OptionSpec)           {}
func (h *fakeHost) AddCommand(c plugin.Command)                   { h.commands = append(h.commands, c) }
func (h *fakeHost) AddStatusSegment(s plugin.StatusSegment)       { h.segment = s }
func (h *fakeHost) AddSettingsListener(l func(settings.Settings)) { h.settings = append(h.settings, l) }
func (h *fakeHost) AddMenuItems(menu string, _ int, items ...plugin.MenuItem) {
	for _, item := range items {
		h.menu = append(h.menu, menu+" "+item.Command)
	}
}
func (h *fakeHost) Confirm(o plugin.ConfirmOptions)        { h.confirms = append(h.confirms, o) }
func (h *fakeHost) Busy(string) func()                     { return func() {} }
func (h *fakeHost) CopyText(text string)                   { h.copied = text }
func (h *fakeHost) Toast(_ plugin.ToastLevel, text string) { h.toasts = append(h.toasts, text) }
func (h *fakeHost) Go(work func() any, done func(any))     { h.jobs = append(h.jobs, job{work, done}) }
func (h *fakeHost) After(d time.Duration, fn func()) (cancel func()) {
	t := &timer{wait: d, fn: fn}
	h.timers = append(h.timers, t)
	return func() { t.off = true }
}

func (h *fakeHost) runJobs() {
	for len(h.jobs) > 0 {
		j := h.jobs[0]
		h.jobs = h.jobs[1:]
		j.done(j.work())
	}
}

func (h *fakeHost) pending() []*timer {
	var out []*timer
	for _, t := range h.timers {
		if !t.off {
			out = append(out, t)
		}
	}
	return out
}

func (h *fakeHost) fire(t *testing.T) time.Duration {
	t.Helper()
	pending := h.pending()
	if len(pending) != 1 {
		t.Fatalf("%d timers pending, want 1", len(pending))
	}
	pending[0].off = true
	pending[0].fn()
	return pending[0].wait
}

func (h *fakeHost) lastConfirm(t *testing.T) plugin.ConfirmOptions {
	t.Helper()
	if len(h.confirms) == 0 {
		t.Fatal("no dialog opened")
	}
	return h.confirms[len(h.confirms)-1]
}

func (h *fakeHost) choose(t *testing.T, label string) {
	t.Helper()
	o := h.lastConfirm(t)
	for i, b := range o.Buttons {
		if b.Label == label {
			o.OnChoice(i)
			return
		}
	}
	t.Fatalf("no %q button in %q: %+v", label, o.Message, o.Buttons)
}

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func activate(h *fakeHost, c *clock) *Plugin {
	p := NewWithClock(c.now)
	p.Activate(h)
	return p
}

func startOfDay() *clock { return &clock{at: time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)} }

func TestNewerComparesBuildDayAndCommitNotVersionNumbers(t *testing.T) {
	built := func(day int) time.Time { return time.Date(2026, 12, day, 12, 0, 0, 0, time.UTC) }
	cases := []struct {
		name    string
		current string
		latest  ports.Release
		want    bool
	}{
		{"same commit", releaseBuild, ports.Release{Version: "0.1.0-20261201.abc1234", Commit: "abc1234ffffffffffffffffffffffffffffffff", BuiltAt: built(1)}, false},
		{"later day", releaseBuild, newerRelease, true},
		{"earlier day", releaseBuild, ports.Release{Version: "0.1.0-20261120.0001111", Commit: "0001111", BuiltAt: built(1).AddDate(0, 0, -11)}, false},
		{"same day other commit", releaseBuild, ports.Release{Version: "0.1.0-20261201.9998888", Commit: "9998888", BuiltAt: built(1)}, true},
		{"higher number but older build", releaseBuild, ports.Release{Version: "9.0.0-20261101.1112222", Commit: "1112222", BuiltAt: built(1).AddDate(0, -1, 0)}, false},
		{"lower number but newer build", "2.0.0-20261201.abc1234", ports.Release{Version: "1.0.0-20261205.3334444", Commit: "3334444", BuiltAt: built(5)}, true},
		{"no build time uses the version day", releaseBuild, ports.Release{Version: "0.1.0-20261203.5556666", Commit: "5556666"}, true},
		{"dev build", "0.1.0", newerRelease, false},
		{"empty notice", releaseBuild, ports.Release{Version: "latest"}, false},
	}
	for _, c := range cases {
		if got := newer(c.current, c.latest); got != c.want {
			t.Errorf("%s: newer(%q, %+v) = %v, want %v", c.name, c.current, c.latest, got, c.want)
		}
	}
}

func TestCheckForUpdatesIsInTheHelpMenuAndPalette(t *testing.T) {
	h := newHost(releaseBuild)
	activate(h, startOfDay())
	if len(h.menu) != 1 || h.menu[0] != plugin.MenuHelp+" "+CheckCommand {
		t.Fatalf("menu items: %q", h.menu)
	}
	if len(h.commands) != 1 || h.commands[0].Category != "Help" || h.commands[0].Hidden {
		t.Fatalf("commands: %+v", h.commands)
	}
	for _, word := range []string{"update", "upgrade", "new version", "latest"} {
		if !strings.Contains(strings.Join(h.commands[0].Keywords, "|"), word) {
			t.Errorf("the palette doesn't know %q", word)
		}
	}
}

func TestADevelopmentBuildExplainsAndNeverAsksTheSite(t *testing.T) {
	h := newHost("0.1.0")
	h.options[OptionAuto] = true
	p := activate(h, startOfDay())
	if len(h.pending()) != 0 {
		t.Fatal("a development build armed an automatic check")
	}
	p.check()
	if h.lastConfirm(t).Message != devBuildMessage {
		t.Fatalf("got %q", h.lastConfirm(t).Message)
	}
	h.runJobs()
	if h.updates.latest != 0 || len(h.memory) != 0 {
		t.Fatalf("a development build asked the site %d times or remembered %v", h.updates.latest, h.memory)
	}
}

func TestTheFirstCheckAsksOnceAndNotNowIsRememberedInSessionMemoryOnly(t *testing.T) {
	h := newHost(releaseBuild)
	h.updates.release = ports.Release{Version: releaseBuild, Commit: "abc1234"}
	p := activate(h, startOfDay())
	p.check()
	if h.lastConfirm(t).Message != askMessage {
		t.Fatalf("the first check did not ask: %q", h.lastConfirm(t).Message)
	}
	if h.updates.latest != 0 {
		t.Fatal("the site was asked before the question was answered")
	}
	h.choose(t, "Not Now")
	if len(h.setOption) != 0 {
		t.Fatalf("Not Now changed settings: %q", h.setOption)
	}
	if h.memory[MemoryAsked] != true {
		t.Fatalf("Not Now was not remembered: %v", h.memory)
	}
	h.runJobs()
	if h.updates.latest != 1 || !strings.Contains(h.lastConfirm(t).Message, "Up to date") {
		t.Fatalf("the check did not go on after the answer: %d, %q", h.updates.latest, h.lastConfirm(t).Message)
	}
	asked := len(h.confirms)
	p.check()
	h.runJobs()
	for _, o := range h.confirms[asked:] {
		if o.Message == askMessage {
			t.Fatal("the question came back after Not Now")
		}
	}
	if len(h.pending()) != 0 {
		t.Fatal("Not Now armed an automatic check")
	}
}

func TestYesTurnsOnTheDailyCheck(t *testing.T) {
	h := newHost(releaseBuild)
	h.updates.release = newerRelease
	c := startOfDay()
	p := activate(h, c)
	p.check()
	h.choose(t, "Yes")
	if len(h.setOption) != 1 || h.options[OptionAuto] != true || h.memory[MemoryAsked] != true {
		t.Fatalf("Yes stored %q / %v / %v", h.setOption, h.options, h.memory)
	}
	if len(h.pending()) != 1 || h.pending()[0].wait != SettleDelay {
		t.Fatal("turning the check on did not arm it")
	}
	h.runJobs()
	if h.segment.Text() != "↑ update" {
		t.Fatalf("after opting in, a newer release shows %q", h.segment.Text())
	}
	before := len(h.confirms)
	p.check()
	if len(h.confirms) != before || len(h.jobs) != 1 {
		t.Fatal("the question came back after Yes")
	}
}

func TestUpToDateNewerAndOffline(t *testing.T) {
	h := newHost(releaseBuild)
	h.memory[MemoryAsked] = true
	p := activate(h, startOfDay())

	h.updates.release = ports.Release{Version: releaseBuild, Commit: "abc1234aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
	p.check()
	h.runJobs()
	if msg := h.lastConfirm(t).Message; !strings.Contains(msg, "Up to date") || !strings.Contains(msg, releaseBuild) {
		t.Fatalf("up to date said %q", msg)
	}

	h.updates.release = newerRelease
	h.updates.plan = ports.UpdatePlan{Route: ports.UpdateInPlace}
	p.check()
	h.runJobs()
	o := h.lastConfirm(t)
	if !strings.Contains(o.Message, newerVersion) || len(o.Buttons) != 2 || o.Buttons[0].Label != "Update Now" || o.Buttons[1].Label != "Not Now" {
		t.Fatalf("newer release offered %q %+v", o.Message, o.Buttons)
	}
	if h.segment.Text() != "" {
		t.Fatal("the status notice showed without opting in")
	}
	h.choose(t, "Not Now")
	if h.updates.installs != 0 {
		t.Fatal("Not Now installed")
	}

	h.updates.err = errors.New("offline")
	p.check()
	h.runJobs()
	if h.lastConfirm(t).Message != offlineMessage {
		t.Fatalf("offline said %q", h.lastConfirm(t).Message)
	}
}

func TestUpdateNowInstallsThenAsksForARestart(t *testing.T) {
	h := newHost(releaseBuild)
	h.memory[MemoryAsked] = true
	h.options[OptionAuto] = true
	h.updates.release = newerRelease
	h.updates.plan = ports.UpdatePlan{Route: ports.UpdateInPlace}
	p := activate(h, startOfDay())

	h.updates.installErr = errors.New("the download does not match its published checksum")
	p.check()
	h.runJobs()
	h.choose(t, "Update Now")
	h.runJobs()
	if o := h.lastConfirm(t); o.Title != "Update Failed" || !strings.Contains(o.Message, "checksum") || !strings.Contains(o.Message, "No files were changed") {
		t.Fatalf("a failed update said %q: %q", o.Title, o.Message)
	}
	if h.segment.Text() == "" {
		t.Fatal("a failed update hid the notice")
	}

	h.updates.installErr = nil
	h.segment.OnClick()
	h.choose(t, "Update Now")
	h.runJobs()
	if o := h.lastConfirm(t); !strings.Contains(o.Message, "Restart MDO") {
		t.Fatalf("a finished update said %q", o.Message)
	}
	if h.updates.installs != 2 || h.segment.Text() != "" {
		t.Fatalf("installs %d, notice %q", h.updates.installs, h.segment.Text())
	}
}

func TestWithoutSelfUpdateTheDialogOffersTheCommandToCopy(t *testing.T) {
	for _, plan := range []ports.UpdatePlan{
		{Route: ports.UpdateByCommand, Shell: "PowerShell", Command: "irm https://mdo.nechja.io/install.ps1 | iex"},
		{Route: ports.UpdateByCommand, Shell: "a terminal", Command: "curl -fsSL https://mdo.nechja.io/install.sh | sh"},
	} {
		h := newHost(releaseBuild)
		h.memory[MemoryAsked] = true
		h.updates.release = newerRelease
		h.updates.plan = plan
		p := activate(h, startOfDay())
		p.check()
		h.runJobs()
		o := h.lastConfirm(t)
		if !strings.Contains(o.Message, plan.Command) || !strings.Contains(o.Message, plan.Shell) || o.Buttons[0].Label != "Copy" {
			t.Fatalf("%s: %q %+v", plan.Shell, o.Message, o.Buttons)
		}
		h.choose(t, "Copy")
		if h.copied != plan.Command || h.updates.installs != 0 {
			t.Fatalf("%s: copied %q, installs %d", plan.Shell, h.copied, h.updates.installs)
		}
	}
}

func TestAutomaticChecksAreOffByDefault(t *testing.T) {
	h := newHost(releaseBuild)
	h.updates.release = newerRelease
	activate(h, startOfDay())
	if len(h.pending()) != 0 {
		t.Fatal("an automatic check was armed without opting in")
	}
	if h.segment.Text() != "" {
		t.Fatal("a notice showed without opting in")
	}
}

func TestAutomaticChecksRunAtMostOnceADayAndStayQuiet(t *testing.T) {
	h := newHost(releaseBuild)
	h.options[OptionAuto] = true
	h.updates.err = errors.New("offline")
	c := startOfDay()
	activate(h, c)
	if wait := h.fire(t); wait != SettleDelay {
		t.Fatalf("the first check waited %v", wait)
	}
	h.runJobs()
	if h.updates.latest != 1 || len(h.confirms) != 0 || len(h.toasts) != 0 {
		t.Fatalf("an offline automatic check: %d asks, dialogs %d, toasts %q", h.updates.latest, len(h.confirms), h.toasts)
	}
	if h.memory[MemoryLastCheck] != c.at.Format(time.RFC3339) {
		t.Fatalf("the check time was not remembered: %v", h.memory)
	}
	if len(h.pending()) != 1 || h.pending()[0].wait != CheckEvery {
		t.Fatal("the next check is not a day away")
	}

	c.at = c.at.Add(time.Hour)
	again := &fakeHost{version: releaseBuild, updates: h.updates, memory: h.memory, options: h.options}
	activate(again, c)
	again.fire(t)
	again.runJobs()
	if h.updates.latest != 1 {
		t.Fatal("a restart an hour later checked again")
	}
	if wait := again.pending()[0].wait; wait != 23*time.Hour {
		t.Fatalf("the restarted check waits %v, want the rest of the day", wait)
	}

	c.at = c.at.Add(23 * time.Hour)
	h.updates.err = nil
	h.updates.release = newerRelease
	again.fire(t)
	again.runJobs()
	if h.updates.latest != 2 || again.segment.Text() != "↑ update" || len(again.confirms) != 0 {
		t.Fatalf("a day later: %d asks, notice %q, dialogs %d", h.updates.latest, again.segment.Text(), len(again.confirms))
	}

	c.at = c.at.Add(time.Hour)
	third := &fakeHost{version: releaseBuild, updates: h.updates, memory: h.memory, options: h.options}
	activate(third, c)
	if third.segment.Text() != "↑ update" {
		t.Fatal("the newer release found yesterday was forgotten on restart")
	}
}

func TestTheNoticeOpensTheDialog(t *testing.T) {
	h := newHost(releaseBuild)
	h.options[OptionAuto] = true
	h.memory[MemoryLatest] = []string{newerVersion, newerRelease.Commit, newerRelease.BuiltAt.Format(time.RFC3339)}
	h.updates.plan = ports.UpdatePlan{Route: ports.UpdateByCommand, Shell: "a terminal", Command: "curl -fsSL https://mdo.nechja.io/install.sh | sh"}
	activate(h, startOfDay())
	if h.segment.Text() != "↑ update" {
		t.Fatalf("notice %q", h.segment.Text())
	}
	h.segment.OnClick()
	if o := h.lastConfirm(t); o.Title != "Update Available" || !strings.Contains(o.Message, newerVersion) {
		t.Fatalf("clicking the notice opened %q", o.Message)
	}
	if h.updates.latest != 0 {
		t.Fatal("clicking the notice asked the site again")
	}
	h.options[OptionAuto] = false
	if h.segment.Text() != "" {
		t.Fatal("turning the check off left the notice")
	}
	stale := newHost("0.1.0-20261215.fff0000")
	stale.options[OptionAuto] = true
	stale.memory = h.memory
	activate(stale, startOfDay())
	if stale.segment.Text() != "" {
		t.Fatal("a release older than the running build was offered")
	}
}
