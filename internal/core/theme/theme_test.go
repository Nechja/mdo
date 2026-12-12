package theme

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestContrastMatchesWCAGReferencePairs(t *testing.T) {

	cases := []struct {
		a, b string
		want float64
	}{
		{"#000000", "#ffffff", 21},
		{"#ffffff", "#ffffff", 1},
		{"#777777", "#ffffff", 4.48},
		{"#767676", "#ffffff", 4.54},
		{"#ff0000", "#ffffff", 4.00},
		{"#0000ff", "#ffffff", 8.59},
		{"#ffff00", "#000000", 19.56},
	}
	for _, c := range cases {
		got := Contrast(MustHex(c.a), MustHex(c.b))
		if math.Abs(got-c.want) > 0.01 {
			t.Errorf("Contrast(%s, %s) = %.3f, want %.2f", c.a, c.b, got, c.want)
		}
		if rev := Contrast(MustHex(c.b), MustHex(c.a)); rev != got {
			t.Errorf("Contrast not symmetric for %s/%s: %.3f vs %.3f", c.a, c.b, got, rev)
		}
	}
}

func TestHexParsing(t *testing.T) {
	for in, want := range map[string]string{
		"#5BCEFA": "#5bcefa", "5bcefa": "#5bcefa", "#abc": "#aabbcc", " #FFF ": "#ffffff",
	} {
		c, err := Hex(in)
		if err != nil || c.Hex() != want {
			t.Errorf("Hex(%q) = %s, %v; want %s", in, c, err, want)
		}
	}
	for _, bad := range []string{"", "#", "#12", "#12345", "#gggggg", "red", "#1234567"} {
		if c, err := Hex(bad); err == nil {
			t.Errorf("Hex(%q) = %s, want error", bad, c)
		}
	}
}

func TestOKLCHRoundTrip(t *testing.T) {
	for _, h := range []string{"#000000", "#ffffff", "#e40303", "#ffed00", "#008026", "#24408e", "#5bcefa", "#f5a9b8", "#808080", "#7902aa"} {
		c := MustHex(h)
		l, ch, hue := c.OKLCH()
		if got := FromOKLCH(l, ch, hue); got != c {
			t.Errorf("%s -> OKLCH(%.4f, %.4f, %.1f) -> %s", h, l, ch, hue, got)
		}
	}

	if l, _, _ := MustHex("#ff0000").OKLCH(); math.Abs(l-0.628) > 0.001 {
		t.Errorf("OKLCH lightness of red = %.4f, want 0.628", l)
	}
}

func TestWithContrastReachesTargetAndKeepsHue(t *testing.T) {
	black, white := RGB(0, 0, 0), RGB(255, 255, 255)
	bgs := []Color{black, white, MustHex("#0c101a"), MustHex("#f8faff"), MustHex("#777777"), MustHex("#1f2c4c"), MustHex("#ffed00"), MustHex("#732982")}
	for _, bg := range bgs {
		for hue := 0.0; hue < 360; hue += 15 {
			for _, l := range []float64{0.1, 0.35, 0.6, 0.85} {
				for _, target := range []float64{3, 4.5, 7} {
					fg := FromOKLCH(l, 0.15, hue)
					got := fg.WithContrast(target, bg)
					ratio := Contrast(got, bg)
					if ratio < target {

						best := math.Max(Contrast(black, bg), Contrast(white, bg))
						if best >= target || (got != black && got != white) || ratio < best {
							t.Errorf("%s on %s target %.1f: got %s ratio %.2f", fg, bg, target, got, ratio)
						}
						continue
					}
					if Contrast(fg, bg) >= target && got != fg {
						t.Errorf("%s already passes on %s but was changed to %s", fg, bg, got)
					}
					_, c0, h0 := fg.OKLCH()
					_, c1, h1 := got.OKLCH()

					if c0 > 0.05 && c1 > 0.05 && hueGap(h0, h1) > 4 {
						t.Errorf("%s on %s target %.1f: hue drifted %.1f -> %.1f (%s)", fg, bg, target, h0, h1, got)
					}
				}
			}
		}
	}
}

