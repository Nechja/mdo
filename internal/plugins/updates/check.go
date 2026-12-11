package updates

import (
	"context"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	devBuildMessage = "Development build. Install a release from mdo.nechja.io for updates."
	askMessage      = "Check for updates daily?"
	offlineMessage  = "Couldn't reach mdo.nechja.io. Check your connection and try again."
)

func (p *Plugin) check() {
	if !p.release() {
		p.h.Confirm(plugin.ConfirmOptions{Title: dialogTitle, Message: devBuildMessage})
		return
	}
	if p.autoOn() || p.h.Memory().Bool(MemoryAsked, false) {
		p.checkNow()
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title: dialogTitle, Message: askMessage,
		Buttons: []plugin.Button{{Label: "Yes", Default: true}, {Label: "Not Now"}},
		OnChoice: func(choice int) {
			switch choice {
			case 0:
				p.h.Remember(MemoryAsked, true)
				if err := p.h.SetOption(OptionAuto, true); err != nil {
					p.h.Toast(plugin.ToastError, "Couldn't save the setting: "+plugin.ErrorReason(err))
				}
			case 1:
				p.h.Remember(MemoryAsked, true)
			}
			p.checkNow()
		},
	})
}

func (p *Plugin) checkNow() {
	if p.checking {
		return
	}
	p.checking = true
	done := p.h.Busy("Checking for updates…")
	plugin.Async(p.h, p.latestWithin(manualTimeout), func(r ports.Release, err error) {
		p.checking = false
		done()
		if err != nil {
			p.h.Confirm(plugin.ConfirmOptions{Title: dialogTitle, Message: offlineMessage})
			return
		}
		p.noteChecked()
		p.learn(r)
		if p.latest.Version == "" {
			p.h.Confirm(plugin.ConfirmOptions{Title: dialogTitle, Message: "Up to date (" + p.h.Version() + ")."})
			return
		}
		p.offer()
	})
}

func (p *Plugin) offer() {
	r := p.latest
	if p.installed {
		p.h.Confirm(plugin.ConfirmOptions{Title: "Update Installed", Message: "Installed " + r.Version + ". Restart MDO to finish."})
		return
	}
	ready := "MDO " + r.Version + " available (current: " + p.h.Version() + ")."
	plan := p.h.Updates().Plan()
	if plan.Route == ports.UpdateInPlace {
		p.h.Confirm(plugin.ConfirmOptions{
			Title: "Update Available", Message: ready + "\nReplaces only the MDO binary; notes are untouched.",
			Buttons: []plugin.Button{{Label: "Update Now", Default: true}, {Label: "Not Now"}},
			OnChoice: func(choice int) {
				if choice == 0 {
					p.install(r)
				}
			},
		})
		return
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Update Available", Message: ready + "\nRun in " + plan.Shell + ":\n" + plan.Command,
		Buttons: []plugin.Button{{Label: "Copy", Default: true}, {Label: "Close"}},
		OnChoice: func(choice int) {
			if choice == 0 {
				p.h.CopyText(plan.Command)
				p.h.Toast(plugin.ToastSuccess, "Copied update command")
			}
		},
	})
}

func (p *Plugin) install(r ports.Release) {
	if p.checking {
		return
	}
	p.checking = true
	done := p.h.Busy("Updating MDO…")
	updates := p.h.Updates()
	plugin.Async(p.h, func() (struct{}, error) {
		ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
		defer cancel()
		return struct{}{}, updates.Install(ctx)
	}, func(_ struct{}, err error) {
		p.checking = false
		done()
		if err != nil {
			p.h.Confirm(plugin.ConfirmOptions{Title: "Update Failed", Message: "Update failed: " + plugin.ErrorReason(err) + ".\nNo files were changed."})
			return
		}
		p.installed = true
		p.h.Confirm(plugin.ConfirmOptions{Title: "Update Installed", Message: "Installed " + r.Version + ". Restart MDO to finish."})
	})
}
