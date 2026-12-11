package ui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugins/updates"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/widget"
)

type idleUpdates struct{ asked int }

func (u *idleUpdates) Latest(context.Context) (ports.Release, error) {
	u.asked++
	return ports.Release{Version: "0.1.0-20261201.abc1234", Commit: "abc1234"}, nil
}

func (*idleUpdates) Plan() ports.UpdatePlan { return ports.UpdatePlan{Route: ports.UpdateInPlace} }

func (*idleUpdates) Install(context.Context) error { return nil }

func updatesHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWith(t, map[string]string{"note.md": "Some text.\n"}, func(o *Options) {
		o.Version = "0.1.0-20261201.abc1234"
		o.Services.Updates = &idleUpdates{}
	}, updates.New())
}

func (h *harness) confirmShowing(t *testing.T) *widget.Confirm {
	t.Helper()
	for i := len(h.m.overlays) - 1; i >= 0; i-- {
		if c, ok := h.m.overlays[i].spec.Component.(*widget.Confirm); ok {
			return c
		}
	}
	t.Fatal("no dialog is open")
	return nil
}

func sessionOnDisk(t *testing.T, h *harness) string {
	t.Helper()
	h.m.sessionWriter.wait()
	data, err := os.ReadFile(h.store.Paths().SessionFile())
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func TestUJAnsweringTheUpdateQuestionWritesConfigOnlyOnYes(t *testing.T) {
	for _, answer := range []string{"Yes", "Not Now"} {
		t.Run(answer, func(t *testing.T) {
			h := updatesHarness(t)
			if !h.m.runCommand(updates.CheckCommand) {
				t.Fatal("Check for Updates did not run")
			}
			if !strings.Contains(h.screen(), "Check for updates daily?") {
				t.Fatalf("the question did not show:\n%s", h.screen())
			}
			h.confirmShowing(t)
			if answer == "Not Now" {
				h.send(tea.KeyPressMsg{Code: tea.KeyTab})
			}
			h.send(tea.KeyPressMsg{Code: tea.KeyEnter})
			session := sessionOnDisk(t, h)
			if !strings.Contains(session, updates.MemoryAsked) {
				t.Fatalf("the answer was not remembered in session.toml:\n%s", session)
			}
			config, written := configOnDisk(t, h)
			switch answer {
			case "Yes":
				if !written || !strings.Contains(config, updates.OptionAuto+" = true") {
					t.Fatalf("Yes did not save the preference:\n%s", config)
				}
				if strings.Contains(config, updates.MemoryAsked) {
					t.Fatalf("the answer leaked into config.toml:\n%s", config)
				}
			default:
				if written {
					t.Fatalf("Not Now wrote config.toml:\n%s", config)
				}
			}
		})
	}
}
