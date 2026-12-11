package ui

import "mdoffice/internal/core/settings"

const setupGuideFirstCommand = "settingsui.setup-guide-first"

func (m *Model) considerSetupGuide() {
	if m.setupGuideAsked {
		return
	}
	m.setupGuideAsked = true
	launch := settings.FirstLaunch{
		ConfigCreated: m.opts.ConfigCreated,
		State:         m.session.SetupGuide,
		CodeProject:   m.folderFacts().code,
		OpensFiles:    len(m.opts.Open) > 0,
	}
	if next := launch.StateAfterLaunch(); next != m.session.SetupGuide {
		m.session.SetupGuide = next
		m.saveSessionSoon()
	}
	if !launch.ShowSetupGuide() || !m.commandActive(setupGuideFirstCommand) {
		return
	}
	open := func() { m.runCommand(setupGuideFirstCommand) }
	if m.dialogOpen() {
		m.waitingDialogs = append(m.waitingDialogs, open)
		return
	}
	open()
}

func (m *Model) recordSetupGuide(state string) {
	if m.session.SetupGuide == state || settings.SetupGuideSettled(m.session.SetupGuide) && state == settings.SetupGuideSkipped {
		return
	}
	m.session.SetupGuide = state
	m.saveSessionSoon()
}
