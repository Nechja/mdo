package plugin

import (
	"slices"
	"sort"
)

type MenuGroup struct {
	Menu  string
	Group int
	Items []MenuItem
}

type menuCondition struct {
	menu    string
	visible func() bool
}

type contextMenu struct {
	target   ContextTarget
	provider ContextMenuProvider
}

func (r *Registry) AddMenuItems(owner, menu string, group int, items ...MenuItem) {
	r.menus = append(r.menus, owned[MenuGroup]{owner: owner, order: r.next(), value: MenuGroup{Menu: menu, Group: group, Items: items}})
}

func (r *Registry) ShowMenuWhen(owner, menu string, visible func() bool) {
	add(r, &r.menuShown, owner, r.next(), menuCondition{menu: menu, visible: visible})
}

func (r *Registry) menuHidden(menu string) bool {
	for _, c := range r.menuShown {
		if c.value.menu != menu {
			continue
		}
		shown := false
		r.Guard(c.owner, func() { shown = c.value.visible() })
		if !shown {
			return true
		}
	}
	return false
}

func (r *Registry) MenuTitles() []string {
	titles := slices.Clone(StandardMenus)
	help := titles[len(titles)-1]
	titles = titles[:len(titles)-1]
	type mention struct {
		order int
		menu  string
	}
	var mentions []mention
	for _, m := range r.menus {
		mentions = append(mentions, mention{m.order, m.value.Menu})
	}
	for _, c := range r.menuShown {
		mentions = append(mentions, mention{c.order, c.value.menu})
	}
	slices.SortStableFunc(mentions, func(a, b mention) int { return a.order - b.order })
	for _, m := range mentions {
		if !slices.Contains(titles, m.menu) && m.menu != help {
			titles = append(titles, m.menu)
		}
	}
	titles = append(titles, help)
	return slices.DeleteFunc(titles, func(t string) bool { return len(r.MenuGroups(t)) == 0 || r.menuHidden(t) })
}

func (r *Registry) MenuGroups(menu string) []MenuGroup {
	var groups []owned[MenuGroup]
	for _, m := range r.menus {
		if m.value.Menu == menu && len(m.value.Items) > 0 {
			groups = append(groups, m)
		}
	}
	sort.SliceStable(groups, func(i, j int) bool {
		if groups[i].value.Group != groups[j].value.Group {
			return groups[i].value.Group < groups[j].value.Group
		}
		return groups[i].order < groups[j].order
	})
	out := make([]MenuGroup, len(groups))
	for i, g := range groups {
		out[i] = g.value
	}
	return out
}

func (r *Registry) MenuItems(menu string) []MenuItem {
	var items []MenuItem
	last, started := 0, false
	for _, g := range r.MenuGroups(menu) {
		if started && g.Group != last {
			items = append(items, Separator())
		}
		items = append(items, g.Items...)
		last, started = g.Group, true
	}
	return items
}

func (r *Registry) AddContextMenu(owner string, target ContextTarget, provider ContextMenuProvider) {
	add(r, &r.contextMenus, owner, 0, contextMenu{target: target, provider: provider})
}

func (r *Registry) ContextMenu(ctx ContextInfo) []MenuItem {
	var primary, regular [][]MenuItem
	for _, c := range slices.Clone(r.contextMenus) {
		if c.value.target != ctx.Target {
			continue
		}
		var contributed []MenuItem
		r.Guard(c.owner, func() { contributed = c.value.provider(ctx) })
		if len(contributed) == 0 {
			continue
		}
		if hasPrimaryItem(contributed) {
			primary = append(primary, contributed)
		} else {
			regular = append(regular, contributed)
		}
	}
	var items []MenuItem
	for _, group := range append(primary, regular...) {
		if len(items) > 0 {
			items = append(items, Separator())
		}
		items = append(items, group...)
	}
	return items
}

func hasPrimaryItem(items []MenuItem) bool {
	for _, item := range items {
		if item.Primary {
			return true
		}
	}
	return false
}
