package texmath

var greek = map[string]string{
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ϵ", "varepsilon": "ε",
	"zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ", "iota": "ι", "kappa": "κ", "varkappa": "ϰ",
	"lambda": "λ", "mu": "μ", "nu": "ν", "xi": "ξ", "omicron": "ο", "pi": "π", "varpi": "ϖ",
	"rho": "ρ", "varrho": "ϱ", "sigma": "σ", "varsigma": "ς", "tau": "τ", "upsilon": "υ",
	"phi": "ϕ", "varphi": "φ", "chi": "χ", "psi": "ψ", "omega": "ω", "digamma": "ϝ",
}

var upperGreek = map[string]string{
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ", "Pi": "Π",
	"Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
}

var identifiers = map[string]string{
	"infty": "∞", "partial": "∂", "nabla": "∇", "emptyset": "∅", "varnothing": "∅",
	"hbar": "ℏ", "hslash": "ℏ", "ell": "ℓ", "aleph": "ℵ", "beth": "ℶ", "gimel": "ℷ",
	"Re": "ℜ", "Im": "ℑ", "wp": "℘", "top": "⊤", "bot": "⊥", "angle": "∠", "measuredangle": "∡",
	"triangle": "△", "prime": "′", "degree": "°", "imath": "ı", "jmath": "ȷ", "complement": "∁",
	"clubsuit": "♣", "diamondsuit": "♢", "heartsuit": "♡", "spadesuit": "♠", "flat": "♭",
	"sharp": "♯", "natural": "♮", "checkmark": "✓", "square": "□", "Box": "□", "blacksquare": "■",
	"surd": "√", "S": "§", "P": "¶", "eth": "ð", "mho": "℧", "Finv": "Ⅎ", "diamond": "⋄",
}

var operators = map[string]string{
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "ne": "≠", "neq": "≠", "approx": "≈",
	"equiv": "≡", "sim": "∼", "simeq": "≃", "cong": "≅", "propto": "∝", "pm": "±", "mp": "∓",
	"times": "×", "div": "÷", "cdot": "⋅", "cdotp": "⋅", "ast": "∗", "star": "⋆", "circ": "∘",
	"bullet": "∙", "oplus": "⊕", "ominus": "⊖", "otimes": "⊗", "oslash": "⊘", "odot": "⊙",
	"cap": "∩", "cup": "∪", "sqcap": "⊓", "sqcup": "⊔", "uplus": "⊎", "setminus": "∖",
	"smallsetminus": "∖", "backslash": "∖", "wedge": "∧", "land": "∧", "vee": "∨", "lor": "∨",
	"neg": "¬", "lnot": "¬", "in": "∈", "notin": "∉", "ni": "∋", "owns": "∋", "subset": "⊂",
	"supset": "⊃", "subseteq": "⊆", "supseteq": "⊇", "subsetneq": "⊊", "supsetneq": "⊋",
	"sqsubseteq": "⊑", "sqsupseteq": "⊒", "forall": "∀", "exists": "∃", "nexists": "∄",
	"to": "→", "rightarrow": "→", "leftarrow": "←", "gets": "←", "leftrightarrow": "↔",
	"Rightarrow": "⇒", "Leftarrow": "⇐", "Leftrightarrow": "⇔", "iff": "⟺", "implies": "⟹",
	"impliedby": "⟸", "mapsto": "↦", "longrightarrow": "⟶", "longleftarrow": "⟵",
	"longleftrightarrow": "⟷", "Longrightarrow": "⟹", "Longleftarrow": "⟸",
	"Longleftrightarrow": "⟺", "longmapsto": "⟼", "uparrow": "↑", "downarrow": "↓",
	"updownarrow": "↕", "Uparrow": "⇑", "Downarrow": "⇓", "hookrightarrow": "↪",
	"hookleftarrow": "↩", "nearrow": "↗", "searrow": "↘", "nwarrow": "↖", "swarrow": "↙",
	"rightleftharpoons": "⇌", "leftrightarrows": "⇆", "rightharpoonup": "⇀", "leadsto": "⇝",
	"ll": "≪", "gg": "≫", "prec": "≺", "succ": "≻", "preceq": "⪯", "succeq": "⪰", "perp": "⊥",
	"parallel": "∥", "nparallel": "∦", "mid": "∣", "nmid": "∤", "vdash": "⊢", "dashv": "⊣",
	"models": "⊨", "leqslant": "⩽", "geqslant": "⩾", "lesssim": "≲", "gtrsim": "≳",
	"doteq": "≐", "triangleq": "≜", "coloneqq": "≔", "colon": ":", "ldots": "…", "dots": "…",
	"dotsc": "…", "dotsb": "⋯", "cdots": "⋯", "vdots": "⋮", "ddots": "⋱", "dagger": "†",
	"ddagger": "‡", "dag": "†", "ddag": "‡", "wr": "≀", "amalg": "⨿", "triangleleft": "◃",
	"triangleright": "▹", "lhd": "⊲", "rhd": "⊳", "unlhd": "⊴", "unrhd": "⊵", "bowtie": "⋈",
	"therefore": "∴", "because": "∵", "lt": "<", "gt": ">", "nleq": "≰", "ngeq": "≱",
	"asymp": "≍", "bigtriangleup": "△", "bigtriangledown": "▽", "bigcirc": "◯", "cdotc": "⋅",
	"#": "#", "%": "%", "&": "&", "$": "$", "_": "_",
}