func TestWithContrastImpossibleFallsBackToBlackOrWhite(t *testing.T) {

	got := MustHex("#3366cc").WithContrast(7, RGB(0, 0, 0), RGB(255, 255, 255))
	if got != RGB(0, 0, 0) && got != RGB(255, 255, 255) {
		t.Errorf("got %s, want pure black or white", got)
	}
}

func tierMin(th *Theme, tier Tier) float64 {
	if th.HighContrast {
		return [...]float64{7, 4.5, 3}[tier]
	}
	return [...]float64{4.5, 3, 1.5}[tier]
}

func TestBuiltinThemesMeetContrastOnEveryPairing(t *testing.T) {
	for _, th := range Builtins() {
		checked := 0
		for _, p := range Pairings() {
			s := th.Style(p.Role)
			fg, part := s.FG, "fg"
			if p.Underline {
				fg, part = s.UnderlineColor, "underline"
			}
			bg := th.Style(p.On).BG
			if !bg.IsSet() {
				t.Errorf("%s: surface role %s has no background", th.ID, p.On)
				continue
			}
			if !fg.IsSet() {
				t.Errorf("%s: role %s has no %s but the pairing table expects one", th.ID, p.Role, part)
				continue
			}
			checked++
			want := tierMin(th, p.Tier)
			if ratio := Contrast(fg, bg); ratio < want {
				t.Errorf("%s: %s %s %s on %s %s: contrast %.2f, want >= %.1f", th.ID, p.Role, part, fg, p.On, bg, ratio, want)
			}
		}
		if checked != len(Pairings()) {
			t.Errorf("%s: only %d of %d pairings were checkable", th.ID, checked, len(Pairings()))
		}
		if n := len(th.ContrastIssues()); n != 0 {
			t.Errorf("%s: ContrastIssues reports %d issues", th.ID, n)
		}
	}
}

func TestEveryForegroundIsCoveredByAPairing(t *testing.T) {

	exempt := map[Role]bool{Dim: true}
	fgCovered, ulCovered := map[Role]bool{}, map[Role]bool{}
	for _, p := range Pairings() {
		if p.Underline {
			ulCovered[p.Role] = true
		} else {
			fgCovered[p.Role] = true
		}
	}
	for _, th := range Builtins() {
		for _, r := range Roles() {
			s := th.Style(r)
			if exempt[r] {
				continue
			}
			if s.FG.IsSet() && !fgCovered[r] {
				t.Errorf("%s: role %s has a foreground but no pairing", th.ID, r)
			}
			if s.UnderlineColor.IsSet() && !ulCovered[r] {
				t.Errorf("%s: role %s has an underline color but no pairing", th.ID, r)
			}
			if !s.FG.IsSet() && !s.BG.IsSet() && !s.UnderlineColor.IsSet() {
				t.Errorf("%s: role %s is completely empty", th.ID, r)
			}
		}
	}
}

func TestSelectionAndCurrentLineAreVisibleAgainstEditor(t *testing.T) {
	for _, th := range Builtins() {
		ed := th.Style(EditorBG).BG
		sel, cur := th.Style(Selection).BG, th.Style(CurrentLine).BG
		if d := Distance(ed, sel); d < 0.08 {
			t.Errorf("%s: selection %s too close to editor %s (%.3f)", th.ID, sel, ed, d)
		}
		if d := Distance(ed, cur); d < 0.025 {
			t.Errorf("%s: current line %s too close to editor %s (%.3f)", th.ID, cur, ed, d)
		}
		if d := Distance(sel, cur); d < 0.04 {
			t.Errorf("%s: selection %s too close to current line %s (%.3f)", th.ID, sel, cur, d)
		}
		for _, r := range []Role{FindMatch, FindMatchActive} {
			if d := Distance(th.Style(r).BG, sel); d < 0.05 {
				t.Errorf("%s: %s bg too close to selection (%.3f)", th.ID, r, d)
			}
		}
	}
}

