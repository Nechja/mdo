package theme

const (
	CollectionCore          = "Core"
	CollectionPride         = "Pride"
	CollectionClassic       = "Classic"
	CollectionAccessibility = "Accessibility"
	CollectionMine          = "My themes"
)

var collectionOrder = []string{CollectionCore, CollectionPride, CollectionClassic, CollectionAccessibility, CollectionMine}

type variant struct {
	bg, fg  string
	accents []string
	code    map[Role]string
	paint   map[Role]paint
}

type paint struct {
	fg, bg, under string
}

func (p paint) style() Style {
	var s Style
	if p.fg != "" {
		s.FG = MustHex(p.fg)
	}
	if p.bg != "" {
		s.BG = MustHex(p.bg)
	}
	if p.under != "" {
		s.UnderlineColor = MustHex(p.under)
	}
	return s
}

type look struct {
	id, name   string
	collection string
	stripes    []string
	dark       variant
	light      variant
}

func codeSeeds(keyword, str, number, comment, function, typ, operator, constant, builtin, tag, attribute, property, escape, regex, inserted, deleted, heading string) map[Role]string {
	return map[Role]string{
		CodeKeyword: keyword, CodeString: str, CodeNumber: number, CodeComment: comment, CodeFunction: function,
		CodeType: typ, CodeOperator: operator, CodeConstant: constant, CodeBuiltin: builtin, CodeTag: tag,
		CodeAttribute: attribute, CodeProperty: property, CodeEscape: escape, CodeRegex: regex,
		CodeInserted: inserted, CodeDeleted: deleted, CodeHeading: heading,
	}
}

