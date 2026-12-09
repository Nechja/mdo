package themestudio

import (
	"testing"

	"mdoffice/internal/core/theme"
)

func TestRefittedOverridesKeepACleanThemeCleanInItsCounterpart(t *testing.T) {
	reg := theme.NewRegistry()
	dark, light := true, false
	for _, tc := range []struct {
		base  string
		dark  *bool
		roles map[string]theme.RoleOverride
	}{
		{"midnight", &dark, map[string]theme.RoleOverride{"md.h1": {FG: "#ffe0e0"}, "md.h2": {FG: "#a0d8ff"}, "md.code": {FG: "#e0ffa0", BG: "#2a3340"}}},
		{"rainbow-dark", &dark, map[string]theme.RoleOverride{"md.link": {FG: "#8fd0ff", UnderlineColor: "#8fd0ff"}, "md.quote": {FG: "#d0c0ff"}}},
		{"paper", &light, map[string]theme.RoleOverride{"md.h1": {FG: "#8a1020"}, "md.code": {FG: "#204060", BG: "#e8eef4"}}},
		{"lesbian-light", &light, map[string]theme.RoleOverride{"md.h3": {FG: "#7a2e00"}, "md.tag": {FG: "#5a1050"}}},
	} {
		src, err := reg.Resolve(theme.Definition{ID: "src", Base: tc.base, Dark: tc.dark, Roles: tc.roles})
		if err != nil {
			t.Fatal(err)
		}
		if issues := src.ContrastIssues(); len(issues) > 0 {
			t.Fatalf("%s: the source theme already has issues: %v", tc.base, issues)
		}
		flipped := !src.Dark
		plain, err := reg.Resolve(theme.Definition{ID: "twin", Base: tc.base, Dark: &flipped})
		if err != nil {
			t.Fatal(err)
		}
		roles := map[string]theme.RoleOverride{}
		for name, o := range tc.roles {
			role, _ := theme.RoleByName(name)
			roles[name] = refit(o, role, src, plain)
		}
		twin, err := reg.Resolve(theme.Definition{ID: "twin", Base: tc.base, Dark: &flipped, Roles: roles})
		if err != nil {
			t.Fatal(err)
		}
		if issues := twin.ContrastIssues(); len(issues) > 0 {
			t.Errorf("%s: the refitted counterpart has contrast issues %v (roles %v)", tc.base, issues, roles)
		}
	}
}
