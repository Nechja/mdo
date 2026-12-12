package theme

import "sync"

const (
	DefaultID       = "gothic-girlz-dark"
	DefinitionBase  = "rainbow-dark"
	fallbackLightID = "rainbow-light"
)

type flag struct {
	id, name string

	stripes []string

	accents []string
	tint    string
}

var flags = []flag{
	{

		id: "rainbow", name: "Rainbow",
		stripes: []string{"#E40303", "#FF8C00", "#FFED00", "#008026", "#24408E", "#732982"},
		tint:    "#24408E",
	},
	{

		id: "progress", name: "Progress Pride",
		stripes: []string{
			"#FFFFFF", "#FFAFC8", "#74D7EE", "#613915", "#000000",
			"#E40303", "#FF8C00", "#FFED00", "#008026", "#24408E", "#732982",
		},

		accents: []string{"#FFAFC8", "#74D7EE", "#FFED00", "#008026", "#732982", "#FF8C00", "#E40303", "#24408E", "#613915"},
		tint:    "#732982",
	},
	{

		id: "trans", name: "Trans",
		stripes: []string{"#5BCEFA", "#F5A9B8", "#FFFFFF", "#F5A9B8", "#5BCEFA"},
		tint:    "#5BCEFA",
	},
	{

		id: "bisexual", name: "Bisexual",
		stripes: []string{"#D60270", "#D60270", "#9B4F96", "#0038A8", "#0038A8"},
		tint:    "#9B4F96",
	},
	{
		id: "pansexual", name: "Pansexual",
		stripes: []string{"#FF218C", "#FFD800", "#21B1FF"},
		tint:    "#21B1FF",
	},
	{

		id: "lesbian", name: "Lesbian",
		stripes: []string{"#D52D00", "#FF9A56", "#FFFFFF", "#D362A4", "#A30262"},
		tint:    "#A30262",
	},
	{

		id: "nonbinary", name: "Nonbinary",
		stripes: []string{"#FCF434", "#FFFFFF", "#9C59D1", "#2C2C2C"},
		tint:    "#9C59D1",
	},
	{

		id: "asexual", name: "Asexual",
		stripes: []string{"#000000", "#A3A3A3", "#FFFFFF", "#800080"},
		tint:    "#800080",
	},
	{
		id: "aromantic", name: "Aromantic",
		stripes: []string{"#3DA542", "#A7D379", "#FFFFFF", "#A9A9A9", "#000000"},
		tint:    "#3DA542",
	},
	{

		id: "genderfluid", name: "Genderfluid",
		stripes: []string{"#FF76A4", "#FFFFFF", "#C011D7", "#000000", "#2F3CBE"},
		tint:    "#2F3CBE",
	},
	{

		id: "genderqueer", name: "Genderqueer",
		stripes: []string{"#B57EDC", "#FFFFFF", "#4A8123"},
		tint:    "#B57EDC",
	},
	{

		id: "intersex", name: "Intersex",
		stripes: []string{"#FFD800", "#7902AA", "#FFD800"},
		tint:    "#7902AA",
	},
	{

		id: "agender", name: "Agender",
		stripes: []string{"#000000", "#BCC4C7", "#FFFFFF", "#B7F684", "#FFFFFF", "#BCC4C7", "#000000"},
		tint:    "#B7F684",
	},
}

