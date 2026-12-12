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

type fakeHost struct {
	Host
	reg    Registration
	shared map[string]any
}

func (f *fakeHost) AddDeactivateHook(h func())       { f.reg.AddDeactivateHook(h) }
func (f *fakeHost) DeclareOptions(o ...OptionSpec)   { f.reg.DeclareOptions(o...) }
func (f *fakeHost) DeclaredOptions() []PluginOptions { return f.reg.DeclaredOptions() }

func (f *fakeHost) Shared(key string, create func() any) any {
	if f.shared == nil {
		f.shared = map[string]any{}
	}
	if v, ok := f.shared[key]; ok {
		return v
	}
	v := create()
	f.shared[key] = v
	return v
}

type testPlugin struct {
	id       string
	activate func(Host)
}

func (p testPlugin) Manifest() Manifest { return Manifest{ID: p.id} }
func (p testPlugin) Activate(h Host) {
	if p.activate != nil {
		p.activate(h)
	}
}

func TestSharedClosuresCleanUpOnDisable(t *testing.T) {
	r := NewRegistry()
	shared := map[string]any{}
	hDeck := &fakeHost{reg: Registration{Owner: "deck", Registry: r}, shared: shared}
	hDaily := &fakeHost{reg: Registration{Owner: "daily", Registry: r}, shared: shared}

	r.Activate(testPlugin{id: "deck", activate: func(h Host) {
		TemplateKindsOf(h).Register(h, "deck", func(Document) string { return "opened" })
	}}, hDeck)
	r.Activate(testPlugin{id: "daily", activate: func(h Host) {
		SetOpenTasks(h, func() []string { return []string{"- [ ] task"} })
	}}, hDaily)

	if got := TemplateKindsOf(hDeck).Open("deck", nil); got != "opened" {
		t.Fatalf("before disable: TemplateKinds.Open = %q, want opened", got)
	}
	if OpenTasksOf(hDaily).List == nil {
		t.Fatal("before disable: OpenTasks.List is nil")
	}

	r.Disable("deck")
	r.Disable("daily")

	if got := TemplateKindsOf(hDeck).Open("deck", nil); got != "" {
		t.Fatalf("after disable: TemplateKinds.Open = %q, want empty", got)
	}
	if OpenTasksOf(hDaily).List != nil {
		t.Fatal("after disable: OpenTasks.List was not cleared")
	}
}

func TestReactivateDeduplicatesPluginAndOptions(t *testing.T) {
	r := NewRegistry()
	h := &fakeHost{reg: Registration{Owner: "sample", Registry: r}}
	p := testPlugin{id: "sample", activate: func(h Host) {
		h.DeclareOptions(OptionSpec{Key: "k", Label: "V1", Kind: OptionBool, Default: false})
	}}
	r.Activate(p, h)
	r.Disable("sample")
	p2 := testPlugin{id: "sample", activate: func(h Host) {
		h.DeclareOptions(OptionSpec{Key: "k", Label: "V2", Kind: OptionBool, Default: true})
	}}
	r.Activate(p2, h)

	if got := len(r.Plugins()); got != 1 {
		t.Fatalf("len(Plugins) = %d, want 1", got)
	}
	opts := r.DeclaredOptions()
	if len(opts) != 1 || len(opts[0].Options) != 1 || opts[0].Options[0].Label != "V2" {
		t.Fatalf("unexpected declared options after reactivate: %+v", opts)
	}
}
