package plugin

import (
	"time"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
)

type Registration struct {
	Owner    string
	Registry *Registry
}

func (b Registration) AddCommand(c Command) { b.Registry.AddCommand(b.Owner, c) }

func (b Registration) AddMenuItems(menu string, group int, items ...MenuItem) {
	b.Registry.AddMenuItems(b.Owner, menu, group, items...)
}

func (b Registration) AddContextMenu(target ContextTarget, provider ContextMenuProvider) {
	b.Registry.AddContextMenu(b.Owner, target, provider)
}

func (b Registration) AddDecorator(d Decorator) { b.Registry.AddDecorator(b.Owner, d) }

func (b Registration) AddKeyInterceptor(priority int, k KeyInterceptor) {
	b.Registry.AddKeyInterceptor(b.Owner, priority, k)
}

func (b Registration) AddTextInputObserver(o TextInputObserver) {
	b.Registry.AddTextInputObserver(b.Owner, o)
}

func (b Registration) AddHoverProvider(p HoverProvider) { b.Registry.AddHoverProvider(b.Owner, p) }

func (b Registration) AddClickHandler(c ClickHandler) { b.Registry.AddClickHandler(b.Owner, c) }

func (b Registration) AddDocumentListener(l DocumentListener) {
	b.Registry.AddDocumentListener(b.Owner, l)
}

func (b Registration) AddCursorListener(l CursorListener) { b.Registry.AddCursorListener(b.Owner, l) }

func (b Registration) AddThemeListener(l func(t *theme.Theme)) {
	b.Registry.AddThemeListener(b.Owner, l)
}

func (b Registration) AddSettingsListener(l func(s settings.Settings)) {
	b.Registry.AddSettingsListener(b.Owner, l)
}

func (b Registration) AddPanel(p Panel) { b.Registry.AddPanel(b.Owner, p) }

func (b Registration) AddView(v ViewSpec) { b.Registry.AddView(b.Owner, v) }

func (b Registration) AddStatusSegment(s StatusSegment) { b.Registry.AddStatusSegment(b.Owner, s) }

func (b Registration) AddVaultListener(l func()) { b.Registry.AddVaultListener(b.Owner, l) }

func (b Registration) AddIdleListener(delay time.Duration, l func()) {
	b.Registry.AddIdleListener(b.Owner, delay, l)
}

func (b Registration) AddFocusListener(l func(focused bool)) { b.Registry.AddFocusListener(b.Owner, l) }

func (b Registration) AddQuitHook(h QuitHook) { b.Registry.AddQuitHook(b.Owner, h) }

func (b Registration) AddDeactivateHook(h func()) { b.Registry.AddDeactivateHook(b.Owner, h) }

func (b Registration) AddGutterClickHandler(h GutterClickHandler) {
	b.Registry.AddGutterClickHandler(b.Owner, h)
}

func (b Registration) AddTreeDecorator(d TreeDecorator) { b.Registry.AddTreeDecorator(b.Owner, d) }

func (b Registration) ShowMenuWhen(menu string, visible func() bool) {
	b.Registry.ShowMenuWhen(b.Owner, menu, visible)
}

func (b Registration) AddFoldProvider(p FoldProvider) { b.Registry.AddFoldProvider(b.Owner, p) }

func (b Registration) AddDocumentOptions(p DocumentOptionsProvider) {
	b.Registry.AddDocumentOptions(b.Owner, p)
}

func (b Registration) AddBreadcrumbProvider(p BreadcrumbProvider) {
	b.Registry.AddBreadcrumbProvider(b.Owner, p)
}
