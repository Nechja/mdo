package app

import (
	"slices"

	"mdoffice/internal/core/settings"
)

type TabSnapshot struct {
	Path                    string
	Line, Column, ScrollTop int
	Folded                  []int
}

func keepTabs(tabs []TabSnapshot, active int, keep func(TabSnapshot) bool) ([]TabSnapshot, int) {
	var kept []TabSnapshot
	keptActive := 0
	for i, t := range tabs {
		if !keep(t) {
			continue
		}
		if i <= active {
			keptActive = len(kept)
		}
		kept = append(kept, t)
	}
	return kept, keptActive
}

func SessionWithVault(s settings.Session, root string, tabs []TabSnapshot, active int) settings.Session {
	return SessionWithVaultKey(s, root, root, tabs, active)
}

func SessionWithVaultKey(s settings.Session, key, root string, tabs []TabSnapshot, active int) settings.Session {
	root, key = cleanPath(root), cleanPath(key)
	kept, keptActive := keepTabs(tabs, active, func(t TabSnapshot) bool { return t.Path != "" })
	states := make([]settings.TabState, len(kept))
	for i, t := range kept {
		states[i] = settings.TabState{Path: t.Path, Line: t.Line, Column: t.Column, ScrollTop: t.ScrollTop, Folded: slices.Clone(t.Folded)}
	}
	s.Vaults = slices.Clone(s.Vaults)
	s.SetVault(settings.VaultSession{Root: key, ActiveTab: keptActive, Tabs: states})
	s.AddRecentVault(root)
	for i, t := range kept {
		if i != keptActive {
			s.AddRecentFile(t.Path)
		}
	}
	if len(kept) > 0 {
		s.AddRecentFile(kept[keptActive].Path)
	}
	return s
}

func RestoreTabs(s settings.Session, root string, exists func(path string) bool) (tabs []TabSnapshot, active int) {
	v, ok := s.Vault(cleanPath(root))
	if !ok {
		return nil, 0
	}
	saved := make([]TabSnapshot, len(v.Tabs))
	for i, t := range v.Tabs {
		saved[i] = TabSnapshot{Path: t.Path, Line: t.Line, Column: t.Column, ScrollTop: t.ScrollTop, Folded: slices.Clone(t.Folded)}
	}
	return keepTabs(saved, v.ActiveTab, func(t TabSnapshot) bool { return t.Path != "" && exists(t.Path) })
}

func MergeSession(disk, mine settings.Session, key string) settings.Session {
	out := mine
	out.Vaults = slices.Clone(disk.Vaults)
	if v, ok := mine.Vault(cleanPath(key)); ok {
		out.SetVault(v)
	}
	out.RecentFiles = mergeRecent(mine.RecentFiles, disk.RecentFiles)
	out.RecentVaults = mergeRecent(mine.RecentVaults, disk.RecentVaults)
	out.FolderSetupHidden = slices.Clone(mine.FolderSetupHidden)
	for _, folder := range disk.FolderSetupHidden {
		if !slices.Contains(out.FolderSetupHidden, folder) {
			out.FolderSetupHidden = append(out.FolderSetupHidden, folder)
		}
	}
	if settings.SetupGuideSettled(disk.SetupGuide) && !settings.SetupGuideSettled(out.SetupGuide) {
		out.SetupGuide = disk.SetupGuide
	}
	out.Memory = settings.NewestMemory(mine.Memory, disk.Memory)
	return out
}

func mergeRecent(first, then []string) []string {
	out := slices.Clone(first)
	for _, item := range then {
		if len(out) >= settings.MaxRecent {
			break
		}
		if item != "" && !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	return out
}