var delimiters = map[string]string{
	"{": "{", "}": "}", "lbrace": "{", "rbrace": "}", "langle": "⟨", "rangle": "⟩",
	"lfloor": "⌊", "rfloor": "⌋", "lceil": "⌈", "rceil": "⌉", "lvert": "|", "rvert": "|",
	"vert": "|", "|": "‖", "Vert": "‖", "lVert": "‖", "rVert": "‖", "lbrack": "[", "rbrack": "]",
	"backslash": "∖", "uparrow": "↑", "downarrow": "↓", "updownarrow": "↕", "Uparrow": "⇑",
	"Downarrow": "⇓", "lgroup": "⟮", "rgroup": "⟯", "ulcorner": "⌜", "urcorner": "⌝",
}

var plainDelimiters = map[string]bool{
	"(": true, ")": true, "[": true, "]": true, "{": true, "}": true, "|": true, "‖": true,
	"⟨": true, "⟩": true, "⌊": true, "⌋": true, "⌈": true, "⌉": true,
}

var negated = map[string]string{
	"=": "≠", "<": "≮", ">": "≯", "≤": "≰", "≥": "≱", "∈": "∉", "∋": "∌", "⊂": "⊄", "⊃": "⊅",
	"⊆": "⊈", "⊇": "⊉", "≡": "≢", "∼": "≁", "≈": "≉", "≃": "≄", "≅": "≇", "∃": "∄", "∣": "∤",
	"∥": "∦", "→": "↛", "←": "↚", "↔": "↮", "⇒": "⇏", "⇐": "⇍", "⇔": "⇎", "≺": "⊀", "≻": "⊁",
	"⊢": "⊬", "⊨": "⊭",
}

type bigOperator struct {
	symbol string
	limits bool
}

var bigOperators = map[string]bigOperator{
	"sum": {"∑", true}, "prod": {"∏", true}, "coprod": {"∐", true}, "bigcup": {"⋃", true},
	"bigcap": {"⋂", true}, "bigoplus": {"⨁", true}, "bigotimes": {"⨂", true},
	"bigodot": {"⨀", true}, "bigvee": {"⋁", true}, "bigwedge": {"⋀", true},
	"bigsqcup": {"⨆", true}, "biguplus": {"⨄", true},
	"int": {"∫", false}, "iint": {"∬", false}, "iiint": {"∭", false}, "oint": {"∮", false},
	"oiint": {"∯", false}, "intop": {"∫", true}, "smallint": {"∫", false},
}

var functions = map[string]bool{
	"arccos": false, "arcsin": false, "arctan": false, "arg": false, "cos": false, "cosh": false,
	"cot": false, "coth": false, "csc": false, "deg": false, "dim": false, "exp": false,
	"hom": false, "ker": false, "lg": false, "ln": false, "log": false, "sec": false,
	"sin": false, "sinh": false, "tan": false, "tanh": false, "sgn": false, "tr": false,
	"det": true, "gcd": true, "inf": true, "lim": true, "liminf": true, "limsup": true,
	"max": true, "min": true, "Pr": true, "sup": true, "injlim": true, "projlim": true,
	"argmax": true, "argmin": true,
}

var functionNames = map[string]string{"liminf": "lim inf", "limsup": "lim sup", "injlim": "inj lim", "projlim": "proj lim", "argmax": "arg max", "argmin": "arg min"}

var spaces = map[string]string{
	",": "0.1667em", "thinspace": "0.1667em", ":": "0.2222em", ">": "0.2222em",
	"medspace": "0.2222em", ";": "0.2778em", "thickspace": "0.2778em", "!": "-0.1667em",
	"negthinspace": "-0.1667em", " ": "0.3333em", "quad": "1em", "qquad": "2em",
	"enspace": "0.5em", "enskip": "0.5em",
}

type accent struct {
	mark     string
	under    bool
	stretchy bool
	limits   bool
}

