package plugin

type PluginStatus struct {
	Manifest Manifest
	Active   bool
	Failed   bool
}