func TestHeadingsArePairwiseDistinct(t *testing.T) {
	for _, th := range Builtins() {
		for i := 1; i <= 6; i++ {
			for j := i + 1; j <= 6; j++ {
				a, b := th.Style(HeadingRole(i)).FG, th.Style(HeadingRole(j)).FG
				if d := Distance(a, b); d < 0.05 {
					t.Errorf("%s: h%d %s and h%d %s are too similar (OKLab distance %.3f)", th.ID, i, a, j, b, d)
				}
			}
		}
	}
}

func TestRainbowHeadingsWalkTheStripes(t *testing.T) {
	reg := NewRegistry()
	for _, id := range []string{"rainbow-dark", "rainbow-light"} {
		th, _ := reg.Get(id)
		for i, stripe := range th.Stripes() {
			_, _, want := stripe.OKLCH()
			_, _, got := th.Style(HeadingRole(i + 1)).FG.OKLCH()
			if hueGap(want, got) > 6 {
				t.Errorf("%s: h%d hue %.0f, stripe %s hue %.0f", id, i+1, got, stripe, want)
			}
		}
	}
}

func TestFlagVariantsShareCanonicalStripes(t *testing.T) {
	want := map[string][]string{
		"rainbow":     {"#e40303", "#ff8c00", "#ffed00", "#008026", "#24408e", "#732982"},
		"trans":       {"#5bcefa", "#f5a9b8", "#ffffff", "#f5a9b8", "#5bcefa"},
		"bisexual":    {"#d60270", "#d60270", "#9b4f96", "#0038a8", "#0038a8"},
		"pansexual":   {"#ff218c", "#ffd800", "#21b1ff"},
		"lesbian":     {"#d52d00", "#ff9a56", "#ffffff", "#d362a4", "#a30262"},
		"nonbinary":   {"#fcf434", "#ffffff", "#9c59d1", "#2c2c2c"},
		"asexual":     {"#000000", "#a3a3a3", "#ffffff", "#800080"},
		"aromantic":   {"#3da542", "#a7d379", "#ffffff", "#a9a9a9", "#000000"},
		"genderfluid": {"#ff76a4", "#ffffff", "#c011d7", "#000000", "#2f3cbe"},
		"genderqueer": {"#b57edc", "#ffffff", "#4a8123"},
		"intersex":    {"#ffd800", "#7902aa", "#ffd800"},
		"agender":     {"#000000", "#bcc4c7", "#ffffff", "#b7f684", "#ffffff", "#bcc4c7", "#000000"},
		"progress": {"#ffffff", "#ffafc8", "#74d7ee", "#613915", "#000000",
			"#e40303", "#ff8c00", "#ffed00", "#008026", "#24408e", "#732982"},
	}
	reg := NewRegistry()
	for family, stripes := range want {
		dark, okD := reg.Get(family + "-dark")
		light, okL := reg.Get(family + "-light")
		if !okD || !okL {
			t.Errorf("%s: missing dark or light variant", family)
			continue
		}
		for _, th := range []*Theme{dark, light} {
			var got []string
			for _, c := range th.Stripes() {
				got = append(got, c.Hex())
			}
			if strings.Join(got, " ") != strings.Join(stripes, " ") {
				t.Errorf("%s stripes = %v, want %v", th.ID, got, stripes)
			}
		}
		if l := dark.Style(EditorBG).BG.Luminance(); !dark.Dark || l > 0.03 {
			t.Errorf("%s: dark variant background luminance %.3f", dark.ID, l)
		}
		if l := light.Style(EditorBG).BG.Luminance(); light.Dark || l < 0.85 {
			t.Errorf("%s: light variant background luminance %.3f", light.ID, l)
		}
		if c, ok := reg.Counterpart(dark.ID); !ok || c != light {
			t.Errorf("Counterpart(%s) did not return %s", dark.ID, light.ID)
		}
	}
	for _, id := range []string{"midnight", "paper", "high-contrast"} {
		if _, ok := reg.Get(id); !ok {
			t.Errorf("missing neutral theme %s", id)
		}
	}
}

