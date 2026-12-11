package plugin

type TemplateKinds struct {
	open map[string]func(d Document) string
}

const templateKindsKey = "plugin.template-kinds"

func TemplateKindsOf(h sharer) *TemplateKinds {
	return h.Shared(templateKindsKey, func() any { return &TemplateKinds{open: map[string]func(Document) string{}} }).(*TemplateKinds)
}

func (k *TemplateKinds) Handle(kind string, open func(d Document) string) { k.open[kind] = open }

func (k *TemplateKinds) Open(kind string, d Document) string {
	if open, ok := k.open[kind]; ok {
		return open(d)
	}
	return ""
}