var (
	midnightSpec = Spec{
		ID: "midnight", Name: "Midnight", Family: "midnight", Collection: CollectionClassic, Dark: true,
		Stripes: hexes("#82AAFF", "#C792EA", "#89DDFF", "#C3E88D", "#FFCB6B", "#F78C6C"),
		Tint:    MustHex("#3B4B7A"),
	}
	paperSpec = Spec{
		ID: "paper", Name: "Paper", Family: "paper", Collection: CollectionClassic, Dark: false,
		Stripes: hexes("#2F5FD0", "#8A3FC7", "#0E7C86", "#3F7D20", "#B26A00", "#C2334D"),
		Tint:    MustHex("#B08A4A"),
	}
	highContrastSpec = Spec{
		ID: "high-contrast", Name: "High Contrast", Family: "high-contrast", Collection: CollectionAccessibility, Dark: true, HighContrast: true,
		Stripes: hexes("#FFFF00", "#00FFFF", "#FF80FF", "#80FF80", "#FFA040", "#9FC0FF"),
		Tint:    MustHex("#00FFFF"),
	}
	highContrastLightSpec = Spec{
		ID: "high-contrast-light", Name: "High Contrast Light", Family: "high-contrast", Collection: CollectionAccessibility, Dark: false, HighContrast: true,
		Stripes: hexes("#0044CC", "#8B008B", "#006644", "#993300", "#005577", "#AA0033"),
		Tint:    MustHex("#0044CC"),
	}

	animatedSpecs = []Spec{
		{
			ID: "neon-glow-dark", Name: "Neon Glow", Family: "neon-glow", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#0d0f1e"), Foreground: MustHex("#e4e8ff"),
			Stripes:      hexes("#00f5ff", "#b45cff", "#ff3ecf"),
			Accents:      hexes("#00f5ff", "#ff3ecf", "#b45cff", "#39f5c0", "#ff8a5c", "#f5d76e"),
			Tint:         MustHex("#00f5ff"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimGlow, PeriodMS: 2400, Intensity: 0.90},
		},
		{
			ID: "aurora-pulse-dark", Name: "Aurora Pulse", Family: "aurora-pulse", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#0b121b"), Foreground: MustHex("#dfe9f2"),
			Stripes:      hexes("#2effa8", "#38e8ff", "#a870ff", "#5cffd6"),
			Accents:      hexes("#2effa8", "#38e8ff", "#a870ff", "#5cffd6", "#f2c97d", "#ff7aa2"),
			Tint:         MustHex("#2effa8"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimAurora, PeriodMS: 3400, Intensity: 0.88},
		},
		{
			ID: "ember-glow-dark", Name: "Ember Glow", Family: "ember-glow", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#16100e"), Foreground: MustHex("#f2e4d8"),
			Stripes:      hexes("#ff9e44", "#ff6b4a", "#ffc46b", "#e85d75"),
			Accents:      hexes("#ff9e44", "#ff6b4a", "#ffc46b", "#e87a90", "#98d4a0", "#8fb8de"),
			Tint:         MustHex("#ff9e44"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimGlow, PeriodMS: 3200, Intensity: 0.72},
		},
		{
			ID: "bioluminescence-dark", Name: "Bioluminescence", Family: "bioluminescence", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#07131c"), Foreground: MustHex("#d8f0f8"),
			Stripes:      hexes("#2ef2d6", "#42d4ff", "#7af5a8", "#6b9eff"),
			Accents:      hexes("#2ef2d6", "#42d4ff", "#7af5a8", "#88b4ff", "#d4a6ff", "#ffd166"),
			Tint:         MustHex("#2ef2d6"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimShimmer, PeriodMS: 4400, Intensity: 0.42},
		},
		{
			ID: "dragon-fire-dark", Name: "Dragon Fire", Family: "dragon-fire", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#120b0d"), Foreground: MustHex("#f5e9e4"),
			Stripes:      hexes("#ff2a4b", "#ff8c1a", "#ffd83b", "#2ee68a", "#00e5ff", "#b84dff"),
			Accents:      hexes("#ff3b5c", "#ff9624", "#39e68c", "#00d8ff", "#c46bff", "#ffd84d"),
			Tint:         MustHex("#ff5a36"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimFlame, PeriodMS: 2200, Intensity: 0.65},
		},
		{
			ID: "bugs-dark", Name: "BUGS", Family: "bugs", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#0e130c"), Foreground: MustHex("#e4ecd9"),
			Stripes:      hexes("#a8e63d", "#d4b83b", "#5ec468", "#8f6e45"),
			Accents:      hexes("#a8e63d", "#e8c547", "#6fd47a", "#c98b52", "#78d4c8", "#d496c0"),
			Tint:         MustHex("#a8e63d"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimBugs, PeriodMS: 2800, Intensity: 0.45},
		},
		{
			ID: "rgbhell-dark", Name: "RGB Hell", Family: "rgbhell", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#050508"), Foreground: MustHex("#f2f5ff"),
			Stripes:      hexes("#ff0040", "#ff9900", "#ffee00", "#00ff66", "#00e5ff", "#8833ff", "#ff00cc"),
			Accents:      hexes("#ff2e63", "#00f5d4", "#ffe600", "#b54dff", "#39ff14", "#00b4ff"),
			Tint:         MustHex("#00e5ff"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimRGB, PeriodMS: 1400, Intensity: 0.85},
		},
		{
			ID: "spilled-beer-dark", Name: "Spilled Beer", Family: "spilled-beer", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#140d07"), Foreground: MustHex("#f6ead8"),
			Stripes:      hexes("#f5a623", "#e07b18", "#fff1d0", "#f5c242"),
			Accents:      hexes("#f5a623", "#fff1d0", "#ff9d3b", "#d9822b", "#8fd49a", "#78b8e0"),
			Tint:         MustHex("#f5a623"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimBeer, PeriodMS: 2600, Intensity: 0.85},
		},
		{
			ID: "here-come-the-cats-dark", Name: "Here Come the Cats", Family: "here-come-the-cats", Collection: CollectionAnimated, Dark: true,
			Background: MustHex("#151018"), Foreground: MustHex("#f5ebdf"),
			Stripes:      hexes("#ff9f5a", "#ffd166", "#f4a8c4", "#fff3e2"),
			Accents:      hexes("#ff9f5a", "#ffd166", "#f4a8c4", "#fff3e2", "#9fd8b8", "#b89cf0"),
			Tint:         MustHex("#ff9f5a"),
			ExactAccents: true,
			Animation:    Animation{Kind: AnimCats, PeriodMS: 3200, Intensity: 0.85},
		},
	}
)

