package plugin

type TemplateKinds struct {
	open map[string]func(d Document) string
}

const templateKindsKey = "plugin.template-kinds"

func TemplateKindsOf(h sharer) *TemplateKinds {
	return sharedOf(h, templateKindsKey, func() *TemplateKinds { return &TemplateKinds{open: map[string]func(Document) string{}} })
}

func (k *TemplateKinds) Handle(kind string, open func(d Document) string) (remove func()) {
	k.open[kind] = open
	return func() { delete(k.open, kind) }
}

func (k *TemplateKinds) Register(h deactivateHost, kind string, open func(d Document) string) {
	remove := k.Handle(kind, open)
	h.AddDeactivateHook(remove)
}

func (k *TemplateKinds) Open(kind string, d Document) string {
	if open, ok := k.open[kind]; ok {
		return open(d)
	}
	return ""
}
