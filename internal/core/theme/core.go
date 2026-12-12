package theme

const (
	CollectionCore          = "Core"
	CollectionAnimated      = "Animated"
	CollectionPride         = "Pride"
	CollectionClassic       = "Classic"
	CollectionAccessibility = "Accessibility"
	CollectionMine          = "My themes"
)

var collectionOrder = []string{CollectionCore, CollectionAnimated, CollectionPride, CollectionClassic, CollectionAccessibility, CollectionMine}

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
	id, name     string
	collection   string
	highContrast bool
	stripes      []string
	dark         variant
	light        variant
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
			bg: "#f4efe2", fg: "#1f2a33",
			accents: []string{"#b5470f", "#2a6496", "#4f6f22", "#86670f", "#1d7085", "#4a5560"},
			code:    codeSeeds("#b5470f", "#4f6f22", "#86670f", "#6a7680", "#2a6496", "#1d7085", "#4a5560", "#86670f", "#1d7085", "#b5470f", "#86670f", "#34505f", "#b53a1a", "#4f6f22", "#4f6f22", "#b53a1a", "#b5470f"),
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
			bg: "#eef5e4", fg: "#1a5026",
			accents: []string{"#17602e", "#9a5a00", "#4f6b00", "#0f6b55", "#2f4a36", "#b23a12"},
			code:    codeSeeds("#17602e", "#8a5200", "#9a5a00", "#6a8a70", "#2f4a36", "#4f6b00", "#3a5a40", "#9a5a00", "#0f6b55", "#17602e", "#4f6b00", "#2c4a36", "#b23a12", "#8a5200", "#17602e", "#b23a12", "#0b4a1f"),
			paint:   macGuyPaint([6]string{"#0b4a1f", "#3d6e00", "#0f6b55", "#5a5a10", "#2c5f8a", "#6b4f2f"}, "#0b3a18", "#9a5a00", "#2c4a36", "#4a7a55", "#7a9a80", "#c0391b", "#bcdcae", "#1c4a26", "#eef5e4", "#cfe3c4", "#0b3a18", "#f8efd0"),
		},
	},
	{
		id: "dadfuture", name: "Dadfuture", collection: CollectionCore,
		stripes: []string{"#ff6ad5", "#c774e8", "#ad8cff", "#8795e8", "#5ce1e6", "#ffad66"},
		dark: variant{
			bg: "#140d24", fg: "#f3e8ff",
			accents: []string{"#ff6ad5", "#5ce1e6", "#ffad66", "#c774e8", "#7affc8", "#ffe066"},
			code:    codeSeeds("#ff6ad5", "#5ce1e6", "#ffad66", "#9685b8", "#c774e8", "#7affc8", "#ff85b3", "#ffad66", "#5ce1e6", "#ff6ad5", "#c774e8", "#87b5ff", "#ffe066", "#7affc8", "#7affc8", "#ff5c7a", "#ff6ad5"),
		},
		light: variant{
			bg: "#f4e8f8", fg: "#2a163b",
			accents: []string{"#b5179e", "#006e80", "#b84500", "#642ca9", "#0f7a58", "#8c5c00"},
			code:    codeSeeds("#b5179e", "#006e80", "#b84500", "#765d8a", "#642ca9", "#0f7a58", "#a82470", "#b84500", "#006e80", "#b5179e", "#642ca9", "#2a4db8", "#8c5c00", "#0f7a58", "#0f7a58", "#c21848", "#b5179e"),
		},
	},
	{
		id: "omgpixels", name: "OMGPixels", collection: CollectionCore,
		stripes: []string{"#ff2e4c", "#ff8800", "#ffdd00", "#2eff7b", "#2ea8ff", "#ff44cc"},
		dark: variant{
			bg: "#070b1a", fg: "#eef4ff",
			accents: []string{"#ffdd00", "#2ea8ff", "#ff2e4c", "#2eff7b", "#ff44cc", "#ff8800"},
			code:    codeSeeds("#ff2e4c", "#2eff7b", "#ff8800", "#7c8cb5", "#2ea8ff", "#ffdd00", "#ff44cc", "#ff8800", "#2ea8ff", "#ffdd00", "#ff44cc", "#6ec2ff", "#ff8800", "#2eff7b", "#2eff7b", "#ff2e4c", "#ffdd00"),
		},
		light: variant{
			bg: "#fff9e8", fg: "#121830",
			accents: []string{"#0052b8", "#c41230", "#007530", "#a65500", "#991480", "#006b7a"},
			code:    codeSeeds("#c41230", "#007530", "#a65500", "#616882", "#0052b8", "#8a5a00", "#991480", "#a65500", "#0052b8", "#8a5a00", "#991480", "#006b7a", "#a65500", "#007530", "#007530", "#c41230", "#0052b8"),
		},
	},
	{
		id: "aquateam", name: "Aquateam", collection: CollectionCore,
		stripes: []string{"#04111d", "#0b3c5d", "#1d7874", "#38f2e6", "#66e6a8", "#ff6fa5"},
		dark: variant{
			bg: "#04111d", fg: "#dcf4f8",
			accents: []string{"#38f2e6", "#ff6fa5", "#ffd15c", "#66e6a8", "#70b5ff", "#c49bff"},
			code:    codeSeeds("#38f2e6", "#66e6a8", "#ffd15c", "#6e96a8", "#70b5ff", "#ff6fa5", "#8ce8ff", "#ffd15c", "#38f2e6", "#ff6fa5", "#c49bff", "#80d4ff", "#ffb366", "#66e6a8", "#66e6a8", "#ff6b7a", "#38f2e6"),
		},
		light: variant{
			bg: "#dff4f7", fg: "#0b2838",
			accents: []string{"#c42855", "#006870", "#995c00", "#14704c", "#1a4f99", "#6e3499"},
			code:    codeSeeds("#1a4f99", "#006870", "#995c00", "#4b6f7d", "#c42855", "#14704c", "#005c7a", "#995c00", "#1a4f99", "#c42855", "#6e3499", "#1d5f80", "#a84600", "#14704c", "#14704c", "#bd2038", "#c42855"),
		},
	},
	{
		id: "mmmm", name: "Mmmm", collection: CollectionCore,
		stripes: []string{"#4f772d", "#90a955", "#d9ed92", "#f5a3b7", "#f2d06b"},
		dark: variant{
			bg: "#151c14", fg: "#e8f0df",
			accents: []string{"#a3db6b", "#f5a3b7", "#f2d06b", "#82d4c8", "#e8877a", "#c9a8e6"},
			code:    codeSeeds("#a3db6b", "#f2d06b", "#f5a3b7", "#889982", "#82d4c8", "#e8877a", "#c2d6a0", "#f5a3b7", "#82d4c8", "#a3db6b", "#c9a8e6", "#b8e094", "#e8877a", "#f2d06b", "#a3db6b", "#f07a7a", "#a3db6b"),
		},
		light: variant{
			bg: "#edf3e4", fg: "#1f2e1c",
			accents: []string{"#2e6e1e", "#b0305a", "#855c00", "#146b60", "#9e3528", "#6b3e99"},
			code:    codeSeeds("#2e6e1e", "#855c00", "#b0305a", "#5c6e58", "#146b60", "#9e3528", "#446638", "#b0305a", "#146b60", "#2e6e1e", "#6b3e99", "#2a5c32", "#9e3528", "#855c00", "#2e6e1e", "#b82838", "#2e6e1e"),
		},
	},
	{
		id: "not-for-moths", name: "Not for Moths", collection: CollectionCore,
		stripes: []string{"#ff4785", "#ff7a29", "#ffcf40", "#d97aff", "#6a1b9a"},
		dark: variant{
			bg: "#1c0b14", fg: "#fbe8f0",
			accents: []string{"#ff7a29", "#ff4785", "#ffcf40", "#d97aff", "#ff9e7a", "#66e0c2"},
			code:    codeSeeds("#ff4785", "#ffcf40", "#d97aff", "#a87e92", "#ff7a29", "#66e0c2", "#ff9e7a", "#d97aff", "#ff7a29", "#ff4785", "#ff9e7a", "#f0a6ff", "#ffcf40", "#66e0c2", "#66e0c2", "#ff4d6a", "#ff7a29"),
		},
		light: variant{
			bg: "#fdf0e2", fg: "#2b1218",
			accents: []string{"#b83d00", "#a81454", "#855b00", "#6b2894", "#b52638", "#0d6e58"},
			code:    codeSeeds("#a81454", "#855b00", "#6b2894", "#7d5d63", "#b83d00", "#0d6e58", "#9e3418", "#6b2894", "#b83d00", "#a81454", "#9e3418", "#7a2a6b", "#855b00", "#0d6e58", "#0d6e58", "#bd182e", "#b83d00"),
		},
	},
	{
		id: "lizard-mage", name: "Lizard Mage", collection: CollectionCore,
		stripes: []string{"#1b204a", "#4e54c8", "#c48cff", "#f2c94c", "#4ce6a0"},
		dark: variant{
			bg: "#0e1024", fg: "#eae8f7",
			accents: []string{"#f2c94c", "#c48cff", "#4ce6a0", "#66b2ff", "#ff7597", "#e8b070"},
			code:    codeSeeds("#c48cff", "#4ce6a0", "#f2c94c", "#8388b0", "#66b2ff", "#e8b070", "#a3b5ff", "#f2c94c", "#66b2ff", "#c48cff", "#e8b070", "#99ccff", "#ff7597", "#4ce6a0", "#4ce6a0", "#ff6680", "#f2c94c"),
		},
		light: variant{
			bg: "#f6eedc", fg: "#1d2042",
			accents: []string{"#855800", "#6b2ca8", "#147047", "#1d4ea8", "#a81d48", "#994c14"},
			code:    codeSeeds("#6b2ca8", "#147047", "#855800", "#636685", "#1d4ea8", "#994c14", "#3d4685", "#855800", "#1d4ea8", "#6b2ca8", "#994c14", "#284c8f", "#a81d48", "#147047", "#147047", "#b51835", "#855800"),
		},
	},
	{
		id: "stawburrymalk", name: "Stawburrymalk", collection: CollectionCore,
		stripes: []string{"#ff5c8a", "#ff85b3", "#ffb8d1", "#fff0f5", "#8ee0a8"},
		dark: variant{
			bg: "#1f1018", fg: "#fcebf2",
			accents: []string{"#ff85b3", "#8ee0a8", "#8cb4ff", "#ffb870", "#d49eff", "#ff6680"},
			code:    codeSeeds("#ff85b3", "#8ee0a8", "#ffb870", "#ad8598", "#8cb4ff", "#d49eff", "#ffa3c4", "#ffb870", "#8cb4ff", "#ff85b3", "#d49eff", "#a8c7ff", "#ff6680", "#8ee0a8", "#8ee0a8", "#ff5c77", "#ff85b3"),
		},
		light: variant{
			bg: "#ffeef4", fg: "#381728",
			accents: []string{"#b81d5c", "#177048", "#1d52a8", "#9c4800", "#752899", "#a81c38"},
			code:    codeSeeds("#b81d5c", "#177048", "#9c4800", "#825c6e", "#1d52a8", "#752899", "#9e295c", "#9c4800", "#1d52a8", "#b81d5c", "#752899", "#2c4c8f", "#a81c38", "#177048", "#177048", "#bd1535", "#b81d5c"),
		},
	},
	{
		id: "girl-from-arazona", name: "girl from arazona", collection: CollectionCore,
		stripes: []string{"#c44536", "#ff8a5c", "#ffd166", "#45dfd0", "#2a9d8f"},
		dark: variant{
			bg: "#1c1210", fg: "#f5e9de",
			accents: []string{"#45dfd0", "#ff8a5c", "#ffd166", "#ff75a0", "#8fd488", "#8ab4ff"},
			code:    codeSeeds("#ff8a5c", "#ffd166", "#ff75a0", "#a38d82", "#45dfd0", "#8fd488", "#f0b08a", "#ff75a0", "#45dfd0", "#ff8a5c", "#8fd488", "#7ce6db", "#ffd166", "#8fd488", "#8fd488", "#ff6666", "#45dfd0"),
		},
		light: variant{
			bg: "#f7ead9", fg: "#2e1d16",
			accents: []string{"#006965", "#b03914", "#8a5a00", "#a31c55", "#2d6b30", "#225299"},
			code:    codeSeeds("#b03914", "#8a5a00", "#a31c55", "#7a6459", "#006965", "#2d6b30", "#994828", "#a31c55", "#006965", "#b03914", "#2d6b30", "#0c5c63", "#8a5a00", "#2d6b30", "#2d6b30", "#b81d2c", "#006965"),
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
	{
		id: "gruvbox", name: "Gruvbox", collection: CollectionClassic,
		stripes: []string{"#cc241d", "#d65d0e", "#d79921", "#98971a", "#689d6a", "#458588", "#b16286"},
		dark: variant{
			bg: "#282828", fg: "#ebdbb2",
			accents: []string{"#fb4934", "#b8bb26", "#fabd2f", "#83a598", "#d3869b", "#8ec07c"},
			code:    codeSeeds("#fb4934", "#b8bb26", "#d3869b", "#928374", "#8ec07c", "#fabd2f", "#fe8019", "#d3869b", "#83a598", "#fb4934", "#fabd2f", "#83a598", "#fe8019", "#b8bb26", "#b8bb26", "#fb4934", "#fabd2f"),
		},
		light: variant{
			bg: "#fbf1c7", fg: "#3c3836",
			accents: []string{"#9d0006", "#79740e", "#b57614", "#076678", "#8f3f71", "#427b58"},
			code:    codeSeeds("#9d0006", "#79740e", "#8f3f71", "#7c6f64", "#427b58", "#b57614", "#af3a03", "#8f3f71", "#076678", "#9d0006", "#b57614", "#076678", "#af3a03", "#79740e", "#79740e", "#9d0006", "#b57614"),
		},
	},
	{
		id: "nord", name: "Nord", collection: CollectionClassic,
		stripes: []string{"#5e81ac", "#81a1c1", "#88c0d0", "#8fbcbb", "#a3be8c", "#ebcb8b", "#bf616a"},
		dark: variant{
			bg: "#2e3440", fg: "#eceff4",
			accents: []string{"#88c0d0", "#81a1c1", "#a3be8c", "#ebcb8b", "#b48ead", "#d08770"},
			code:    codeSeeds("#81a1c1", "#a3be8c", "#b48ead", "#7b88a1", "#88c0d0", "#8fbcbb", "#81a1c1", "#b48ead", "#88c0d0", "#81a1c1", "#8fbcbb", "#88c0d0", "#ebcb8b", "#ebcb8b", "#a3be8c", "#bf616a", "#88c0d0"),
		},
		light: variant{
			bg: "#e5e9f0", fg: "#2e3440",
			accents: []string{"#2e5e8a", "#1d6b7a", "#4f7339", "#8c6200", "#7a4873", "#a64628"},
			code:    codeSeeds("#2e5e8a", "#4f7339", "#7a4873", "#5c677d", "#1d6b7a", "#266b69", "#2e5e8a", "#7a4873", "#1d6b7a", "#2e5e8a", "#266b69", "#1d6b7a", "#8c6200", "#8c6200", "#4f7339", "#a3333d", "#2e5e8a"),
		},
	},
	{
		id: "dracula", name: "Dracula", collection: CollectionClassic,
		stripes: []string{"#bd93f9", "#ff79c6", "#8be9fd", "#50fa7b", "#f1fa8c", "#ffb86c"},
		dark: variant{
			bg: "#282a36", fg: "#f8f8f2",
			accents: []string{"#bd93f9", "#ff79c6", "#8be9fd", "#50fa7b", "#f1fa8c", "#ffb86c"},
			code:    codeSeeds("#ff79c6", "#f1fa8c", "#bd93f9", "#8293c4", "#50fa7b", "#8be9fd", "#ff79c6", "#bd93f9", "#8be9fd", "#ff79c6", "#50fa7b", "#8be9fd", "#ffb86c", "#ff5555", "#50fa7b", "#ff5555", "#bd93f9"),
		},
		light: variant{
			bg: "#fffbeb", fg: "#1f1f1f",
			accents: []string{"#644ac9", "#a3144d", "#036a96", "#14710a", "#846e15", "#a34d14"},
			code:    codeSeeds("#a3144d", "#846e15", "#644ac9", "#6c664b", "#14710a", "#036a96", "#a3144d", "#644ac9", "#036a96", "#a3144d", "#14710a", "#036a96", "#a34d14", "#cb3a2a", "#14710a", "#cb3a2a", "#644ac9"),
		},
	},
	{
		id: "monokai", name: "Monokai", collection: CollectionClassic,
		stripes: []string{"#f92672", "#fd971f", "#e6db74", "#a6e22e", "#66d9ef", "#ae81ff"},
		dark: variant{
			bg: "#272822", fg: "#f8f8f2",
			accents: []string{"#f92672", "#a6e22e", "#66d9ef", "#e6db74", "#ae81ff", "#fd971f"},
			code:    codeSeeds("#f92672", "#e6db74", "#ae81ff", "#96907a", "#a6e22e", "#66d9ef", "#f92672", "#ae81ff", "#66d9ef", "#f92672", "#a6e22e", "#66d9ef", "#fd971f", "#e6db74", "#a6e22e", "#f92672", "#66d9ef"),
		},
		light: variant{
			bg: "#f5f5f0", fg: "#272822",
			accents: []string{"#006e82", "#4c7a00", "#c41655", "#995c00", "#6e3cc4", "#ad4f00"},
			code:    codeSeeds("#006e82", "#995c00", "#6e3cc4", "#6e6b5e", "#4c7a00", "#c41655", "#006e82", "#6e3cc4", "#4c7a00", "#c41655", "#4c7a00", "#006e82", "#ad4f00", "#995c00", "#4c7a00", "#c41655", "#006e82"),
		},
	},
	{
		id: "one", name: "One", collection: CollectionClassic,
		stripes: []string{"#61afef", "#c678dd", "#98c379", "#e5c07b", "#e06c75", "#56b6c2"},
		dark: variant{
			bg: "#282c34", fg: "#abb2bf",
			accents: []string{"#61afef", "#c678dd", "#98c379", "#e5c07b", "#e06c75", "#56b6c2"},
			code:    codeSeeds("#c678dd", "#98c379", "#d19a66", "#7f848e", "#61afef", "#e5c07b", "#56b6c2", "#d19a66", "#e5c07b", "#e06c75", "#d19a66", "#e06c75", "#56b6c2", "#56b6c2", "#98c379", "#e06c75", "#e06c75"),
		},
		light: variant{
			bg: "#fafafa", fg: "#383a42",
			accents: []string{"#4078f2", "#a626a4", "#50a14f", "#986801", "#e45649", "#0184bc"},
			code:    codeSeeds("#a626a4", "#50a14f", "#986801", "#696c77", "#4078f2", "#c18401", "#0184bc", "#986801", "#c18401", "#e45649", "#986801", "#e45649", "#0184bc", "#0184bc", "#50a14f", "#e45649", "#e45649"),
		},
	},
	{
		id: "rose-pine", name: "Rosé Pine", collection: CollectionClassic,
		stripes: []string{"#eb6f92", "#f6c177", "#ebbcba", "#31748f", "#9ccfd8", "#c4a7e7"},
		dark: variant{
			bg: "#191724", fg: "#e0def4",
			accents: []string{"#eb6f92", "#9ccfd8", "#f6c177", "#c4a7e7", "#ebbcba", "#31748f"},
			code:    codeSeeds("#31748f", "#f6c177", "#eb6f92", "#908caa", "#ebbcba", "#9ccfd8", "#908caa", "#eb6f92", "#ebbcba", "#9ccfd8", "#c4a7e7", "#9ccfd8", "#eb6f92", "#f6c177", "#9ccfd8", "#eb6f92", "#c4a7e7"),
		},
		light: variant{
			bg: "#faf4ed", fg: "#575279",
			accents: []string{"#b4637a", "#286983", "#ea9d34", "#907aa9", "#d7827e", "#56949f"},
			code:    codeSeeds("#286983", "#ea9d34", "#b4637a", "#797593", "#d7827e", "#56949f", "#797593", "#b4637a", "#d7827e", "#56949f", "#907aa9", "#56949f", "#b4637a", "#ea9d34", "#56949f", "#b4637a", "#907aa9"),
		},
	},
	{
		id: "everforest", name: "Everforest", collection: CollectionClassic,
		stripes: []string{"#a7c080", "#83c092", "#7fbbb3", "#dbbc7f", "#e69875", "#e67e80", "#d699b6"},
		dark: variant{
			bg: "#2d353b", fg: "#d3c6aa",
			accents: []string{"#a7c080", "#7fbbb3", "#dbbc7f", "#e69875", "#d699b6", "#83c092"},
			code:    codeSeeds("#e67e80", "#83c092", "#d699b6", "#859289", "#a7c080", "#dbbc7f", "#e69875", "#d699b6", "#7fbbb3", "#e69875", "#dbbc7f", "#7fbbb3", "#a7c080", "#a7c080", "#a7c080", "#e67e80", "#a7c080"),
		},
		light: variant{
			bg: "#fdf6e3", fg: "#5c6a72",
			accents: []string{"#5a7a22", "#2a726a", "#8f6700", "#b0531f", "#99486f", "#357a4f"},
			code:    codeSeeds("#c43b3e", "#357a4f", "#99486f", "#708079", "#5a7a22", "#8f6700", "#b0531f", "#99486f", "#2a726a", "#b0531f", "#8f6700", "#2a726a", "#5a7a22", "#5a7a22", "#5a7a22", "#c43b3e", "#5a7a22"),
		},
	},
	{
		id: "high-contrast-warm", name: "High Contrast Warm", collection: CollectionAccessibility, highContrast: true,
		stripes: []string{"#ffd866", "#78dce8", "#a9dc76", "#ff9e64", "#f7a8e0", "#c3b1ff"},
		dark: variant{
			bg: "#12100e", fg: "#f7f0e0",
			accents: []string{"#ffd866", "#78dce8", "#a9dc76", "#ff9e64", "#f7a8e0", "#c3b1ff"},
			code:    codeSeeds("#ffd866", "#a9dc76", "#f7a8e0", "#c8bfb0", "#78dce8", "#ff9e64", "#c3b1ff", "#f7a8e0", "#78dce8", "#ffd866", "#ff9e64", "#78dce8", "#ff9e64", "#a9dc76", "#a9dc76", "#ff8a8a", "#ffd866"),
		},
		light: variant{
			bg: "#f8f2e4", fg: "#14100c",
			accents: []string{"#7a4500", "#004d66", "#1d5c00", "#8a2600", "#7a1466", "#3a2499"},
			code:    codeSeeds("#7a4500", "#1d5c00", "#7a1466", "#4a4338", "#004d66", "#8a2600", "#3a2499", "#7a1466", "#004d66", "#7a4500", "#8a2600", "#004d66", "#8a2600", "#1d5c00", "#1d5c00", "#990022", "#7a4500"),
		},
	},
	{
		id: "okabe-ito", name: "Okabe-Ito", collection: CollectionAccessibility,
		stripes: []string{"#e69f00", "#56b4e9", "#009e73", "#f0e442", "#0072b2", "#d55e00", "#cc79a7"},
		dark: variant{
			bg: "#111419", fg: "#f0f3f7",
			accents: []string{"#56b4e9", "#e69f00", "#00b887", "#f0e442", "#e08eb8", "#ff8533"},
			code:    codeSeeds("#56b4e9", "#00b887", "#e08eb8", "#9aa5b4", "#e69f00", "#f0e442", "#ff8533", "#e08eb8", "#56b4e9", "#56b4e9", "#f0e442", "#56b4e9", "#ff8533", "#e69f00", "#00b887", "#ff8533", "#56b4e9"),
		},
		light: variant{
			bg: "#fafaf7", fg: "#14181f",
			accents: []string{"#005a8d", "#996600", "#006e50", "#b34b00", "#993d70", "#0072b2"},
			code:    codeSeeds("#005a8d", "#006e50", "#993d70", "#56606e", "#996600", "#b34b00", "#0072b2", "#993d70", "#005a8d", "#005a8d", "#b34b00", "#005a8d", "#b34b00", "#996600", "#006e50", "#b34b00", "#005a8d"),
		},
	},
	{
		id: "red-green-safe", name: "Red-Green Safe", collection: CollectionAccessibility, highContrast: true,
		stripes: []string{"#56b4e9", "#ffd166", "#9ec5ff", "#ffaa44", "#d6b4ff", "#88e6ff"},
		dark: variant{
			bg: "#090d14", fg: "#f5f8ff",
			accents: []string{"#70c8ff", "#ffd466", "#c8b6ff", "#ffad52", "#9ce6ff", "#ffe999"},
			code:    codeSeeds("#70c8ff", "#ffd466", "#c8b6ff", "#b0bdd0", "#9ce6ff", "#ffad52", "#ffe999", "#c8b6ff", "#9ce6ff", "#70c8ff", "#ffad52", "#9ce6ff", "#ffad52", "#ffd466", "#70c8ff", "#ffad52", "#70c8ff"),
		},
		light: variant{
			bg: "#ffffff", fg: "#0a0e17",
			accents: []string{"#004799", "#804d00", "#4b2699", "#943b00", "#005975", "#1c3373"},
			code:    codeSeeds("#004799", "#804d00", "#4b2699", "#444c5c", "#005975", "#943b00", "#1c3373", "#4b2699", "#005975", "#004799", "#943b00", "#005975", "#943b00", "#804d00", "#004799", "#943b00", "#004799"),
		},
	},
	{
		id: "tritanopia-safe", name: "Tritanopia Safe", collection: CollectionAccessibility, highContrast: true,
		stripes: []string{"#ff6b8b", "#5ce1e6", "#ff99b8", "#7cf0d4", "#ff8577", "#b8f2ff"},
		dark: variant{
			bg: "#0b0e10", fg: "#f5f7f8",
			accents: []string{"#ff7a99", "#5ce6eb", "#88f2d8", "#ff9b85", "#ffb3c6", "#a8e6ff"},
			code:    codeSeeds("#ff7a99", "#88f2d8", "#ffb3c6", "#b2bfc2", "#5ce6eb", "#ff9b85", "#a8e6ff", "#ffb3c6", "#5ce6eb", "#ff7a99", "#ff9b85", "#5ce6eb", "#ff9b85", "#88f2d8", "#5ce6eb", "#ff7a99", "#ff7a99"),
		},
		light: variant{
			bg: "#ffffff", fg: "#0c1012",
			accents: []string{"#9e0039", "#005c66", "#006150", "#9e2a1c", "#7a144b", "#144d5c"},
			code:    codeSeeds("#9e0039", "#006150", "#7a144b", "#455255", "#005c66", "#9e2a1c", "#144d5c", "#7a144b", "#005c66", "#9e0039", "#9e2a1c", "#005c66", "#9e2a1c", "#006150", "#005c66", "#9e0039", "#9e0039"),
		},
	},
	{
		id: "low-glare", name: "Low Glare", collection: CollectionAccessibility,
		stripes: []string{"#c7b89c", "#6f8f72", "#5e859c", "#b5855c", "#8f759c", "#a38d58"},
		dark: variant{
			bg: "#23211e", fg: "#dfd8c8",
			accents: []string{"#8eb8cc", "#a3bf8a", "#d9b07e", "#bfa3cf", "#d49a89", "#8fbfad"},
			code:    codeSeeds("#8eb8cc", "#a3bf8a", "#bfa3cf", "#9c9484", "#d9b07e", "#8fbfad", "#d49a89", "#bfa3cf", "#8eb8cc", "#8eb8cc", "#8fbfad", "#8eb8cc", "#d49a89", "#a3bf8a", "#a3bf8a", "#d49a89", "#8eb8cc"),
		},
		light: variant{
			bg: "#f2ead7", fg: "#2b2722",
			accents: []string{"#285a73", "#3a6332", "#7a4e1d", "#5e3d73", "#853b2b", "#266153"},
			code:    codeSeeds("#285a73", "#3a6332", "#5e3d73", "#696154", "#7a4e1d", "#266153", "#853b2b", "#5e3d73", "#285a73", "#285a73", "#266153", "#285a73", "#853b2b", "#3a6332", "#3a6332", "#853b2b", "#285a73"),
		},
	},
	{
		id: "monochrome", name: "Monochrome", collection: CollectionAccessibility,
		stripes: []string{"#ffffff", "#d9d9d9", "#b3b3b3", "#8c8c8c", "#4d4d4d", "#000000"},
		dark: variant{
			bg: "#101010", fg: "#f5f5f5",
			accents: []string{"#ffffff", "#e8e8e8", "#d0d0d0", "#b8b8b8", "#a0a0a0", "#8a8a8a"},
			code:    codeSeeds("#ffffff", "#b8b8b8", "#e8e8e8", "#a0a0a0", "#d0d0d0", "#b8b8b8", "#e8e8e8", "#d0d0d0", "#e8e8e8", "#ffffff", "#d0d0d0", "#e8e8e8", "#b8b8b8", "#d0d0d0", "#e8e8e8", "#b8b8b8", "#ffffff"),
			paint:   map[Role]paint{Selection: {bg: "#262626"}},
		},
		light: variant{
			bg: "#ffffff", fg: "#101010",
			accents: []string{"#000000", "#1f1f1f", "#383838", "#505050", "#666666", "#2c2c2c"},
			code:    codeSeeds("#000000", "#383838", "#1f1f1f", "#505050", "#141414", "#2c2c2c", "#1f1f1f", "#2c2c2c", "#141414", "#000000", "#2c2c2c", "#1f1f1f", "#383838", "#2c2c2c", "#141414", "#444444", "#000000"),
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
		ID: id, Name: name, Family: l.id, Collection: l.collection, Dark: dark, HighContrast: l.highContrast,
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