var looks = []look{
	{
		id: "cyberpunk-tokyo", name: "Cyberpunk Tokyo", collection: CollectionCore,
		stripes: []string{"#ff2a95", "#ff6ec7", "#9d4dff", "#3d5afe", "#00e5ff", "#f9f002"},
		dark: variant{
			bg: "#0c0f26", fg: "#dfe4ff",
			accents: []string{"#ff3cac", "#00e5ff", "#f9f002", "#a67cff", "#ff8a3d", "#39ff9c"},
			code:    codeSeeds("#ff3cac", "#f9f002", "#ff8a3d", "#7f8bd0", "#00e5ff", "#a67cff", "#5ce1e6", "#ff8a3d", "#00e5ff", "#ff3cac", "#a67cff", "#7cc4ff", "#ff6ec7", "#39ff9c", "#39ff9c", "#ff4f6d", "#00e5ff"),
		},
		light: variant{
			bg: "#eef0f7", fg: "#1f2350",
			accents: []string{"#c2006b", "#006f8f", "#806300", "#6a2fd1", "#b54708", "#0f7a4a"},
			code:    codeSeeds("#c2006b", "#806300", "#b54708", "#5d6593", "#006f8f", "#6a2fd1", "#1d6fa8", "#b54708", "#006f8f", "#c2006b", "#6a2fd1", "#2546d6", "#c4246e", "#0f7a4a", "#0f7a4a", "#c8102e", "#006f8f"),
		},
	},
	{
		id: "cat-cafe", name: "Cat Cafe", collection: CollectionCore,
		stripes: []string{"#6f4e37", "#c8a27c", "#f3e5d0", "#f2a7b5", "#9fd8b8"},
		dark: variant{
			bg: "#2a2220", fg: "#efe2d0",
			accents: []string{"#e39a6a", "#f2a7b5", "#9fd8b8", "#e8c36d", "#c5aee0", "#d2b48c"},
			code:    codeSeeds("#e39a6a", "#a6dcb9", "#e8c36d", "#a8968a", "#f4a9b8", "#c5aee0", "#d2b48c", "#e8c36d", "#f4a9b8", "#e39a6a", "#c5aee0", "#e6cfa8", "#f0b38a", "#a6dcb9", "#a6dcb9", "#ec8f93", "#e39a6a"),
		},
		light: variant{
			bg: "#f7efe3", fg: "#4a382d",
			accents: []string{"#a8521f", "#b8456a", "#2e7d5b", "#8a6400", "#7a55a8", "#80603e"},
			code:    codeSeeds("#a8521f", "#2e7d5b", "#8a6400", "#8a7466", "#b8456a", "#7a55a8", "#80603e", "#8a6400", "#b8456a", "#a8521f", "#7a55a8", "#6b4f33", "#b5532f", "#2e7d5b", "#2e7d5b", "#b8343f", "#a8521f"),
		},
	},
	{
		id: "geocities", name: "Geocities", collection: CollectionCore,
		stripes: []string{"#00ff00", "#00cccc", "#ffff00", "#ff00ff", "#0000ee", "#551a8b"},
		dark: variant{
			bg: "#05050c", fg: "#e0e0e0",
			accents: []string{"#ffff00", "#00ff00", "#00e0e0", "#ff4fd8", "#7b93ff", "#c07bff"},
			code:    codeSeeds("#ffff00", "#00ff00", "#ff4fd8", "#9a9a9a", "#00e0e0", "#c07bff", "#ff9900", "#ff4fd8", "#00e0e0", "#7b93ff", "#c07bff", "#00e0e0", "#ff9900", "#00ff00", "#00ff00", "#ff4040", "#ffff00"),
		},
		light: variant{
			bg: "#c0c0c0", fg: "#000000",
			accents: []string{"#0000ee", "#551a8b", "#006400", "#800000", "#005f5f", "#5f5f00"},
			code:    codeSeeds("#0000ee", "#006400", "#800000", "#404040", "#551a8b", "#005f5f", "#000080", "#800000", "#551a8b", "#0000ee", "#551a8b", "#005f5f", "#8b4500", "#006400", "#006400", "#a00000", "#0000ee"),
		},
	},
	{
		id: "lemon-deamon", name: "Lemon Deamon", collection: CollectionCore,
		stripes: []string{"#f5f20a", "#ff2b2b", "#141109", "#ff2b2b", "#f5f20a"},
		dark: variant{
			bg: "#13110a", fg: "#f2ecc2",
			accents: []string{"#f5f20a", "#ff3b30", "#ff8c1a", "#d4e600", "#ff6f8a", "#fffb8f"},
			code:    codeSeeds("#ff3b30", "#f5f20a", "#ff8c1a", "#9c9466", "#fffb8f", "#d4e600", "#ff3b30", "#ff8c1a", "#d4e600", "#ff3b30", "#f5f20a", "#fffb8f", "#ff6f8a", "#d4e600", "#c8e600", "#ff3b30", "#f5f20a"),
		},
		light: variant{
			bg: "#fffbd8", fg: "#1c1708",
			accents: []string{"#c8102e", "#6e6200", "#b23c00", "#4f5f00", "#a3195b", "#1c1708"},
			code:    codeSeeds("#c8102e", "#6e6200", "#b23c00", "#6f6847", "#8c1225", "#4f5f00", "#c8102e", "#b23c00", "#4f5f00", "#c8102e", "#6e6200", "#3a3410", "#a3195b", "#4f5f00", "#4f6b00", "#c8102e", "#c8102e"),
		},
	},
	{
		id: "gothic-girlz", name: "Gothic gIrLz", collection: CollectionCore,
		stripes: []string{"#0d0a10", "#5b1a8b", "#9b0a2a", "#ff77c8", "#5b1a8b"},
		dark: variant{
			bg: "#0e0a12", fg: "#ecdcf2",
			accents: []string{"#ff77c8", "#b878ff", "#ff4f6d", "#ffa3cf", "#d4b8ff", "#c0b4d0"},
			code:    codeSeeds("#ff77c8", "#d4b8ff", "#ff4f6d", "#8f7d99", "#ffa3cf", "#b878ff", "#ff4f6d", "#ff4f6d", "#ffa3cf", "#ff77c8", "#d4b8ff", "#e2c9ff", "#ff6b8f", "#d4b8ff", "#9fd8b4", "#ff4f6d", "#ff77c8"),
		},
		light: variant{
			bg: "#fbf1f6", fg: "#2a1630",
			accents: []string{"#b8166f", "#6a1fa8", "#a3122f", "#8e2f7d", "#5b2a86", "#6b5a74"},
			code:    codeSeeds("#b8166f", "#6a1fa8", "#a3122f", "#7d6a85", "#8e2f7d", "#5b2a86", "#a3122f", "#a3122f", "#8e2f7d", "#b8166f", "#6a1fa8", "#4f2a6e", "#b8166f", "#6a1fa8", "#2f7a52", "#a3122f", "#b8166f"),
		},
	},
	{
		id: "vikingers", name: "Vikingers", collection: CollectionCore,
		stripes: []string{"#2f4a63", "#6fa8d6", "#e8e2d0", "#5c6670", "#ff8a3d", "#5f7f3a"},
		dark: variant{
			bg: "#131a21", fg: "#dde5ea",
			accents: []string{"#6fa8d6", "#ff8a3d", "#8fb36a", "#d9b35b", "#a6d8e8", "#c6ccd2"},
			code:    codeSeeds("#6fa8d6", "#8fb36a", "#ff8a3d", "#7a8894", "#a6d8e8", "#d9b35b", "#9fb3c4", "#ff8a3d", "#a6d8e8", "#6fa8d6", "#d9b35b", "#b8cad8", "#ff9f5c", "#8fb36a", "#8fb36a", "#e86a45", "#6fa8d6"),
		},
		light: variant{
			bg: "#f1efe8", fg: "#1f2a33",
			accents: []string{"#2a6496", "#b5470f", "#4f6f22", "#86670f", "#1d7085", "#4a5560"},
			code:    codeSeeds("#2a6496", "#4f6f22", "#b5470f", "#6a7680", "#1d7085", "#86670f", "#4a5560", "#b5470f", "#1d7085", "#2a6496", "#86670f", "#34505f", "#b5470f", "#4f6f22", "#4f6f22", "#b53a1a", "#2a6496"),
		},
	},
	{
		id: "ohcanada", name: "ohCanada", collection: CollectionCore,
		stripes: []string{"#d80621", "#ffffff", "#ffffff", "#d80621"},
		dark: variant{
			bg: "#1b1d20", fg: "#f1f1ee",
			accents: []string{"#ff5a5a", "#5aa9e6", "#6cc08a", "#f2b134", "#d8c7a8", "#b9bcc0"},
			code:    codeSeeds("#ff5a5a", "#6cc08a", "#f2b134", "#8c9095", "#5aa9e6", "#d8c7a8", "#c0c4c8", "#f2b134", "#5aa9e6", "#ff5a5a", "#d8c7a8", "#8cc4ee", "#ff8a5c", "#6cc08a", "#6cc08a", "#ff5a5a", "#ff5a5a"),
		},
		light: variant{
			bg: "#fbfbf8", fg: "#1e2226",
			accents: []string{"#c8102e", "#1f5f99", "#2e6b3f", "#8a5d00", "#7a5c3a", "#4d5358"},
			code:    codeSeeds("#c8102e", "#2e6b3f", "#8a5d00", "#6e7378", "#1f5f99", "#7a5c3a", "#4d5358", "#8a5d00", "#1f5f99", "#c8102e", "#7a5c3a", "#2a5277", "#b5401a", "#2e6b3f", "#2e6b3f", "#c8102e", "#c8102e"),
		},
	},
	{
		id: "nobark", name: "noBark", collection: CollectionCore,
		stripes: []string{"#3a3f3a", "#6d7f68", "#8a8399", "#b3a596"},
		dark: variant{
			bg: "#1e2022", fg: "#c8cbc5",
			accents: []string{"#9db58c", "#9a93b5", "#c4957f", "#8aa0b0", "#b59aa0", "#8fa58a"},
			code:    codeSeeds("#9a93b5", "#8fa58a", "#b39a86", "#7b807a", "#8aa0b0", "#a5b39a", "#9ea19c", "#b39a86", "#8aa0b0", "#9a93b5", "#a5b39a", "#9fb0bc", "#b59aa0", "#8fa58a", "#8fa58a", "#b5867f", "#a5b39a"),
		},
		light: variant{
			bg: "#ebeae5", fg: "#3a3d39",
			accents: []string{"#556b4c", "#5e5679", "#7a5c48", "#4a6070", "#7a5560", "#5a6b4c"},
			code:    codeSeeds("#5e5679", "#556b4c", "#7a5c48", "#6c706a", "#4a6070", "#5a6b4c", "#5d605b", "#7a5c48", "#4a6070", "#5e5679", "#5a6b4c", "#4f6270", "#7a5560", "#556b4c", "#556b4c", "#8a4f48", "#556b4c"),
		},
	},
	{
		id: "kerrigan", name: "Kerrigan", collection: CollectionCore,
		stripes: []string{"#2a0f4a", "#5b2a9e", "#9b5de5", "#d0a8ff", "#c6ff3d"},
		dark: variant{
			bg: "#150d22", fg: "#e6dcf5",
			accents: []string{"#b48cff", "#c6ff3d", "#ff7ad9", "#d9b8ff", "#8f9bff", "#c9a3d9"},
			code:    codeSeeds("#b48cff", "#c6ff3d", "#ff7ad9", "#8a7ba3", "#d9b8ff", "#8f9bff", "#c9a3d9", "#ff7ad9", "#d9b8ff", "#b48cff", "#8f9bff", "#e0c8ff", "#ff9de6", "#c6ff3d", "#9bf07a", "#ff6b8b", "#c6ff3d"),
		},
		light: variant{
			bg: "#f6f1fc", fg: "#24163a",
			accents: []string{"#6b2fc0", "#4f7a00", "#b0217f", "#8a3fb8", "#3d4fc4", "#7a5a8f"},
			code:    codeSeeds("#6b2fc0", "#4f7a00", "#b0217f", "#7d6f92", "#8a3fb8", "#3d4fc4", "#6a4f85", "#b0217f", "#8a3fb8", "#6b2fc0", "#3d4fc4", "#4e2f80", "#b0217f", "#4f7a00", "#2f7a3a", "#b3203f", "#6b2fc0"),
		},
	},
	{
		id: "synabun", name: "Synabun", collection: CollectionCore,
		stripes: []string{"#0a0f08", "#3b2414", "#6b4226", "#1f8f3a", "#39ff6a"},
		dark: variant{
			bg: "#050805", fg: "#d6ffd0",
			accents: []string{"#39ff6a", "#e0c070", "#c98a4b", "#a8e05f", "#7fe0c0", "#ff9f4a"},
			code:    codeSeeds("#39ff6a", "#e0c070", "#ff9f4a", "#7f9a7a", "#a8ff9a", "#c98a4b", "#8fd08a", "#ff9f4a", "#7fe0c0", "#39ff6a", "#c98a4b", "#b8f0b0", "#ffcf6a", "#e0c070", "#39ff6a", "#ff5f4a", "#39ff6a"),
		},
		light: variant{
			bg: "#f2efe6", fg: "#10180e",
			accents: []string{"#1a6b2a", "#6b4226", "#8a4a14", "#4a5f00", "#0f6b5a", "#5a3a20"},
			code:    codeSeeds("#1a6b2a", "#7a4a10", "#9a3d00", "#6a6a58", "#0f6b5a", "#6b4226", "#3a4a36", "#9a3d00", "#0f6b5a", "#1a6b2a", "#6b4226", "#24401f", "#8a4a14", "#7a4a10", "#1a6b2a", "#b3261e", "#1a6b2a"),
		},
	},
	{
		id: "zorbogorbo", name: "zorbogorbo", collection: CollectionCore,
		stripes: []string{"#c6ff00", "#ff4fd8", "#00f0ff", "#ffb000", "#6a00ff", "#3dff8f"},
		dark: variant{
			bg: "#10241f", fg: "#f0e6ff",
			accents: []string{"#ff4fd8", "#c6ff00", "#00f0ff", "#ffb000", "#b28cff", "#ff6a3d"},
			code:    codeSeeds("#ff4fd8", "#c6ff00", "#00f0ff", "#8fa39a", "#ffb000", "#b28cff", "#ff6a3d", "#00f0ff", "#ffb000", "#c6ff00", "#ff4fd8", "#9effe0", "#ff6a3d", "#ffe600", "#c6ff00", "#ff3d6e", "#ff4fd8"),
		},
		light: variant{
			bg: "#fff4d6", fg: "#2a0a3a",
			accents: []string{"#b0008f", "#4a7a00", "#006a8a", "#a34f00", "#5a2ad1", "#c2185b"},
			code:    codeSeeds("#b0008f", "#4a7a00", "#006a8a", "#7a6a70", "#a34f00", "#5a2ad1", "#c2185b", "#006a8a", "#a34f00", "#4a7a00", "#b0008f", "#1f5f5f", "#c2185b", "#7a6a00", "#3a7a00", "#c8102e", "#b0008f"),
		},
	},
	{
		id: "gittish-hubbles", name: "gittish hubbles", collection: CollectionCore,
		stripes: []string{"#9be9a8", "#40c463", "#30a14e", "#216e39"},
		dark: variant{
			bg: "#0d1117", fg: "#e6edf3",
			accents: []string{"#58a6ff", "#3fb950", "#d29922", "#f85149", "#bc8cff", "#db61a2"},
			code:    codeSeeds("#ff7b72", "#a5d6ff", "#79c0ff", "#8b949e", "#d2a8ff", "#ffa657", "#ff7b72", "#79c0ff", "#79c0ff", "#7ee787", "#79c0ff", "#79c0ff", "#7ee787", "#7ee787", "#7ee787", "#ffa198", "#58a6ff"),
		},
		light: variant{
			bg: "#ffffff", fg: "#1f2328",
			accents: []string{"#0969da", "#1a7f37", "#9a6700", "#cf222e", "#8250df", "#bf3989"},
			code:    codeSeeds("#cf222e", "#0a3069", "#0550ae", "#59636e", "#8250df", "#953800", "#cf222e", "#0550ae", "#0550ae", "#116329", "#0550ae", "#0550ae", "#116329", "#116329", "#116329", "#82071e", "#0550ae"),
		},
	},
	{
		id: "mac-guy", name: "Mac Guy", collection: CollectionCore,
		stripes: []string{"#0f3d1a", "#1f8f3a", "#3fdc66", "#9dffb5", "#ffb000"},
		dark: variant{
			bg: "#0a120b", fg: "#3fdc66",
			accents: []string{"#7dff9a", "#ffb000", "#b8f060", "#5fd7af", "#d0f5dc", "#ff6a3d"},
			code:    codeSeeds("#7dff9a", "#ffb000", "#ffc94d", "#3f8a55", "#d0f5dc", "#b8f060", "#8fe8a8", "#ffc94d", "#5fd7af", "#7dff9a", "#b8f060", "#c4ecd0", "#ff8a4d", "#ffb000", "#7dff9a", "#ff6a3d", "#9dffb5"),
			paint:   macGuyPaint([6]string{"#b0ffc4", "#5cff7f", "#a8e65a", "#5fd7af", "#e6f5b0", "#8fc49c"}, "#b6ffc8", "#ffb000", "#d0f5dc", "#46b066", "#2f7a44", "#ff6a3d", "#1d4a2a", "#3fdc66", "#061006", "#0f3a1c", "#b6ffc8", ""),
		},
		light: variant{
			bg: "#eef5e4", fg: "#1f5a2c",
			accents: []string{"#17602e", "#9a5a00", "#4f6b00", "#0f6b55", "#2f4a36", "#b23a12"},
			code:    codeSeeds("#17602e", "#8a5200", "#9a5a00", "#6a8a70", "#2f4a36", "#4f6b00", "#3a5a40", "#9a5a00", "#0f6b55", "#17602e", "#4f6b00", "#2c4a36", "#b23a12", "#8a5200", "#17602e", "#b23a12", "#0b4a1f"),
			paint:   macGuyPaint([6]string{"#0b4a1f", "#3d6e00", "#0f6b55", "#5a5a10", "#2c5f8a", "#6b4f2f"}, "#0b3a18", "#9a5a00", "#2c4a36", "#4a7a55", "#7a9a80", "#c0391b", "#bcdcae", "#1c4a26", "#eef5e4", "#cfe3c4", "#0b3a18", "#f8efd0"),
		},
	},
	{
		id: "solarized", name: "Solarized", collection: CollectionClassic,
		stripes: []string{"#b58900", "#cb4b16", "#dc322f", "#d33682", "#6c71c4", "#268bd2", "#2aa198", "#859900"},
		dark: variant{
			bg: "#002b36", fg: "#a3b1b1",
			accents: []string{"#268bd2", "#2aa198", "#859900", "#b58900", "#cb4b16", "#d33682"},
			code:    codeSeeds("#859900", "#2aa198", "#d33682", "#586e75", "#268bd2", "#b58900", "#859900", "#cb4b16", "#268bd2", "#268bd2", "#b58900", "#268bd2", "#dc322f", "#dc322f", "#859900", "#dc322f", "#268bd2"),
		},
		light: variant{
			bg: "#fdf6e3", fg: "#36505a",
			accents: []string{"#268bd2", "#2aa198", "#859900", "#b58900", "#cb4b16", "#d33682"},
			code:    codeSeeds("#859900", "#2aa198", "#d33682", "#93a1a1", "#268bd2", "#b58900", "#859900", "#cb4b16", "#268bd2", "#268bd2", "#b58900", "#268bd2", "#dc322f", "#dc322f", "#859900", "#dc322f", "#268bd2"),
		},
	},
}

