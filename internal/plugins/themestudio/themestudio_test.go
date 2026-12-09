package themestudio

import (
	"math"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

func TestColourModelsRoundTripEveryFlagColour(t *testing.T) {
	colours := append(flagColours(), theme.MustHex("#000000"), theme.MustHex("#ffffff"), theme.MustHex("#808080"))
	if len(colours) < 20 {
		t.Fatalf("only %d flag colours", len(colours))
	}
	for model := colourModel(0); model < modelCount; model++ {
		for _, c := range colours {
			if got := fromChannels(model, toChannels(model, c)); got.Hex() != c.Hex() {
				t.Errorf("%v: %s came back as %s", model, c.Hex(), got.Hex())
			}
		}
	}
}

func TestChannelsStayInRangeForAnyColour(t *testing.T) {
	for model := colourModel(0); model < modelCount; model++ {
		for _, c := range flagColours() {
			for i, v := range toChannels(model, c) {
				ch := modelChannels[model][i]
				if math.IsNaN(v) || v < 0 || v > ch.max {
					t.Errorf("%v %s: channel %s = %v outside 0..%v", model, c.Hex(), ch.label, v, ch.max)
				}
			}
		}
	}
}

func TestHSLKnownValues(t *testing.T) {
	for hex, want := range map[string][3]float64{
		"#ff0000": {0, 100, 50},
		"#00ff00": {120, 100, 50},
		"#0000ff": {240, 100, 50},
		"#ffffff": {0, 0, 100},
		"#808080": {0, 0, 50.2},
	} {
		got := toChannels(modelHSL, theme.MustHex(hex))
		for i := range want {
			if math.Abs(got[i]-want[i]) > 0.1 {
				t.Errorf("%s: channel %d = %.2f, want %.2f", hex, i, got[i], want[i])
			}
		}
	}
}

func TestChannelAdjustWrapsHueAndClampsTheRest(t *testing.T) {
	sat := modelChannels[modelHSL][1]
	for _, c := range []struct {
		ch          channel
		v, by, want float64
	}{
		{hue, 359, 1, 0},
		{hue, 0, -1, 359},
		{hue, 350, 15, 5},
		{hue, 10, -375, 355},
		{sat, 99, 10, 100},
		{sat, 3, -10, 0},
		{sat, 50, 1, 51},
	} {
		if got := c.ch.adjust(c.v, c.by); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s: adjust(%v, %v) = %v, want %v", c.ch.label, c.v, c.by, got, c.want)
		}
	}
	if hue.limit() != 359 || sat.limit() != 100 {
		t.Errorf("limits: hue %v, saturation %v", hue.limit(), sat.limit())
	}
}

func TestReadableOnPicksTheStrongerContrast(t *testing.T) {
	for _, c := range flagColours() {
		fg := readableOn(c)
		if ratio := theme.Contrast(fg, c); ratio < 4.5 {
			t.Errorf("%s on %s is only %.2f:1", fg.Hex(), c.Hex(), ratio)
		}
	}
}

func TestPrideCandidatesKeepDarknessAndSkipTheCurrentFlag(t *testing.T) {
	all := theme.Builtins()
	byID := map[string]*theme.Theme{}
	for _, th := range all {
		byID[th.ID] = th
	}
	for _, id := range []string{"trans-dark", "trans-light", "midnight", "paper", "high-contrast"} {
		current := byID[id]
		got := prideCandidates(all, current)
		want := 13
		if strings.HasPrefix(id, "trans") {
			want = 12
		}
		if len(got) != want {
			t.Errorf("%s: %d candidates, want %d", id, len(got), want)
		}
		for _, th := range got {
			if th.Dark != current.Dark || th.Family == current.Family {
				t.Errorf("%s: candidate %s", id, th.ID)
			}
			if th.ID == "midnight" || th.ID == "paper" || th.ID == "high-contrast" {
				t.Errorf("%s: %s is not a pride flag", id, th.ID)
			}
		}
	}
}

func TestFilteredRolesCoversEveryRoleAndGroupsThem(t *testing.T) {
	roles := 0
	headers := []string{}
	for _, row := range filteredRoles("", nil) {
		if row.header != "" {
			headers = append(headers, row.header)
			continue
		}
		roles++
	}
	if roles != len(theme.Roles()) {
		t.Errorf("%d roles listed, want %d", roles, len(theme.Roles()))
	}
	if strings.Join(headers, ",") != "UI,Markdown,Code,Diagnostics" {
		t.Errorf("groups: %v", headers)
	}
	rows := filteredRoles("  MD.H1 ", nil)
	if len(rows) != 2 || rows[0].header != "Markdown" || rows[1].role != theme.MDHeading1 {
		t.Errorf("md.h1 filter: %+v", rows)
	}
	if rows := filteredRoles("code keyword", nil); len(rows) != 2 || rows[1].role != theme.CodeKeyword {
		t.Errorf("multi-term filter: %+v", rows)
	}
	if rows := filteredRoles("nothing-matches", nil); len(rows) != 0 {
		t.Errorf("unexpected rows: %+v", rows)
	}
}