func TestStripeBarKeepsProportions(t *testing.T) {
	th, _ := NewRegistry().Get("bisexual-dark")
	bar := th.StripeBar(10)
	counts := map[string]int{}
	for _, c := range bar {
		counts[c.Hex()]++
	}
	if counts["#d60270"] != 4 || counts["#9b4f96"] != 2 || counts["#0038a8"] != 4 {
		t.Errorf("bi flag at width 10 = %v, want 4/2/4", counts)
	}
	g := th.StripeGradient(9)
	if g[0].Hex() != "#d60270" || g[8].Hex() != "#0038a8" || g[4].Hex() != "#9b4f96" {
		t.Errorf("gradient endpoints/midpoint wrong: %v", g)
	}
}

func TestRoleNamesAreUniqueAndResolvable(t *testing.T) {
	seen := map[string]Role{}
	for _, r := range Roles() {
		n := r.String()
		if n == "" {
			t.Errorf("role %d has no name", int(r))
			continue
		}
		if prev, dup := seen[n]; dup {
			t.Errorf("roles %d and %d share the name %q", int(prev), int(r), n)
		}
		seen[n] = r
		if got, ok := RoleByName(strings.ToUpper(strings.ReplaceAll(n, "-", "_"))); !ok || got != r {
			t.Errorf("RoleByName could not resolve %q tolerantly", n)
		}
	}
}

func TestRegistryLookupIsTolerant(t *testing.T) {
	reg := NewRegistry()
	for in, want := range map[string]string{
		"trans-dark":        "trans-dark",
		"Trans Dark":        "trans-dark",
		"TRANS_LIGHT":       "trans-light",
		"  trans  dark ":    "trans-dark",
		"trans":             "trans-dark",
		"ace":               "asexual-dark",
		"Ace Light":         "asexual-light",
		"enby":              "nonbinary-dark",
		"Progress Pride":    "progress-dark",
		"high contrast":     "high-contrast",
		"High_Contrast":     "high-contrast",
		"paper":             "paper",
		"Genderfluid-Light": "genderfluid-light",
	} {
		th, ok := reg.Get(in)
		if !ok || th.ID != want {
			t.Errorf("Get(%q) = %v, %v; want %s", in, th, ok, want)
		}
	}
	for _, bad := range []string{"", "nope", "trans-medium", "paper-dark"} {
		if th, ok := reg.Get(bad); ok {
			t.Errorf("Get(%q) unexpectedly found %s", bad, th.ID)
		}
	}
	if th := reg.GetOrDefault("deleted-theme"); th.ID != "gothic-girlz-dark" || th.Name != "Gothic gIrLz Dark" {
		t.Errorf("GetOrDefault fell back to %s", th.ID)
	}
}

func TestDefaultThemeIsGothicGirlzInBothLooks(t *testing.T) {
	reg := NewRegistry()
	if th := reg.Default(true); th.ID != "gothic-girlz-dark" || !th.Dark {
		t.Errorf("dark default = %s", th.ID)
	}
	if th := reg.Default(false); th.ID != "gothic-girlz-light" || th.Dark {
		t.Errorf("light default = %s", th.ID)
	}
	if th, ok := reg.Get("gothic-girlz"); !ok || th.ID != DefaultID {
		t.Errorf("gothic-girlz resolves to %v", th)
	}
}

func TestThemeFilesWithoutBaseKeepDerivingFromRainbow(t *testing.T) {
	reg := NewRegistry()
	th, err := reg.Resolve(Definition{ID: "mine", Name: "Mine"})
	if err != nil {
		t.Fatal(err)
	}
	rainbow, _ := reg.Get("rainbow-dark")
	if th.Style(EditorBG).BG != rainbow.Style(EditorBG).BG || !slices.Equal(th.Stripes(), rainbow.Stripes()) {
		t.Errorf("a theme file without base no longer derives from Rainbow Dark")
	}
}