func macGuyPaint(headings [6]string, strong, link, code, quote, checked, alarm, selection, bar, barInk, barMuted, mode, paper string) map[Role]paint {
	painted := map[Role]paint{
		MDHeading1: {fg: headings[0]}, MDHeading2: {fg: headings[1]}, MDHeading3: {fg: headings[2]},
		MDHeading4: {fg: headings[3]}, MDHeading5: {fg: headings[4]}, MDHeading6: {fg: headings[5]},
		MDBold: {fg: strong}, MDBoldItalic: {fg: strong}, MDTableHeader: {fg: headings[1]},
		MDLinkText: {fg: link}, MDWikilink: {fg: link}, MDTaskUnchecked: {fg: link},
		MDTaskChecked: {fg: checked}, MDTaskCheckedText: {fg: checked},
		MDInlineCode: {fg: code}, MDCodeBlock: {fg: code}, MDCodeInfo: {fg: code}, CodePlain: {fg: code}, CodeVariable: {fg: code},
		MDBlockquote: {fg: quote}, MDBlockquoteMarker: {fg: quote},
		MDWikilinkBroken: {fg: alarm}, DiagError: {fg: alarm, under: alarm}, DiagSpelling: {under: alarm}, GutterError: {fg: alarm},
		Selection: {bg: selection},
		StatusBar: {fg: barInk, bg: bar}, StatusMuted: {fg: barMuted, bg: bar},
		StatusMode: {fg: barInk, bg: mode}, StatusAccent: {fg: barInk, bg: link},
	}
	if paper != "" {
		painted[CurrentLine] = paint{bg: paper}
		painted[MDCodeBlock] = paint{fg: code, bg: paper}
	}
	return painted
}

