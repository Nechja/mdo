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
		for _, l := range looks {
			specs = append(specs, l.spec(true))
		}
		for _, f := range flags {
			specs = append(specs, f.spec(false))
		}
		specs = append(specs, paperSpec)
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