var accents = map[string]accent{
	"hat": {mark: "^"}, "widehat": {mark: "^", stretchy: true}, "check": {mark: "ˇ"},
	"widecheck": {mark: "ˇ", stretchy: true}, "tilde": {mark: "˜"},
	"widetilde": {mark: "˜", stretchy: true}, "bar": {mark: "¯"}, "overline": {mark: "‾", stretchy: true},
	"vec": {mark: "→"}, "overrightarrow": {mark: "→", stretchy: true},
	"overleftarrow": {mark: "←", stretchy: true}, "dot": {mark: "˙"}, "ddot": {mark: "¨"},
	"dddot": {mark: "⃛"}, "acute": {mark: "´"}, "grave": {mark: "`"}, "breve": {mark: "˘"},
	"mathring": {mark: "˚"}, "underline": {mark: "_", under: true, stretchy: true},
	"underbrace":      {mark: "⏟", under: true, stretchy: true, limits: true},
	"overbrace":       {mark: "⏞", stretchy: true, limits: true},
	"underrightarrow": {mark: "→", under: true, stretchy: true},
}

var variants = map[string]string{
	"mathbf": "bold", "boldsymbol": "bold", "bm": "bold", "mathit": "italic",
	"mathrm": "normal", "mathup": "normal", "mathbb": "double", "mathcal": "script",
	"mathscr": "script", "mathfrak": "fraktur", "mathsf": "sans", "mathtt": "mono",
}

var oldVariants = map[string]string{
	"bf": "bold", "it": "italic", "rm": "normal", "cal": "script", "sf": "sans", "tt": "mono",
}

type alphabet struct {
	upper, lower, digit rune
	holes               map[rune]rune
}

var alphabets = map[string]alphabet{
	"bold":   {upper: 0x1D400, lower: 0x1D41A, digit: 0x1D7CE},
	"italic": {upper: 0x1D434, lower: 0x1D44E, holes: map[rune]rune{'h': 'ℎ'}},
	"double": {upper: 0x1D538, lower: 0x1D552, digit: 0x1D7D8, holes: map[rune]rune{
		'C': 'ℂ', 'H': 'ℍ', 'N': 'ℕ', 'P': 'ℙ', 'Q': 'ℚ', 'R': 'ℝ', 'Z': 'ℤ'}},
	"script": {upper: 0x1D49C, lower: 0x1D4B6, holes: map[rune]rune{
		'B': 'ℬ', 'E': 'ℰ', 'F': 'ℱ', 'H': 'ℋ', 'I': 'ℐ', 'L': 'ℒ', 'M': 'ℳ', 'R': 'ℛ',
		'e': 'ℯ', 'g': 'ℊ', 'o': 'ℴ'}},
	"fraktur": {upper: 0x1D504, lower: 0x1D51E, holes: map[rune]rune{
		'C': 'ℭ', 'H': 'ℌ', 'I': 'ℑ', 'R': 'ℜ', 'Z': 'ℨ'}},
	"sans": {upper: 0x1D5A0, lower: 0x1D5BA, digit: 0x1D7E2},
	"mono": {upper: 0x1D670, lower: 0x1D68A, digit: 0x1D7F6},
}

func styled(r rune, variant string) rune {
	a, ok := alphabets[variant]
	if !ok {
		return r
	}
	if hole, ok := a.holes[r]; ok {
		return hole
	}
	switch {
	case r >= 'A' && r <= 'Z':
		return a.upper + r - 'A'
	case r >= 'a' && r <= 'z':
		return a.lower + r - 'a'
	case r >= '0' && r <= '9' && a.digit != 0:
		return a.digit + r - '0'
	}
	return r
}

type environment struct {
	open, close string
	align       string
	display     bool
	spec        bool
}

var environments = map[string]environment{
	"matrix": {}, "smallmatrix": {}, "pmatrix": {open: "(", close: ")"},
	"bmatrix": {open: "[", close: "]"}, "Bmatrix": {open: "{", close: "}"},
	"vmatrix": {open: "|", close: "|"}, "Vmatrix": {open: "‖", close: "‖"},
	"cases": {open: "{", align: "l"}, "rcases": {close: "}", align: "l"},
	"dcases":  {open: "{", align: "l", display: true},
	"aligned": {align: "rl", display: true}, "align": {align: "rl", display: true},
	"align*": {align: "rl", display: true}, "alignat": {align: "rl", display: true, spec: true},
	"alignat*": {align: "rl", display: true, spec: true}, "split": {align: "rl", display: true},
	"eqnarray": {align: "rcl", display: true}, "eqnarray*": {align: "rcl", display: true},
	"gather": {display: true}, "gather*": {display: true}, "gathered": {display: true},
	"equation": {display: true}, "equation*": {display: true}, "multline": {display: true},
	"multline*": {display: true}, "array": {spec: true}, "subarray": {spec: true},
}
