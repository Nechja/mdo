package find

type history struct {
	entries []string
	limit   int
	cursor  int
	draft   string
}

func newHistory(limit int) *history { return &history{limit: limit} }

func (h *history) add(entry string) {
	if entry == "" {
		return
	}
	kept := h.entries[:0]
	for _, e := range h.entries {
		if e != entry {
			kept = append(kept, e)
		}
	}
	h.entries = append(kept, entry)
	if over := len(h.entries) - h.limit; over > 0 {
		h.entries = append([]string(nil), h.entries[over:]...)
	}
	h.cursor = len(h.entries)
}

func (h *history) rewind() { h.cursor = len(h.entries) }

func (h *history) older(current string) (string, bool) {
	at := min(h.cursor, len(h.entries))
	if at == len(h.entries) {
		h.draft = current
	}
	for at > 0 {
		at--
		if h.entries[at] != current {
			h.cursor = at
			return h.entries[at], true
		}
	}
	return "", false
}

func (h *history) newer(current string) (string, bool) {
	at := min(h.cursor, len(h.entries))
	for at < len(h.entries)-1 {
		at++
		if h.entries[at] != current {
			h.cursor = at
			return h.entries[at], true
		}
	}
	if at >= len(h.entries) || h.draft == current {
		return "", false
	}
	h.cursor = len(h.entries)
	return h.draft, true
}
