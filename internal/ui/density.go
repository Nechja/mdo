package ui

import (
	"mdoffice/internal/core/settings"
	"mdoffice/internal/ui/widget"
)

type densityMetrics struct {
	mode        string
	tabHeight   int
	tabMinWidth int
	tabLead     int
	tabTrail    int
	tabGap      int
	maxTabName  int
	gutterExtra int
	dockTabGap  int
	statusGap   int
	widget      widget.Density
}

func densityMetricsFor(mode string) densityMetrics {
	norm := settings.NormalizeDensity(mode)
	wd := widget.DensityFor(norm)
	switch norm {
	case settings.DensityBigusMonitor:
		return densityMetrics{
			mode: norm, tabHeight: 1, tabMinWidth: 22, tabLead: 3, tabTrail: 3, tabGap: 2, maxTabName: 36,
			gutterExtra: 2, dockTabGap: 2, statusGap: 2, widget: wd,
		}
	case settings.DensityCompact:
		return densityMetrics{
			mode: norm, tabHeight: 1, tabMinWidth: 0, tabLead: 1, tabTrail: 1, tabGap: 1, maxTabName: 24,
			gutterExtra: 0, dockTabGap: 0, statusGap: 0, widget: wd,
		}
	case settings.DensitySoSmol:
		return densityMetrics{
			mode: norm, tabHeight: 1, tabMinWidth: 0, tabLead: 1, tabTrail: 0, tabGap: 0, maxTabName: 16,
			gutterExtra: 0, dockTabGap: 0, statusGap: 0, widget: wd,
		}
	default:
		return densityMetrics{
			mode: norm, tabHeight: 1, tabMinWidth: 14, tabLead: 2, tabTrail: 1, tabGap: 1, maxTabName: 28,
			gutterExtra: 1, dockTabGap: 1, statusGap: 1, widget: wd,
		}
	}
}

func (m *Model) tabBarHeight() int {
	h := m.density().tabHeight
	if h > 1 && m.height < 20 {
		return 1
	}
	return max(1, h)
}

func (m *Model) density() densityMetrics {
	if m.densityReady {
		return m.cachedDensity
	}
	return densityMetricsFor(m.settings.UI.Density)
}

func (m *Model) applyDensity() {
	m.cachedDensity = densityMetricsFor(m.settings.UI.Density)
	m.densityReady = true
	m.menuSync.synced = false
	wd := m.cachedDensity.widget
	m.menuBar.SetDensity(wd)
	if m.context != nil && m.context.menu != nil {
		m.context.menu.SetDensity(wd)
	}
	for _, o := range m.overlays {
		switch body := o.spec.Component.(type) {
		case *widget.Confirm:
			body.SetDensity(wd)
		case promptBody:
			body.Prompt.SetDensity(wd)
		}
	}
}
