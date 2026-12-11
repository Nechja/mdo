package ui

import (
	"maps"
	"slices"
	"time"

	"mdoffice/internal/core/settings"
)

func (m *Model) remember(owner, key string, value any) {
	if m.session.Remember(owner, key, value, m.now()) {
		m.saveMemorySoon()
	}
}

func (m *Model) saveMemorySoon() {
	mine := slices.Clone(m.session.Memory)
	m.sessionWriter.push(func() {
		m.updateSessionFile(func(disk settings.Session) settings.Session {
			disk.Memory = settings.NewestMemory(mine, disk.Memory)
			return disk
		})
	})
}

func (m *Model) adoptRememberedOptions() {
	for _, p := range m.opts.Plugins {
		manifest := p.Manifest()
		stored, ok := m.settings.Plugins[manifest.ID]
		if !ok {
			continue
		}
		options := maps.Clone(stored.Options)
		for _, key := range manifest.Remembers {
			value, held := options[key]
			if !held {
				continue
			}
			delete(options, key)
			if _, known := m.session.Recalled(manifest.ID, key); !known {
				m.session.Remember(manifest.ID, key, value, time.Time{})
				m.memoryAdopted = true
			}
		}
		if len(options) == len(stored.Options) {
			continue
		}
		if len(options) == 0 {
			options = nil
		}
		m.settings.Plugins = clonePlugins(m.settings.Plugins)
		stored.Options = options
		m.settings.Plugins[manifest.ID] = stored
	}
}

func (m *Model) saveAdoptedMemory() {
	if m.memoryAdopted {
		m.memoryAdopted = false
		m.saveMemorySoon()
	}
}