func TestEncodeDefinitionRoundTrips(t *testing.T) {
	dark := false
	italic := true
	def := theme.Definition{
		ID: "My Flag", Name: "My \"Flag\"", Base: "paper", Dark: &dark, Stripes: []string{"#ff0000", "#00ff00"},
		Roles: map[string]theme.RoleOverride{"md.h1": {FG: "#123456", Italic: &italic, Underline: "curly"}},
	}
	text := encodeDefinition(def)
	for _, want := range []string{`id = "my-flag"`, `[roles."md.h1"]`, `fg = "#123456"`, "dark = false"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
	if empty := encodeDefinition(theme.Definition{ID: "x", Roles: map[string]theme.RoleOverride{}}); strings.Contains(empty, "roles") {
		t.Errorf("empty roles are written:\n%s", empty)
	}
}

func TestButtonFlowWrapsAndNavigates(t *testing.T) {
	f := buttonFlow{onPress: func(int) {}}
	for _, label := range []string{"Apply", "Edit", "New", "Duplicate", "Rename", "Delete", "Export", "Import"} {
		f.items = append(f.items, plugin.Button{Label: label})
	}
	for _, width := range []int{20, 30, 42, 56, 200} {
		rows, padding := f.rows(width)
		seen := 0
		for _, row := range rows {
			used := -flowGap
			for _, index := range row {
				if index != seen {
					t.Fatalf("width %d: order broken at %d", width, index)
				}
				seen++
				used += flowGap + len(f.items[index].Label) + 2*padding
			}
			if used > width && len(row) > 1 {
				t.Errorf("width %d: a row is %d wide", width, used)
			}
		}
		if seen != len(f.items) {
			t.Errorf("width %d: %d of %d buttons placed", width, seen, len(f.items))
		}
	}
	rows, _ := f.rows(42)
	if len(rows) != 2 {
		t.Fatalf("expected two rows at 42 columns, got %d", len(rows))
	}
	f.focused = 0
	if !f.key(plugin.KeyEvent{Key: "down"}, 42) || f.focused != rows[1][0] {
		t.Errorf("down went to %d", f.focused)
	}
	if f.key(plugin.KeyEvent{Key: "down"}, 42) {
		t.Errorf("down from the last row was handled")
	}
	f.key(plugin.KeyEvent{Key: "left"}, 42)
	if f.focused != rows[0][len(rows[0])-1] {
		t.Errorf("left wrapped to %d", f.focused)
	}
}

func TestParseColourAcceptsHexAndCSSRGB(t *testing.T) {
	for text, want := range map[string]string{
		"#abc": "#aabbcc", "abc": "#aabbcc", "  #AbCdEf\n": "#abcdef", "rgb(10, 20, 30)": "#0a141e",
		"RGB(255,255,255)": "#ffffff", "rgba(255 128 0 / 50%)": "#ff8000", "rgb(100%, 0%, 50%)": "#ff0080",
	} {
		got, ok := parseColour(text)
		if !ok || got.Hex() != want {
			t.Errorf("parseColour(%q) = %s, %v; want %s", text, got.Hex(), ok, want)
		}
	}
	for _, text := range []string{"", "#12", "#12345", "red", "rgb(1,2)", "rgb(300,0,0)", "rgb(-1,0,0)", "hsl(1,2,3)", "rgb(a,b,c)", "rgb 1 2 3", ")rgb(1,2,3"} {
		if got, ok := parseColour(text); ok {
			t.Errorf("parseColour(%q) accepted as %s", text, got.Hex())
		}
	}
}

func TestCounterpartNameSwapsTheVariantWord(t *testing.T) {
	for _, c := range []struct {
		name string
		dark bool
		want string
	}{
		{"Solo", false, "Solo Light"}, {"Solo Dark", false, "Solo Light"}, {"solo light", true, "solo Dark"},
		{"Dark", false, "Dark Light"}, {"  Moonlight ", true, "Moonlight Dark"}, {"Twilight", false, "Twilight Light"},
	} {
		if got := counterpartName(c.name, c.dark); got != c.want {
			t.Errorf("counterpartName(%q, %v) = %q, want %q", c.name, c.dark, got, c.want)
		}
	}
}
