package plugin

import "testing"

func TestDeactivateHooksRunOnceWhenAPluginIsDisabledOrFails(t *testing.T) {
	r := NewRegistry()
	calls := map[string]int{}
	r.AddDeactivateHook("quiet", func() { calls["quiet"]++ })
	r.AddDeactivateHook("faulty", func() { calls["faulty"]++ })
	r.AddDeactivateHook("faulty", func() { panic("closing failed") })
	r.AddDeactivateHook("faulty", func() { calls["faulty"]++ })
	r.Disable("quiet")
	r.Disable("quiet")
	r.Guard("faulty", func() { panic("boom") })
	r.Disable("faulty")
	if calls["quiet"] != 1 || calls["faulty"] != 2 {
		t.Fatalf("deactivate hooks ran %v", calls)
	}
}
