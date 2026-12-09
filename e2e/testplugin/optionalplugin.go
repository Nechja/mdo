package testplugin

import "mdoffice/internal/plugin"

const (
	OptionalID          = "testoptional"
	optionalSegmentText = "optional plugin on"
)

type OptionalPlugin struct{}

func NewOptionalPlugin() *OptionalPlugin { return &OptionalPlugin{} }

func (*OptionalPlugin) Manifest() plugin.Manifest {
	return plugin.Manifest{
		ID: OptionalID, Name: "Test Optional", Description: "Stays off until enabled in the settings",
		DisabledByDefault: true,
	}
}

func (*OptionalPlugin) Activate(h plugin.Host) {
	h.AddStatusSegment(plugin.StatusSegment{ID: OptionalID + ".on", Side: plugin.SideLeft, Priority: 20, Text: func() string { return optionalSegmentText }})
	h.AddMenuItems("Optional", 10, plugin.ActionItem("Optional Action", func() { h.Toast(plugin.ToastInfo, "Optional action ran") }))
}
