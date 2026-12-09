package ui

import "context"

type vaultRefresh struct {
	ready   bool
	running bool
	again   bool
	seen    uint64
}

func (m *Model) refreshVault() {
	r := &m.vaultRefresh
	if !r.ready {
		return
	}
	if r.running {
		r.again = true
		return
	}
	r.running = true
	run := m.workspace.VaultRefresher()
	m.runAsync(shellOwner, func() any {
		changed, err := run(context.Background())
		if err != nil {
			m.opts.Logf("vault refresh: %v", err)
		}
		return changed
	}, func(result any) {
		r.running = false
		if result.(bool) {
			m.registry.NotifyVault()
		}
		if r.again {
			r.again = false
			m.refreshVault()
		}
	})
}

func (m *Model) refreshVaultIfFoldersChanged() {
	if changes := m.workspace.FolderChanges(); changes != m.vaultRefresh.seen {
		m.vaultRefresh.seen = changes
		m.refreshVault()
	}
}