func (l look) spec(dark bool) Spec {
	v, id, name := l.light, l.id+"-light", l.name+" Light"
	if dark {
		v, id, name = l.dark, l.id+"-dark", l.name+" Dark"
	}
	seeds := make(map[Role]Color, len(v.code))
	for r, h := range v.code {
		seeds[r] = MustHex(h)
	}
	var painted map[Role]Style
	if len(v.paint) > 0 {
		painted = make(map[Role]Style, len(v.paint))
		for r, p := range v.paint {
			painted[r] = p.style()
		}
	}
	return Spec{
		ID: id, Name: name, Family: l.id, Collection: l.collection, Dark: dark,
		Stripes: hexes(l.stripes...), Accents: hexes(v.accents...), ExactAccents: true,
		Background: MustHex(v.bg), Foreground: MustHex(v.fg), Seeds: seeds, Paint: painted,
	}
}

func CollectionOf(t *Theme) string {
	if t.Collection == "" {
		return CollectionMine
	}
	return t.Collection
}

type Group struct {
	Collection string
	Themes     []*Theme
}

func Grouped(themes []*Theme) []Group {
	index := map[string]int{}
	var groups []Group
	for _, c := range collectionOrder {
		index[c] = len(groups)
		groups = append(groups, Group{Collection: c})
	}
	for _, t := range themes {
		c := CollectionOf(t)
		i, ok := index[c]
		if !ok {
			i = len(groups)
			index[c] = i
			groups = append(groups, Group{Collection: c})
		}
		groups[i].Themes = append(groups[i].Themes, t)
	}
	out := groups[:0]
	for _, g := range groups {
		if len(g.Themes) > 0 {
			out = append(out, g)
		}
	}
	return out
}
