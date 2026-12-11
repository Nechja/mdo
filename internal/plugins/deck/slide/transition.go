package slide

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Transition struct {
	Name     string
	Duration time.Duration
	Easing   string
}

const (
	DefaultTransition = "wipe"
	minTransition     = 50 * time.Millisecond
	maxTransition     = 3 * time.Second
)

var transitionAliases = map[string]string{
	"push":     "slide-left",
	"slide":    "slide-left",
	"left":     "slide-left",
	"right":    "slide-right",
	"up":       "slide-up",
	"cut":      "none",
	"instant":  "none",
	"type":     "typewriter",
	"rain":     "matrix",
	"decrypt":  "hack",
	"zoom-in":  "zoom",
	"dissolve": "dissolve",
}

var transitionDurations = map[string]time.Duration{
	"wipe":        260 * time.Millisecond,
	"fade":        320 * time.Millisecond,
	"slide-left":  300 * time.Millisecond,
	"slide-right": 300 * time.Millisecond,
	"slide-up":    300 * time.Millisecond,
	"dissolve":    420 * time.Millisecond,
	"zoom":        340 * time.Millisecond,
	"typewriter":  700 * time.Millisecond,
	"matrix":      900 * time.Millisecond,
	"glitch":      420 * time.Millisecond,
	"hack":        800 * time.Millisecond,
}

var transitionEasings = map[string]string{
	"slide-left":  "ease-out",
	"slide-right": "ease-out",
	"slide-up":    "ease-out",
	"zoom":        "ease-out",
	"fade":        "ease-in-out",
	"typewriter":  "linear",
	"matrix":      "linear",
	"glitch":      "linear",
	"hack":        "linear",
	"dissolve":    "linear",
}

var (
	transitionNames = []string{"wipe", "fade", "slide-left", "slide-right", "slide-up", "push", "dissolve", "zoom", "typewriter", "matrix", "hack", "glitch", "none"}
	easingNames     = []string{"linear", "ease", "ease-in", "ease-out", "ease-in-out"}
	buildEffects    = []string{"appear", "fade", "slide"}
)

func TransitionNames() []string { return transitionNames }

func EasingNames() []string { return easingNames }

func BuildEffects() []string { return buildEffects }

func canonicalTransition(name string) (string, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	if a, ok := transitionAliases[name]; ok {
		name = a
	}
	if name == "none" {
		return name, true
	}
	_, ok := transitionDurations[name]
	return name, ok
}

func parseDuration(w string) (time.Duration, bool) {
	var unit time.Duration
	var digits string
	switch {
	case strings.HasSuffix(w, "ms"):
		unit, digits = time.Millisecond, strings.TrimSuffix(w, "ms")
	case strings.HasSuffix(w, "s"):
		unit, digits = time.Second, strings.TrimSuffix(w, "s")
	default:
		return 0, false
	}
	f, err := strconv.ParseFloat(digits, 64)
	if err != nil || f <= 0 || math.IsInf(f, 0) {
		return 0, false
	}
	return time.Duration(f * float64(unit)), true
}

func ParseTransition(value string) (Transition, string) {
	t := Transition{Name: DefaultTransition}
	ws := words(unquote(strings.TrimSpace(value)))
	if len(ws) == 0 {
		return withDefaults(t), ""
	}
	named := false
	for _, w := range ws {
		if d, ok := parseDuration(w); ok {
			t.Duration = min(max(d, minTransition), maxTransition)
			continue
		}
		if slices.Contains(easingNames, w) {
			t.Easing = w
			continue
		}
		if name, ok := canonicalTransition(w); ok && !named {
			t.Name, named = name, true
			continue
		}
		if !named {
			return withDefaults(t), "unknown transition " + strconv.Quote(w) + suggestion(w, transitionNames) + ", pick one with Slide Transition…"
		}
		if strings.ContainsAny(w, "0123456789") {
			return withDefaults(t), "unknown duration " + strconv.Quote(w) + ", use milliseconds like 400ms or seconds like 1.5s"
		}
		return withDefaults(t), "unknown easing " + strconv.Quote(w) + suggestion(w, easingNames) + ", use linear, ease, ease-in, ease-out or ease-in-out"
	}
	return withDefaults(t), ""
}

func withDefaults(t Transition) Transition {
	if t.Duration == 0 {
		t.Duration = transitionDurations[t.Name]
	}
	if t.Easing == "" {
		t.Easing = transitionEasings[t.Name]
		if t.Easing == "" {
			t.Easing = "ease-out"
		}
	}
	return t
}

func (t Transition) Ease(x float64) float64 {
	x = min(max(x, 0), 1)
	switch t.Easing {
	case "linear":
		return x
	case "ease-in":
		return x * x * x
	case "ease-out":
		return 1 - math.Pow(1-x, 3)
	case "ease", "ease-in-out":
		if x < 0.5 {
			return 4 * x * x * x
		}
		return 1 - math.Pow(-2*x+2, 3)/2
	}
	return x
}

type Build struct {
	Items  bool
	Effect string
}

func ParseBuild(value string) (Build, string) {
	var b Build
	for _, w := range words(unquote(strings.TrimSpace(value))) {
		switch {
		case w == "items":
			b.Items = true
		case w == "none":
			b = Build{}
		case slices.Contains(buildEffects, w):
			b.Effect = w
		default:
			all := append(append([]string{}, buildNames...), buildEffects...)
			return b, "unknown build " + strconv.Quote(w) + suggestion(w, all) + ", use items, optionally with appear, fade or slide"
		}
	}
	return b, ""
}

var lookNames = []string{"default", "zerocool"}

func LookNames() []string { return lookNames }

func LookProblem(value string) string {
	v := strings.ToLower(strings.TrimSpace(unquote(value)))
	if slices.Contains(lookNames, v) {
		return ""
	}
	return "unknown style " + strconv.Quote(value) + suggestion(v, lookNames) + ", use " + strings.Join(lookNames, " or ")
}
