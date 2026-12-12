package plugin

import "slices"

const sharedAppearanceItems = "plugin.appearance-items"

type appearanceEntry struct {
	owner string
	items []MenuItem
}

type appearanceItems struct {
	entries []appearanceEntry
}

func appearanceItemsOf(h sharer) *appearanceItems {
	return sharedOf(h, sharedAppearanceItems, func() *appearanceItems { return &appearanceItems{} })
}

func AddAppearanceItems(h deactivateHost, owner string, items ...MenuItem) {
	a := appearanceItemsOf(h)
	a.entries = append(slices.DeleteFunc(a.entries, func(e appearanceEntry) bool { return e.owner == owner }), appearanceEntry{owner: owner, items: slices.Clone(items)})
	h.AddDeactivateHook(func() {
		a.entries = slices.DeleteFunc(a.entries, func(e appearanceEntry) bool { return e.owner == owner })
	})
}

func AppearanceItems(h sharer) []MenuItem {
	var out []MenuItem
	for _, e := range appearanceItemsOf(h).entries {
		out = append(out, e.items...)
	}
	return out
}
