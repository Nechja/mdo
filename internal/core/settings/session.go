package settings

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
