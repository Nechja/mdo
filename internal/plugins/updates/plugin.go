package updates

import (
	"context"
	"time"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	ID           = "updates"
	CheckCommand = "updates.check"
	OptionAuto   = "check_automatically"

	MemoryAsked     = "auto_check_asked"
	MemoryLastCheck = "last_check"
	MemoryLatest    = "latest_release"

	SettleDelay    = 3 * time.Second
	CheckEvery     = 24 * time.Hour
	autoTimeout    = 5 * time.Second
	manualTimeout  = 20 * time.Second
	installTimeout = 10 * time.Minute

	dialogTitle = "Check for Updates"
)

type Plugin struct {
	h         plugin.Host
	now       func() time.Time
	latest    ports.Release
	installed bool
	checking  bool
	stopAuto  func()
}

func New() *Plugin { return NewWithClock(time.Now) }

func NewWithClock(now func() time.Time) *Plugin { return &Plugin{now: now} }

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{
		ID: ID, Name: "Updates", Description: "Check mdo.nechja.io for newer releases",
		Remembers: []string{MemoryAsked, MemoryLastCheck, MemoryLatest},
	}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	h.DeclareOptions(plugin.OptionSpec{
		Key: OptionAuto, Label: "Check for updates automatically", Kind: plugin.OptionBool, Default: false,
		Description: "Check mdo.nechja.io daily for updates. Sends no user data.",
	})
	h.AddCommand(plugin.Command{
		ID: CheckCommand, Title: "Check for Updates…", Category: "Help",
		Keywords: []string{"update", "upgrade", "new version", "latest", "release"}, Run: p.check,
	})
	h.AddMenuItems(plugin.MenuHelp, 80, plugin.CommandItem(CheckCommand))
	h.AddStatusSegment(plugin.StatusSegment{
		ID: "updates.available", Side: plugin.SideRight, Priority: plugin.StatusPriorityInactiveFeature,
		Text: p.segmentText, OnClick: p.segmentClicked,
	})
	h.AddSettingsListener(func(settings.Settings) { p.armAuto(SettleDelay) })
	h.AddDeactivateHook(func() {
		if p.stopAuto != nil {
			p.stopAuto()
			p.stopAuto = nil
		}
	})
	p.latest = p.rememberedRelease()
	p.armAuto(SettleDelay)
}

func (p *Plugin) autoOn() bool { return p.h.Options().Bool(OptionAuto, false) }

func (p *Plugin) release() bool { return isRelease(p.h.Version()) }

func (p *Plugin) segmentText() string {
	if p.latest.Version == "" || p.installed || !p.autoOn() {
		return ""
	}
	return "↑ update"
}

func (p *Plugin) segmentClicked() {
	if p.latest.Version != "" {
		p.offer()
	}
}

func (p *Plugin) armAuto(wait time.Duration) {
	if p.stopAuto != nil || !p.autoOn() || !p.release() {
		return
	}
	p.stopAuto = p.h.After(wait, p.autoCheck)
}

func (p *Plugin) autoCheck() {
	p.stopAuto = nil
	if !p.autoOn() || !p.release() {
		return
	}
	if wait := p.lastCheck().Add(CheckEvery).Sub(p.now()); wait > 0 {
		p.armAuto(wait)
		return
	}
	p.noteChecked()
	plugin.Async(p.h, p.latestWithin(autoTimeout), func(r ports.Release, err error) {
		if err == nil {
			p.learn(r)
		}
	})
	p.armAuto(CheckEvery)
}

func (p *Plugin) lastCheck() time.Time {
	at, err := time.Parse(time.RFC3339, p.h.Memory().String(MemoryLastCheck, ""))
	if err != nil {
		return time.Time{}
	}
	if now := p.now(); at.After(now) {
		return now
	}
	return at
}

func (p *Plugin) noteChecked() {
	p.h.Remember(MemoryLastCheck, p.now().UTC().Format(time.RFC3339))
}

func (p *Plugin) latestWithin(timeout time.Duration) func() (ports.Release, error) {
	updates := p.h.Updates()
	return func() (ports.Release, error) {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return updates.Latest(ctx)
	}
}

func (p *Plugin) learn(r ports.Release) {
	if !newer(p.h.Version(), r) {
		p.latest = ports.Release{}
		p.h.Remember(MemoryLatest, []string{})
		return
	}
	p.latest = r
	built := ""
	if !r.BuiltAt.IsZero() {
		built = r.BuiltAt.UTC().Format(time.RFC3339)
	}
	p.h.Remember(MemoryLatest, []string{r.Version, r.Commit, built})
}

func (p *Plugin) rememberedRelease() ports.Release {
	held := p.h.Memory().Strings(MemoryLatest, nil)
	if len(held) != 3 {
		return ports.Release{}
	}
	built, _ := time.Parse(time.RFC3339, held[2])
	r := ports.Release{Version: held[0], Commit: held[1], BuiltAt: built}
	if !newer(p.h.Version(), r) {
		return ports.Release{}
	}
	return r
}