func hexes(hs ...string) []Color {
	out := make([]Color, len(hs))
	for i, h := range hs {
		out[i] = MustHex(h)
	}
	return out
}

func (f flag) spec(dark bool) Spec {
	s := Spec{
		ID: f.id + "-light", Name: f.name + " Light", Family: f.id, Collection: CollectionPride, Dark: dark,
		Stripes: hexes(f.stripes...), Accents: hexes(f.accents...),
	}
	if dark {
		s.ID, s.Name = f.id+"-dark", f.name+" Dark"
	}
	if f.tint != "" {
		s.Tint = MustHex(f.tint)
	}
	return s
}

var (
	builtinOnce   sync.Once
	builtinThemes []*Theme
)

func Builtins() []*Theme {
	builtinOnce.Do(func() {
		var specs []Spec
		for _, f := range flags {
			specs = append(specs, f.spec(true))
		}
		specs = append(specs, midnightSpec, highContrastSpec)
		specs = append(specs, animatedSpecs...)
		for _, l := range looks {
			specs = append(specs, l.spec(true))
		}
		for _, f := range flags {
			specs = append(specs, f.spec(false))
		}
		specs = append(specs, paperSpec, highContrastLightSpec)
		for _, l := range looks {
			specs = append(specs, l.spec(false))
		}
		builtinThemes = make([]*Theme, len(specs))
		var building sync.WaitGroup
		for i, spec := range specs {
			building.Add(1)
			go func() {
				defer building.Done()
				builtinThemes[i] = Build(spec)
			}()
		}
		building.Wait()
	})
	return append([]*Theme(nil), builtinThemes...)
}
