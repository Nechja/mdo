package widget

import "mdoffice/internal/core/settings"

type Density struct {
	MenuTitleGap    int
	MenuPadX        int
	MenuPadY        int
	MenuShortcutGap int
	DialogPadX      int
	DialogPadY      int
	ButtonGap       int
	PromptWidth     int
}

func DensityFor(mode string) Density {
	switch settings.NormalizeDensity(mode) {
	case settings.DensityBigusMonitor:
		return Density{
			MenuTitleGap: 2, MenuPadX: 3, MenuPadY: 1, MenuShortcutGap: 4,
			DialogPadX: 3, DialogPadY: 1, ButtonGap: 3, PromptWidth: 70,
		}
	case settings.DensityCompact:
		return Density{
			MenuTitleGap: 0, MenuPadX: 1, MenuPadY: 0, MenuShortcutGap: 2,
			DialogPadX: 1, DialogPadY: 0, ButtonGap: 1, PromptWidth: 62,
		}
	case settings.DensitySoSmol:
		return Density{
			MenuTitleGap: 0, MenuPadX: 1, MenuPadY: 0, MenuShortcutGap: 1,
			DialogPadX: 1, DialogPadY: 0, ButtonGap: 1, PromptWidth: 56,
		}
	default:
		return Density{
			MenuTitleGap: 1, MenuPadX: 2, MenuPadY: 1, MenuShortcutGap: 3,
			DialogPadX: 2, DialogPadY: 1, ButtonGap: 2, PromptWidth: 66,
		}
	}
}

func DefaultDensity() Density { return DensityFor(settings.DensityCozy) }
