package svg

import (
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"testing"

	g "mdoffice/internal/core/diagram/graph"
)

func wellFormed(t *testing.T, doc string) []string {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(doc))
	var ids []string
	depth, roots := 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("not well-formed XML: %v\n%s", err, doc)
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if el.Name.Local != "svg" {
					t.Fatalf("root element is %q", el.Name.Local)
				}
			}
			depth++
			for _, a := range el.Attr {
				if a.Name.Local == "id" {
					ids = append(ids, a.Value)
				}
			}
		case xml.EndElement:
			depth--
		}
	}
	if roots != 1 || depth != 0 {
		t.Fatalf("want exactly one closed root, got %d roots, depth %d", roots, depth)
	}
	return ids
}

var allShapes = []g.Shape{
	g.ShapeRect, g.ShapeRound, g.ShapeStadium, g.ShapeSubroutine, g.ShapeDatabase, g.ShapeCircle, g.ShapeDoubleCircle,
	g.ShapeDiamond, g.ShapeHexagon, g.ShapeParallelogram, g.ShapeParallelogramAlt, g.ShapeTrapezoid, g.ShapeTrapezoidAlt,
	g.ShapeAsymmetric, g.ShapeStart, g.ShapeEnd, g.ShapeFork, g.ShapeNote, g.ShapeActor, g.ShapeText,
}

func kitchenSink() *g.Scene {
	s := &g.Scene{W: 120, H: 40}
	for i, shape := range allShapes {
		s.Boxes = append(s.Boxes, g.Box{
			ID: "n" + string(rune('a'+i)), Shape: shape, Rect: g.Rect{X: (i % 6) * 18, Y: (i / 6) * 8, W: 14, H: 5},
			Label: []string{"<&> \"q\" 'a'", "漢字 🙂"}, Style: g.Style{Fill: "#ff0", Stroke: "red", Dashed: i%2 == 0, Bold: i%3 == 0},
		})
	}
	s.Boxes = append(s.Boxes, g.Box{ID: "cls", Rect: g.Rect{X: 0, Y: 33, W: 20, H: 7}, Label: []string{"Animal"}, Sections: [][]string{{"+name: string"}, {"+speak() <T>"}}})
	heads := []g.Head{g.HeadNone, g.HeadArrow, g.HeadOpenArrow, g.HeadCircle, g.HeadCross, g.HeadTriangle, g.HeadDiamond,
		g.HeadDiamondOpen, g.HeadOne, g.HeadZeroOrOne, g.HeadOneOrMore, g.HeadZeroOrMore}
	for i, h := range heads {
		s.Paths = append(s.Paths, g.Path{
			Points: []g.Point{{X: 1, Y: 2 + i}, {X: 40, Y: 2 + i}, {X: 40, Y: 30}}, Head: h, Tail: heads[(i+3)%len(heads)],
			Stroke: g.Stroke(i % 4), Label: []string{"a & b"}, LabelAt: g.Point{X: 10, Y: i}, HeadLabel: "1..*", TailLabel: "<0>",
		})
	}
	s.Frames = []g.Frame{
		{ID: "grp", Rect: g.Rect{X: 0, Y: 0, W: 60, H: 20}, Title: "Group <1>", Style: g.Style{Fill: "#123"}},
		{ID: "frag", Kind: g.FrameFragment, Rect: g.Rect{X: 2, Y: 2, W: 50, H: 15}, Title: "alt & co", Dividers: []g.Divider{{Y: 8, Label: "else <x>"}}, Depth: 1},
	}
	s.Segments = []g.Segment{{From: g.Point{X: 5, Y: 0}, To: g.Point{X: 5, Y: 39}, Stroke: g.StrokeDotted}}
	s.Texts = []g.Text{{Text: "Title & more", Role: g.TextTitle}, {At: g.Point{Y: 1}, Text: "muted", Role: g.TextMuted}, {At: g.Point{Y: 2}, Text: "7", Role: g.TextNumber}}
	return s
}

func TestRenderIsWellFormedForEveryShapeHeadFrameAndAwkwardText(t *testing.T) {
	doc := Render(kitchenSink(), Options{Title: "Kitchen <sink> & \"all\""})
	wellFormed(t, doc)
	for _, want := range []string{`viewBox="0 0 1080 720"`, `role="img"`, `aria-label="Kitchen &lt;sink&gt; &amp; &quot;all&quot;"`, "<title>", "漢字 🙂", "&lt;&amp;&gt;"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the render lacks %q", want)
		}
	}
	for _, name := range []string{"arrow", "open", "circle", "cross", "triangle", "diamond", "diamond-open", "one", "zero-one", "one-many", "zero-many"} {
		if !regexp.MustCompile(`<marker id="[a-z0-9]+-` + name + `"`).MatchString(doc) {
			t.Errorf("no %s marker is defined", name)
		}
	}
	if strings.Contains(doc, "<script") || strings.Contains(doc, "href") {
		t.Fatal("the svg must be self-contained and inert")
	}
}

func TestEveryMarkerReferenceResolvesAndOnlyUsedMarkersAreDefined(t *testing.T) {
	s := &g.Scene{W: 20, H: 5, Paths: []g.Path{{Points: []g.Point{{X: 0, Y: 1}, {X: 10, Y: 1}}, Head: g.HeadArrow}}}
	doc := Render(s, Options{})
	ids := wellFormed(t, doc)
	if len(ids) != 1 {
		t.Fatalf("want only the arrow marker, got ids %v", ids)
	}
	refs := regexp.MustCompile(`url\(#([^)]+)\)`).FindAllStringSubmatch(doc, -1)
	if len(refs) != 1 || refs[0][1] != ids[0] {
		t.Fatalf("marker reference %v does not match the defined ids %v", refs, ids)
	}
}

