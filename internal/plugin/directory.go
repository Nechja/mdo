package plugin

type PluginStatus struct {
	Manifest Manifest
	Active   bool
	Failed   bool
}

type PluginDirectory interface {
	PluginStatuses() []PluginStatus
}

type TerminalInfo interface {
	EnhancedKeyboard() bool
}