func TestRegistryCyclingVisitsEveryThemeAndWraps(t *testing.T) {
	reg := NewRegistry()
	list := reg.List()
	id := list[0].ID
	seen := map[string]bool{}
	for range list {
		seen[id] = true
		next := reg.Next(id)
		if back := reg.Prev(next.ID); back.ID != id {
			t.Fatalf("Prev(Next(%s)) = %s", id, back.ID)
		}
		id = next.ID
	}
	if len(seen) != len(list) || id != list[0].ID {
		t.Errorf("cycle visited %d of %d themes and ended on %s", len(seen), len(list), id)
	}

	flips := 0
	for i := 1; i < len(list); i++ {
		if list[i].Dark != list[i-1].Dark {
			flips++
		}
	}
	if flips != 1 {
		t.Errorf("theme order switches brightness %d times, want 1", flips)
	}
}

func ptr[T any](v T) *T { return &v }

func TestDeriveAppliesOverridesAndKeepsTextReadable(t *testing.T) {
	reg := NewRegistry()
	base, _ := reg.Get("trans-dark")
	th, err := reg.Define(Definition{
		ID:   "My Trans",
		Base: "Trans Dark",
		Roles: map[string]RoleOverride{
			"md.h1":  {FG: "#ff00ff", Italic: ptr(true), Bold: ptr(false)},
			"editor": {BG: "#3a3a3a"},
			"MD.H2":  {Underline: "double"},
			"md.bold": {

				FG: "#3b3b3b",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if th.ID != "my-trans" || th.Name != "My Trans" {
		t.Errorf("id/name = %q/%q", th.ID, th.Name)
	}
	h1 := th.Style(MDHeading1)
	if h1.FG.Hex() != "#ff00ff" || !h1.Italic || h1.Bold {
		t.Errorf("h1 override not applied: %+v", h1)
	}
	if got := th.Style(MDHeading2); got.Underline != UnderlineDouble || got.FG != base.Style(MDHeading2).FG && Contrast(got.FG, th.Style(EditorBG).BG) < 4.5 {
		t.Errorf("h2 = %+v", got)
	}

	bg := th.Style(EditorBG).BG
	if bg.Hex() != "#3a3a3a" {
		t.Fatalf("editor bg = %s", bg)
	}
	for _, r := range []Role{Text, MDHeading3, MDLinkText, CodeKeyword, LineNumber} {
		min := 4.5
		if r == LineNumber {
			min = 3
		}
		if c := Contrast(th.Style(r).FG, bg); c < min {
			t.Errorf("%s %s on overridden bg %s: contrast %.2f", r, th.Style(r).FG, bg, c)
		}
	}
	if th.Style(MDBold).FG.Hex() != "#3b3b3b" {
		t.Errorf("explicit fg was altered: %s", th.Style(MDBold).FG)
	}
	issues := th.ContrastIssues()
	for _, i := range issues {
		if i.Pairing.Role != MDBold && i.Pairing.Role != MDHeading1 {
			t.Errorf("unexpected contrast issue: %s", i)
		}
	}
	if len(issues) == 0 {
		t.Error("ContrastIssues did not report the unreadable explicit override")
	}
	if got, _ := reg.Get("my trans"); got != th {
		t.Error("defined theme was not registered")
	}
	if base2, _ := reg.Get("trans-dark"); base2.Style(MDHeading1) != base.Style(MDHeading1) || base2.Style(EditorBG).BG.Hex() == "#3a3a3a" {
		t.Error("deriving mutated the base theme")
	}
}

func TestDeriveCustomStripesMakesAWholeNewFlag(t *testing.T) {
	reg := NewRegistry()
	th, err := reg.Resolve(Definition{
		ID:      "sunset",
		Base:    "paper",
		Dark:    ptr(true),
		Stripes: []string{"#ff5e3a", "#ffb400", "#3ad1c8"},
		Roles:   map[string]RoleOverride{"cursor": {BG: "#ffffff"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !th.Dark || th.Style(EditorBG).BG.Luminance() > 0.03 {
		t.Errorf("dark=true ignored: bg %s", th.Style(EditorBG).BG)
	}
	if got := th.Stripes(); len(got) != 3 || got[0].Hex() != "#ff5e3a" || got[2].Hex() != "#3ad1c8" {
		t.Errorf("stripes = %v", got)
	}
	for i, s := range th.Stripes() {
		_, _, want := s.OKLCH()
		_, _, got := th.Style(HeadingRole(i + 1)).FG.OKLCH()
		if hueGap(want, got) > 6 {
			t.Errorf("h%d hue %.0f does not follow custom stripe hue %.0f", i+1, got, want)
		}
	}
	if n := th.ContrastIssues(); len(n) != 0 {
		t.Errorf("custom flag has contrast issues: %v", n)
	}
	if c := Contrast(th.Style(Cursor).FG, MustHex("#ffffff")); c < 4.5 {
		t.Errorf("cursor text not re-fitted to overridden cursor bg: %.2f", c)
	}

	light, err := reg.Resolve(Definition{ID: "trans-inverted", Base: "trans-dark", Dark: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := reg.Get("trans-light")
	if light.Style(MDHeading1) != want.Style(MDHeading1) || light.Style(EditorBG) != want.Style(EditorBG) {
		t.Error("dark=false on trans-dark should equal trans-light")
	}
}

func TestDeriveDegenerateStripesStayLegible(t *testing.T) {
	reg := NewRegistry()
	for name, stripes := range map[string][]string{
		"all-black": {"#000000"},
		"all-white": {"#ffffff", "#ffffff"},
		"greys":     {"#000000", "#808080", "#ffffff"},
		"one-hue":   {"#ff0000"},
		"neon":      {"#00ff00", "#ff00ff", "#00ffff", "#ffff00"},
	} {
		for _, dark := range []bool{true, false} {
			th, err := reg.Resolve(Definition{ID: name, Stripes: stripes, Dark: ptr(dark)})
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			for _, i := range th.ContrastIssues() {
				t.Errorf("%s dark=%v: %s", name, dark, i)
			}
		}
	}
}

func TestDeriveReportsUnknownRolesWithValidNames(t *testing.T) {
	reg := NewRegistry()
	_, err := reg.Resolve(Definition{
		ID: "broken",
		Roles: map[string]RoleOverride{
			"md.heading1": {FG: "#fff"},
			"md.h2":       {FG: "not-a-color"},
			"md.h3":       {Underline: "wavy"},
		},
	})
	if err == nil {
		t.Fatal("want error")
	}
	msg := err.Error()
	for _, want := range []string{`unknown role "md.heading1"`, "valid roles:", "md.h1", "diag.spelling", `"not-a-color"`, `"wavy"`} {
		if !strings.Contains(msg, want) {
			t.Errorf("error is missing %q:\n%s", want, msg)
		}
	}
	if _, ok := reg.Get("broken"); ok {
		t.Error("a failed definition must not be registered")
	}
	if _, err := reg.Resolve(Definition{ID: "x", Base: "no-such-theme"}); err == nil || !strings.Contains(err.Error(), "no-such-theme") {
		t.Errorf("unknown base: %v", err)
	}
	if _, err := reg.Resolve(Definition{ID: "x", Roles: map[string]RoleOverride{"md.tabel.pipe": {}}}); err == nil || !strings.Contains(err.Error(), `did you mean "md.table.pipe"`) {
		t.Errorf("typo suggestion missing: %v", err)
	}
}

func TestClassicAndAccessibilityCollectionsAreFilledOut(t *testing.T) {
	reg := NewRegistry()

	classicFamilies := []string{"solarized", "gruvbox", "nord", "dracula", "monokai", "one", "rose-pine", "everforest"}
	for _, fam := range classicFamilies {
		dark, okD := reg.Get(fam + "-dark")
		light, okL := reg.Get(fam + "-light")
		if !okD || !okL {
			t.Fatalf("classic family %s missing dark or light variant", fam)
		}
		if dark.Collection != CollectionClassic || light.Collection != CollectionClassic {
			t.Errorf("classic family %s has collections %q / %q", fam, dark.Collection, light.Collection)
		}
		if !dark.Dark || light.Dark {
			t.Errorf("classic family %s dark flags = %v / %v", fam, dark.Dark, light.Dark)
		}
		if c, ok := reg.Counterpart(dark.ID); !ok || c.ID != light.ID {
			t.Errorf("Counterpart(%s) = %v, %v; want %s", dark.ID, c, ok, light.ID)
		}
	}

	hcDark, okD := reg.Get("high-contrast")
	hcLight, okL := reg.Get("high-contrast-light")
	if !okD || !okL {
		t.Fatal("high-contrast dark/light pair missing")
	}
	if !hcDark.HighContrast || !hcDark.Dark || !hcLight.HighContrast || hcLight.Dark {
		t.Errorf("high-contrast flags wrong: dark=(%v,%v) light=(%v,%v)", hcDark.Dark, hcDark.HighContrast, hcLight.Dark, hcLight.HighContrast)
	}
	if c, ok := reg.Counterpart(hcDark.ID); !ok || c.ID != hcLight.ID {
		t.Errorf("Counterpart(%s) = %v, %v; want %s", hcDark.ID, c, ok, hcLight.ID)
	}

	a11yFamilies := map[string]bool{
		"high-contrast-warm": true,
		"okabe-ito":          false,
		"red-green-safe":     true,
		"tritanopia-safe":    true,
		"low-glare":          false,
		"monochrome":         false,
	}
	for fam, wantHC := range a11yFamilies {
		dark, okD := reg.Get(fam + "-dark")
		light, okL := reg.Get(fam + "-light")
		if !okD || !okL {
			t.Fatalf("accessibility family %s missing dark or light variant", fam)
		}
		if dark.Collection != CollectionAccessibility || light.Collection != CollectionAccessibility {
			t.Errorf("accessibility family %s has collections %q / %q", fam, dark.Collection, light.Collection)
		}
		if dark.HighContrast != wantHC || light.HighContrast != wantHC {
			t.Errorf("accessibility family %s HighContrast = %v/%v, want %v", fam, dark.HighContrast, light.HighContrast, wantHC)
		}
		if c, ok := reg.Counterpart(dark.ID); !ok || c.ID != light.ID {
			t.Errorf("Counterpart(%s) = %v, %v; want %s", dark.ID, c, ok, light.ID)
		}
	}

	for alias, want := range map[string]string{
		"hc-light":     "high-contrast-light",
		"hc-warm":      "high-contrast-warm-dark",
		"rosepine":     "rose-pine-dark",
		"deuteranopia": "red-green-safe-dark",
		"protanopia":   "red-green-safe-dark",
		"tritanopia":   "tritanopia-safe-dark",
		"colorblind":   "okabe-ito-dark",
		"mono-light":   "monochrome-light",
	} {
		if got, ok := reg.Get(alias); !ok || got.ID != want {
			t.Errorf("Get(%q) = %v, %v; want %s", alias, got, ok, want)
		}
	}
}

func TestCoreThemesStayVisuallyDistinctFromClassicThemes(t *testing.T) {
	var coreThemes, classicThemes []*Theme
	for _, th := range Builtins() {
		switch th.Collection {
		case CollectionCore:
			coreThemes = append(coreThemes, th)
		case CollectionClassic:
			classicThemes = append(classicThemes, th)
		}
	}
	if len(coreThemes) < 40 {
		t.Fatalf("expected expanded Core collection, got %d themes", len(coreThemes))
	}
	for _, c := range coreThemes {
		for _, cl := range classicThemes {
			if c.Dark != cl.Dark {
				continue
			}
			bgD := Distance(c.Style(EditorBG).BG, cl.Style(EditorBG).BG)
			h1D := Distance(c.Style(MDHeading1).FG, cl.Style(MDHeading1).FG)
			kwD := Distance(c.Style(CodeKeyword).FG, cl.Style(CodeKeyword).FG)
			strD := Distance(c.Style(CodeString).FG, cl.Style(CodeString).FG)
			combined := bgD*2 + h1D + kwD + strD
			if combined < 0.25 {
				t.Errorf("Core theme %s looks too similar to Classic theme %s (bg=%.3f h1=%.3f kw=%.3f str=%.3f, combined=%.3f)",
					c.ID, cl.ID, bgD, h1D, kwD, strD, combined)
			}
		}
	}
}