func TestMarkerIDsDifferBetweenDiagramsSoTwoCanShareAPage(t *testing.T) {
	a := &g.Scene{W: 20, H: 5, Paths: []g.Path{{Points: []g.Point{{X: 0, Y: 1}, {X: 10, Y: 1}}, Head: g.HeadArrow}}}
	b := &g.Scene{W: 20, H: 5, Paths: []g.Path{{Points: []g.Point{{X: 0, Y: 2}, {X: 10, Y: 2}}, Head: g.HeadArrow}}}
	idsA := wellFormed(t, Render(a, Options{}))
	idsB := wellFormed(t, Render(b, Options{}))
	if idsA[0] == idsB[0] {
		t.Fatalf("two different diagrams share marker id %q", idsA[0])
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	first := Render(kitchenSink(), Options{Palette: DarkPalette()})
	for range 5 {
		if again := Render(kitchenSink(), Options{Palette: DarkPalette()}); again != first {
			t.Fatal("rendering the same scene twice gave different output")
		}
	}
}

func TestEmptyAndDegenerateScenesStillGiveValidSVG(t *testing.T) {
	for name, s := range map[string]*g.Scene{
		"nil":      nil,
		"empty":    {},
		"negative": {W: -3, H: -1, Boxes: []g.Box{{Rect: g.Rect{X: -5, Y: -5, W: 0, H: 0}}}},
		"onecell":  {W: 1, H: 1, Boxes: []g.Box{{Rect: g.Rect{W: 1, H: 1}, Shape: g.ShapeDiamond}}, Paths: []g.Path{{Points: []g.Point{{}}}, {Points: []g.Point{{}, {}}, Head: g.HeadArrow}}},
		"badpie":   {W: 10, H: 4, Wedges: []g.Wedge{{Label: "x", Value: -1}, {Label: "y"}}},
	} {
		t.Run(name, func(t *testing.T) { wellFormed(t, Render(s, Options{})) })
	}
}

func TestStyleValuesCannotBreakOutOfTheAttribute(t *testing.T) {
	s := &g.Scene{W: 20, H: 6, Boxes: []g.Box{{Rect: g.Rect{W: 10, H: 3}, Label: []string{"x"},
		Style: g.Style{Fill: `red" onload="alert(1)`, Stroke: "url(javascript:1)", Color: "#fff;background:url(x)"}}}}
	doc := Render(s, Options{})
	wellFormed(t, doc)
	for _, bad := range []string{"onload", "javascript", "url(x)"} {
		if strings.Contains(doc, bad) {
			t.Fatalf("hostile style %q reached the output:\n%s", bad, doc)
		}
	}
}

func TestPathEndsOnTheShapeItPointsAt(t *testing.T) {
	s := &g.Scene{W: 40, H: 10,
		Boxes: []g.Box{{ID: "b", Rect: g.Rect{X: 20, Y: 2, W: 10, H: 3}, Label: []string{"B"}}},
		Paths: []g.Path{{Points: []g.Point{{X: 2, Y: 3}, {X: 19, Y: 3}}}},
	}
	doc := Render(s, Options{CellW: 10, CellH: 20})
	m := regexp.MustCompile(`<path d="M25 70L([0-9.]+) 70"`).FindStringSubmatch(doc)
	if m == nil {
		t.Fatalf("no straight path found:\n%s", doc)
	}
	if m[1] != "205" && m[1] != "204.5" {
		t.Fatalf("the path ends at x=%s, want the box border at x=205", m[1])
	}
}

func TestSingleWedgeIsAFullCircleAndSharesAreFractionsOfTheWhole(t *testing.T) {
	whole := Render(&g.Scene{W: 40, H: 20, Wedges: []g.Wedge{{Label: "All", Value: 3}}}, Options{})
	wellFormed(t, whole)
	if !strings.Contains(whole, "<circle") || regexp.MustCompile(`A[0-9.]+ [0-9.]+ 0 [01] 1 `).MatchString(whole) {
		t.Fatal("a single wedge must be drawn as a full circle")
	}
	split := Render(&g.Scene{W: 40, H: 20, Wedges: []g.Wedge{{Label: "A", Value: 3}, {Label: "B", Value: 1, Index: 1}}}, Options{})
	for _, want := range []string{"75%", "25%"} {
		if !strings.Contains(split, want) {
			t.Errorf("the pie lacks %s", want)
		}
	}
	if n := len(regexp.MustCompile(`A[0-9.]+ [0-9.]+ 0 [01] 1 `).FindAllString(split, -1)); n != 2 {
		t.Fatalf("want two arcs, got %d", n)
	}
}

func TestCSSPaletteFollowsTheExportVariables(t *testing.T) {
	doc := Render(kitchenSink(), Options{Palette: CSSPalette()})
	wellFormed(t, doc)
	for _, v := range []string{"var(--bg,", "var(--text,", "var(--border,", "var(--muted,"} {
		if !strings.Contains(doc, v) {
			t.Errorf("the css palette does not use %s", v)
		}
	}
}
