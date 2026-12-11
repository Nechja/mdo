package settings

import (
	"reflect"
	"slices"
	"time"
)

const MaxRecent = 20

type Session struct {
	Version int `toml:"version"`

	LastTheme    string         `toml:"last_theme"`
	RecentFiles  []string       `toml:"recent_files"`
	RecentVaults []string       `toml:"recent_vaults"`
	Vaults       []VaultSession `toml:"vault"`

	FolderSetupHidden []string         `toml:"folder_setup_hidden,omitempty"`
	FolderKindsSeen   []FolderKindSeen `toml:"folder_kind_seen,omitempty"`

	SetupGuide string `toml:"setup_guide,omitempty"`

	Memory []Remembered `toml:"memory,omitempty"`
}

type Remembered struct {
	Plugin string    `toml:"plugin"`
	Key    string    `toml:"key"`
	At     time.Time `toml:"at"`
	Value  any       `toml:"value"`
}

func (s *Session) Recalled(plugin, key string) (any, bool) {
	if i := memoryIndex(s.Memory, plugin, key); i >= 0 {
		return s.Memory[i].Value, true
	}
	return nil, false
}

func (s *Session) Remember(plugin, key string, value any, at time.Time) bool {
	i := memoryIndex(s.Memory, plugin, key)
	if i < 0 {
		s.Memory = append(slices.Clip(s.Memory), Remembered{Plugin: plugin, Key: key, At: at, Value: value})
		return true
	}
	if reflect.DeepEqual(s.Memory[i].Value, value) {
		return false
	}
	s.Memory = slices.Clone(s.Memory)
	s.Memory[i].Value, s.Memory[i].At = value, at
	return true
}

func NewestMemory(mine, disk []Remembered) []Remembered {
	out := slices.Clone(mine)
	for _, r := range disk {
		switch i := memoryIndex(out, r.Plugin, r.Key); {
		case i < 0:
			out = append(out, r)
		case r.At.After(out[i].At):
			out[i] = r
		}
	}
	return out
}

func memoryIndex(list []Remembered, plugin, key string) int {
	return slices.IndexFunc(list, func(r Remembered) bool { return r.Plugin == plugin && r.Key == key })
}

type FolderKindSeen struct {
	Root string `toml:"root"`
	Kind string `toml:"kind"`
}

func (s *Session) FolderKindSeen(root string) (string, bool) {
	for _, seen := range s.FolderKindsSeen {
		if seen.Root == root {
			return seen.Kind, true
		}
	}
	return "", false
}

func (s *Session) SetFolderKindSeen(root, kind string) {
	for i := range s.FolderKindsSeen {
		if s.FolderKindsSeen[i].Root == root {
			s.FolderKindsSeen[i].Kind = kind
			return
		}
	}
	s.FolderKindsSeen = append(s.FolderKindsSeen, FolderKindSeen{Root: root, Kind: kind})
}

type VaultSession struct {
	Root      string     `toml:"root"`
	ActiveTab int        `toml:"active_tab"`
	Tabs      []TabState `toml:"tab"`
}

type TabState struct {
	Path      string `toml:"path"`
	Line      int    `toml:"line"`
	Column    int    `toml:"column"`
	ScrollTop int    `toml:"scroll_top"`
	Folded    []int  `toml:"folded,omitempty"`
}

func (s *Session) Vault(root string) (VaultSession, bool) {
	for _, v := range s.Vaults {
		if v.Root == root {
			return v, true
		}
	}
	return VaultSession{}, false
}

func (s *Session) SetVault(v VaultSession) {
	v.ActiveTab = max(0, min(v.ActiveTab, len(v.Tabs)-1))
	for i := range s.Vaults {
		if s.Vaults[i].Root == v.Root {
			s.Vaults[i] = v
			return
		}
	}
	s.Vaults = append(s.Vaults, v)
}

func (s *Session) AddRecentFile(path string) { s.RecentFiles = pushRecent(s.RecentFiles, path) }

func (s *Session) AddRecentVault(root string) { s.RecentVaults = pushRecent(s.RecentVaults, root) }

func pushRecent(list []string, item string) []string {
	if item == "" {
		return list
	}
	out := make([]string, 0, len(list)+1)
	out = append(out, item)
	for _, x := range list {
		if x != item && len(out) < MaxRecent {
			out = append(out, x)
		}
	}
	return out
}
