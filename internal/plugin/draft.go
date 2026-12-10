package plugin

func NewDraft(h Host, content string) Document {
	d := h.NewDocument(content)
	if draft, ok := d.(interface{ MarkDraft() }); ok {
		draft.MarkDraft()
	}
	return d
}
