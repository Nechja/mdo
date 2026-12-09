package mermaid

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/diagram/graph"
)

func parse(src string) *graph.Diagram { return Parse(strings.Split(src, "\n")) }

func edgeList(d *graph.Diagram) string {
	parts := make([]string, len(d.Edges))
	for i, e := range d.Edges {
		parts[i] = e.From + ">" + e.To
		if e.Label != "" {
			parts[i] += ":" + e.Label
		}
	}
	return strings.Join(parts, " ")
}

func mustNode(t *testing.T, d *graph.Diagram, id string) *graph.Node {
	t.Helper()
	n := d.Node(id)
	if n == nil {
		t.Fatalf("no node %q in %v", id, nodeIDs(d))
	}
	return n
}

func nodeIDs(d *graph.Diagram) []string {
	var ids []string
	for _, n := range d.Nodes {
		ids = append(ids, n.ID)
	}
	return ids
}

func noProblems(t *testing.T, d *graph.Diagram) {
	t.Helper()
	if len(d.Problems) > 0 {
		t.Fatalf("unexpected problems: %+v", d.Problems)
	}
}

func TestFlowchartShapesAndQuotedLabels(t *testing.T) {
	d := parse("flowchart LR\n" +
		"  a[rect] --> b(round) --> c([stadium]) --> d[[sub]] --> e[(db)] --> f((circle)) --> g(((double)))\n" +
		"  h{diamond} --> i{{hex}} --> j[/lean/] --> k[\\alt\\] --> l[/trap\\] --> m[\\inv/] --> n>flag]\n" +
		`  o["has [brackets] and (parens)"] --> p["a #quot;quote#quot;<br/>second"]` + "\n" +
		"  q@{ shape: cyl, label: \"Store\" } --> r[\"`**bold** md`\"]")
	noProblems(t, d)
	want := map[string]graph.Shape{
		"a": graph.ShapeRect, "b": graph.ShapeRound, "c": graph.ShapeStadium, "d": graph.ShapeSubroutine,
		"e": graph.ShapeDatabase, "f": graph.ShapeCircle, "g": graph.ShapeDoubleCircle, "h": graph.ShapeDiamond,
		"i": graph.ShapeHexagon, "j": graph.ShapeParallelogram, "k": graph.ShapeParallelogramAlt,
		"l": graph.ShapeTrapezoid, "m": graph.ShapeTrapezoidAlt, "n": graph.ShapeAsymmetric, "q": graph.ShapeDatabase,
	}
	for id, shape := range want {
		if got := mustNode(t, d, id).Shape; got != shape {
			t.Errorf("%s: shape %d, want %d", id, got, shape)
		}
	}
	if got := mustNode(t, d, "o").Label; got != "has [brackets] and (parens)" {
		t.Errorf("quoted label %q", got)
	}
	if got := mustNode(t, d, "p").Label; got != "a \"quote\"\nsecond" {
		t.Errorf("entities and <br/> gave %q", got)
	}
	if got := mustNode(t, d, "q").Label; got != "Store" {
		t.Errorf("@{} label %q", got)
	}
	if got := mustNode(t, d, "r").Label; got != "bold md" {
		t.Errorf("markdown string label %q", got)
	}
	if len(d.Edges) != 14 {
		t.Errorf("chains gave %d edges: %s", len(d.Edges), edgeList(d))
	}
}

func TestFlowchartLinkKinds(t *testing.T) {
	cases := []struct {
		link       string
		stroke     graph.Stroke
		head, tail graph.Head
		length     int
		label      string
	}{
		{"-->", graph.StrokeSolid, graph.HeadArrow, graph.HeadNone, 1, ""},
		{"---", graph.StrokeSolid, graph.HeadNone, graph.HeadNone, 1, ""},
		{"---->", graph.StrokeSolid, graph.HeadArrow, graph.HeadNone, 3, ""},
		{"-.->", graph.StrokeDotted, graph.HeadArrow, graph.HeadNone, 1, ""},
		{"-..->", graph.StrokeDotted, graph.HeadArrow, graph.HeadNone, 2, ""},
		{"-.-", graph.StrokeDotted, graph.HeadNone, graph.HeadNone, 1, ""},
		{"==>", graph.StrokeThick, graph.HeadArrow, graph.HeadNone, 1, ""},
		{"===", graph.StrokeThick, graph.HeadNone, graph.HeadNone, 1, ""},
		{"--o", graph.StrokeSolid, graph.HeadCircle, graph.HeadNone, 1, ""},
		{"--x", graph.StrokeSolid, graph.HeadCross, graph.HeadNone, 1, ""},
		{"<-->", graph.StrokeSolid, graph.HeadArrow, graph.HeadArrow, 1, ""},
		{"o--o", graph.StrokeSolid, graph.HeadCircle, graph.HeadCircle, 1, ""},
		{"x--x", graph.StrokeSolid, graph.HeadCross, graph.HeadCross, 1, ""},
		{"~~~", graph.StrokeInvisible, graph.HeadNone, graph.HeadNone, 1, ""},
		{"-->|yes|", graph.StrokeSolid, graph.HeadArrow, graph.HeadNone, 1, "yes"},
		{`-->|"a|b"|`, graph.StrokeSolid, graph.HeadArrow, graph.HeadNone, 1, "a|b"},
		{"-- some text -->", graph.StrokeSolid, graph.HeadArrow, graph.HeadNone, 1, "some text"},
		{"-- some text ---", graph.StrokeSolid, graph.HeadNone, graph.HeadNone, 1, "some text"},
		{"-. maybe .->", graph.StrokeDotted, graph.HeadArrow, graph.HeadNone, 1, "maybe"},
		{"== strong ==>", graph.StrokeThick, graph.HeadArrow, graph.HeadNone, 1, "strong"},
	}
	for _, c := range cases {
		for _, spaced := range []bool{true, false} {
			src := "graph TD\nA " + c.link + " B"
			if !spaced {
				if c.tail != graph.HeadNone && c.tail != graph.HeadArrow {
					continue
				}
				src = "graph TD\nA" + c.link + "B"
			}
			d := parse(src)
			if len(d.Problems) > 0 || len(d.Edges) != 1 {
				t.Errorf("%q: problems %+v edges %s", src, d.Problems, edgeList(d))
				continue
			}
			e := d.Edges[0]
			if e.From != "A" || e.To != "B" || e.Stroke != c.stroke || e.Head != c.head || e.Tail != c.tail || e.MinLength != c.length || e.Label != c.label {
				t.Errorf("%q: got %+v", src, *e)
			}
		}
	}
}

func TestFlowchartAmpersandChainsExpandInOrder(t *testing.T) {
	d := parse("graph LR\n  A & B --> C & D --> E")
	noProblems(t, d)
	if got := edgeList(d); got != "A>C A>D B>C B>D C>E D>E" {
		t.Fatalf("edges %s", got)
	}
	if got := strings.Join(nodeIDs(d), ","); got != "A,B,C,D,E" {
		t.Fatalf("node order %s", got)
	}
}

func TestFlowchartIDsWithHyphensAndDotsDoNotSwallowArrows(t *testing.T) {
	d := parse("graph LR\n  web-server-->db.main\n  a-.->b\n  c---d")
	noProblems(t, d)
	if got := edgeList(d); got != "web-server>db.main a>b c>d" {
		t.Fatalf("edges %s", got)
	}
}

func TestSubgraphsNestAndClaimNodesInnerFirst(t *testing.T) {
	d := parse("flowchart TB\n" +
		"  outside --> a1\n" +
		"  subgraph outer [Outer box]\n" +
		"    direction LR\n" +
		"    a1 --> a2\n" +
		"    subgraph inner\n" +
		"      a2 --> b1\n" +
		"    end\n" +
		"  end\n" +
		"  subgraph \"Quoted title\"\n" +
		"    b1 --> c1\n" +
		"  end\n" +
		"  inner --> outside")
	noProblems(t, d)
	parents := map[string]string{"outside": "", "a1": "outer", "a2": "inner", "b1": "inner", "c1": "subGraph0"}
	for id, want := range parents {
		if got := mustNode(t, d, id).Parent; got != want {
			t.Errorf("%s parent %q, want %q", id, got, want)
		}
	}
	outer, inner, quoted := d.Group("outer"), d.Group("inner"), d.Group("subGraph0")
	if outer == nil || inner == nil || quoted == nil {
		t.Fatalf("groups %+v", d.Groups)
	}
	if outer.Label != "Outer box" || inner.Parent != "outer" || quoted.Label != "Quoted title" {
		t.Errorf("groups: %+v %+v %+v", *outer, *inner, *quoted)
	}
	if outer.Direction == nil || *outer.Direction != graph.LeftRight {
		t.Errorf("direction inside a subgraph is lost")
	}
	if d.Node("inner") != nil {
		t.Errorf("an edge to a subgraph made a node of it")
	}
	if last := d.Edges[len(d.Edges)-1]; last.From != "inner" || last.To != "outside" {
		t.Errorf("the edge from the subgraph is %+v", *last)
	}
}

func TestClassesAndStyles(t *testing.T) {
	d := parse("graph TD\n" +
		"  A:::hot --> B\n" +
		"  class B,C cold\n" +
		"  C\n" +
		"  classDef hot fill:#f96,stroke:#333,stroke-width:4px,color:white\n" +
		"  classDef cold fill:rgb(0, 128, 255),stroke-dasharray: 5 5\n" +
		"  style B fill:#ABCDEF,font-weight:bold")
	noProblems(t, d)
	if got := d.Classes["hot"]; got.Fill != "#ff9966" || got.Stroke != "#333333" || got.Color != "#ffffff" {
		t.Errorf("hot = %+v", got)
	}
	if got := d.Classes["cold"]; got.Fill != "#0080ff" || !got.Dashed {
		t.Errorf("cold = %+v", got)
	}
	b := mustNode(t, d, "B")
	if len(b.Classes) != 1 || b.Classes[0] != "cold" || b.Style.Fill != "#abcdef" || !b.Style.Bold {
		t.Errorf("B = %+v", *b)
	}
	if s := d.NodeStyle(b); s.Fill != "#abcdef" || !s.Dashed {
		t.Errorf("an inline style must win over its class and keep the rest: %+v", s)
	}
	if a := mustNode(t, d, "A"); len(a.Classes) != 1 || a.Classes[0] != "hot" {
		t.Errorf("A classes %v", a.Classes)
	}
}

func TestProblemsPointAtTheirLineAndKeepTheRest(t *testing.T) {
	d := parse("flowchart LR\n  A --> B\n  C -->\n  D ?? E\n  subgraph s\n  F --> G\n  end\n  end\n  subgraph open\n  H")
	if len(d.Edges) != 2 {
		t.Fatalf("good lines were lost: %s", edgeList(d))
	}
	want := map[int]string{2: "expected a node after the arrow", 3: "expected an arrow like --> after D", 7: "end without a subgraph to close", 8: "subgraph open is never closed: add end"}
	for _, p := range d.Problems {
		if msg, ok := want[p.Line]; ok && msg == p.Message {
			delete(want, p.Line)
		}
	}
	if len(want) > 0 {
		t.Fatalf("missing problems %v in %+v", want, d.Problems)
	}
	for _, p := range d.Problems {
		if p.Line == 2 && p.Column != 8 {
			t.Errorf("the dangling arrow problem is at column %d, want 8", p.Column)
		}
	}
}

func TestHeadersFrontMatterAndPins(t *testing.T) {
	d := parse("---\ntitle: My flow\n---\n%%{init: {'theme':'dark'}}%%\n\ngraph RL;A-->B;B-->C\n%% mdo: pos A 4 -2\n%% mdo: pos ghost 1 1\n%% mdo: something else")
	noProblems(t, d)
	if d.Title != "My flow" || d.Direction != graph.RightLeft || len(d.Edges) != 2 {
		t.Fatalf("title %q dir %v edges %s", d.Title, d.Direction, edgeList(d))
	}
	if pin := mustNode(t, d, "A").Pin; pin == nil || *pin != (graph.Point{X: 4, Y: -2}) {
		t.Fatalf("pin %v", pin)
	}
	for _, src := range []string{"gantt\n title x", "journey\n title y", "timeline\n 2020 : x"} {
		d := parse(src)
		if len(d.Problems) != 1 || !d.Problems[0].Unsupported {
			t.Errorf("%q: %+v", src, d.Problems)
		}
	}
	if d := parse("grahp TD\nA-->B"); d.Kind != graph.Unknown || len(d.Problems) != 1 || d.Problems[0].Unsupported {
		t.Errorf("a misspelt header: %+v", d.Problems)
	}
}

func TestSequenceDiagram(t *testing.T) {
	d := parse("sequenceDiagram\n" +
		"  title Login\n" +
		"  autonumber\n" +
		"  actor U as User\n" +
		"  participant API as Auth API\n" +
		"  U->>+API: POST /login\n" +
		"  API-->>-U: 200 OK\n" +
		"  loop every minute\n" +
		"    U-)API: ping\n" +
		"  end\n" +
		"  alt good password\n" +
		"    API->>DB: read\n" +
		"  else bad\n" +
		"    API--xU: denied\n" +
		"  end\n" +
		"  Note over U,API: handshake\n" +
		"  note left of DB: cold\n" +
		"  U->API: plain\n" +
		"  U-->API: dotted")
	noProblems(t, d)
	s := d.Sequence
	if d.Title != "Login" || !s.Autonumber || len(s.Participants) != 3 {
		t.Fatalf("title %q autonumber %v participants %d", d.Title, s.Autonumber, len(s.Participants))
	}
	if p := s.Participants[0]; p.ID != "U" || p.Label != "User" || !p.Actor {
		t.Errorf("actor %+v", *p)
	}
	if p := s.Participants[1]; p.Label != "Auth API" || p.Actor {
		t.Errorf("participant %+v", *p)
	}
	if p := s.Participants[2]; p.ID != "DB" {
		t.Errorf("implicit participant %+v", *p)
	}
	want := []struct {
		from, to, text string
		stroke         graph.Stroke
		head           graph.Head
	}{
		{"U", "API", "POST /login", graph.StrokeSolid, graph.HeadArrow},
		{"API", "U", "200 OK", graph.StrokeDotted, graph.HeadArrow},
		{"U", "API", "ping", graph.StrokeSolid, graph.HeadOpenArrow},
		{"API", "DB", "read", graph.StrokeSolid, graph.HeadArrow},
		{"API", "U", "denied", graph.StrokeDotted, graph.HeadCross},
		{"U", "API", "plain", graph.StrokeSolid, graph.HeadNone},
		{"U", "API", "dotted", graph.StrokeDotted, graph.HeadNone},
	}
	var messages []*graph.Message
	var notes []*graph.Note
	for _, step := range s.Steps {
		if step.Message != nil {
			messages = append(messages, step.Message)
		}
		if step.Note != nil {
			notes = append(notes, step.Note)
		}
	}
	if len(messages) != len(want) {
		t.Fatalf("%d messages", len(messages))
	}
	for i, w := range want {
		m := messages[i]
		if m.From != w.from || m.To != w.to || m.Text != w.text || m.Stroke != w.stroke || m.Head != w.head {
			t.Errorf("message %d = %+v", i, *m)
		}
	}
	if !messages[0].Activate || !messages[1].Deactivate {
		t.Errorf("activation suffixes lost")
	}
	if len(notes) != 2 || notes[0].Side != graph.NoteOver || len(notes[0].Over) != 2 || notes[1].Side != graph.NoteLeft {
		t.Errorf("notes %+v", notes)
	}
	if len(s.Fragments) != 2 {
		t.Fatalf("fragments %+v", s.Fragments)
	}
	loop, alt := s.Fragments[0], s.Fragments[1]
	if loop.Kind != "loop" || loop.Label != "every minute" || loop.Start != 2 || loop.End != 3 {
		t.Errorf("loop %+v", loop)
	}
	if alt.Kind != "alt" || alt.Start != 3 || alt.End != 5 || len(alt.Sections) != 1 || alt.Sections[0].At != 4 || alt.Sections[0].Label != "bad" {
		t.Errorf("alt %+v", alt)
	}
}

func TestClassDiagram(t *testing.T) {
	d := parse("classDiagram\n" +
		"  direction LR\n" +
		"  class Animal {\n" +
		"    <<interface>>\n" +
		"    +String name\n" +
		"    +eat(food) bool\n" +
		"  }\n" +
		"  Animal <|-- Duck\n" +
		"  Duck \"1\" *-- \"many\" Feather : has\n" +
		"  Duck : +swim()\n" +
		"  Duck : -int age\n" +
		"  class Box~T~\n" +
		"  Box ..> Animal\n" +
		"  Pond o-- Duck\n" +
		"  Toy ..|> Animal")
	noProblems(t, d)
	animal := mustNode(t, d, "Animal")
	if animal.Label != "<<interface>>\nAnimal" || len(animal.Sections) != 2 || animal.Sections[0][0] != "+String name" || animal.Sections[1][0] != "+eat(food) bool" {
		t.Errorf("Animal %+v", *animal)
	}
	duck := mustNode(t, d, "Duck")
	if len(duck.Sections) != 2 || len(duck.Sections[0]) != 1 || duck.Sections[0][0] != "-int age" || duck.Sections[1][0] != "+swim()" {
		t.Errorf("Duck %+v", duck.Sections)
	}
	if box := mustNode(t, d, "Box"); box.Label != "Box<T>" {
		t.Errorf("generic label %q", box.Label)
	}
	e := d.Edges
	if len(e) != 5 {
		t.Fatalf("edges %s", edgeList(d))
	}
	if e[0].From != "Animal" || e[0].To != "Duck" || e[0].Tail != graph.HeadTriangle || e[0].Head != graph.HeadNone {
		t.Errorf("inheritance %+v", *e[0])
	}
	if e[1].Tail != graph.HeadDiamond || e[1].TailLabel != "1" || e[1].HeadLabel != "many" || e[1].Label != "has" {
		t.Errorf("composition %+v", *e[1])
	}
	if e[2].Stroke != graph.StrokeDotted || e[2].Head != graph.HeadArrow {
		t.Errorf("dependency %+v", *e[2])
	}
	if e[3].Tail != graph.HeadDiamondOpen || e[4].Head != graph.HeadTriangle || e[4].Stroke != graph.StrokeDotted {
		t.Errorf("aggregation/realisation %+v %+v", *e[3], *e[4])
	}
}

func TestStateDiagramScopesStartAndEnd(t *testing.T) {
	d := parse("stateDiagram-v2\n" +
		"  direction LR\n" +
		"  [*] --> Idle\n" +
		"  Idle --> Busy : start\n" +
		"  state Busy {\n" +
		"    [*] --> Work\n" +
		"    Work --> [*]\n" +
		"  }\n" +
		"  Busy --> [*]\n" +
		"  state \"Waiting a while\" as Wait\n" +
		"  state split <<fork>>\n" +
		"  state pick <<choice>>\n" +
		"  Idle : resting\n" +
		"  note right of Idle : a note\n" +
		"  note left of Wait\n" +
		"    two\n" +
		"    lines\n" +
		"  end note")
	noProblems(t, d)
	if d.Direction != graph.LeftRight {
		t.Errorf("direction %v", d.Direction)
	}
	for id, shape := range map[string]graph.Shape{
		"[*]start": graph.ShapeStart, "[*]end": graph.ShapeEnd, "Busy/[*]start": graph.ShapeStart,
		"Busy/[*]end": graph.ShapeEnd, "split": graph.ShapeFork, "pick": graph.ShapeDiamond, "Idle": graph.ShapeRound,
	} {
		if got := mustNode(t, d, id).Shape; got != shape {
			t.Errorf("%s shape %d want %d", id, got, shape)
		}
	}
	if mustNode(t, d, "Busy/[*]start").Parent != "Busy" || mustNode(t, d, "Work").Parent != "Busy" {
		t.Errorf("composite children lost their parent")
	}
	if d.Node("Busy") != nil || d.Group("Busy") == nil {
		t.Errorf("a composite state must be a group, not a node")
	}
	if got := mustNode(t, d, "Wait").Label; got != "Waiting a while" {
		t.Errorf("described state %q", got)
	}
	if got := mustNode(t, d, "Idle").Label; got != "resting" {
		t.Errorf("description %q", got)
	}
	if got := mustNode(t, d, "note2").Label; got != "two\nlines" {
		t.Errorf("multi-line note %q", got)
	}
	if got := edgeList(d); got != "[*]start>Idle Idle>Busy:start Busy/[*]start>Work Work>Busy/[*]end Busy>[*]end Idle>note1 Wait>note2" {
		t.Errorf("edges %s", got)
	}
}

func TestERDiagram(t *testing.T) {
	d := parse("erDiagram\n" +
		"  CUSTOMER ||--o{ ORDER : places\n" +
		"  ORDER ||--|{ LINE-ITEM : \"contains\"\n" +
		"  CUSTOMER }|..|| DELIVERY-ADDRESS : uses\n" +
		"  PERSON |o--o| PASSPORT : holds\n" +
		"  CUSTOMER {\n" +
		"    string name PK \"the full name\"\n" +
		"    int age\n" +
		"  }\n" +
		"  p[\"Person\"] {\n" +
		"    string id\n" +
		"  }\n" +
		"  CAR one or more to zero or many DRIVER : drives")
	noProblems(t, d)
	e := d.Edges
	if len(e) != 5 {
		t.Fatalf("edges %s", edgeList(d))
	}
	checks := []struct{ tail, head graph.Head }{
		{graph.HeadOne, graph.HeadZeroOrMore}, {graph.HeadOne, graph.HeadOneOrMore},
		{graph.HeadOneOrMore, graph.HeadOne}, {graph.HeadZeroOrOne, graph.HeadZeroOrOne},
		{graph.HeadOneOrMore, graph.HeadZeroOrMore},
	}
	for i, c := range checks {
		if e[i].Tail != c.tail || e[i].Head != c.head {
			t.Errorf("edge %d %+v", i, *e[i])
		}
	}
	if e[1].Label != "contains" || e[2].Stroke != graph.StrokeDotted {
		t.Errorf("label/stroke %+v %+v", *e[1], *e[2])
	}
	c := mustNode(t, d, "CUSTOMER")
	if len(c.Sections) != 1 || strings.Join(c.Sections[0], "|") != "string name PK|int age" {
		t.Errorf("attributes %v", c.Sections)
	}
	if mustNode(t, d, "p").Label != "Person" {
		t.Errorf("alias lost")
	}
}

func TestMindmapAndPie(t *testing.T) {
	d := parse("mindmap\n  root((Plan))\n    Goals\n      g1[Ship it]\n    Risks\n  ::icon(fa fa-book)\n      r1))Bang((")
	noProblems(t, d)
	if got := edgeList(d); got != "root>m1 m1>g1 root>m2 m2>r1" {
		t.Fatalf("tree %s", got)
	}
	if mustNode(t, d, "root").Shape != graph.ShapeCircle || mustNode(t, d, "g1").Label != "Ship it" {
		t.Errorf("mindmap nodes %v", nodeIDs(d))
	}
	p := parse("pie showData\n  title Pets\n  \"Dogs\" : 386\n  \"Cats\" : 85.5\n  \"Rats\" : -3")
	if p.Title != "Pets" || !p.Pie.ShowData || len(p.Pie.Slices) != 2 || p.Pie.Slices[1].Value != 85.5 {
		t.Errorf("pie %+v %+v", p.Pie, p.Title)
	}
	if len(p.Problems) != 1 || p.Problems[0].Line != 4 {
		t.Errorf("negative slice: %+v", p.Problems)
	}
}

func TestQuoteLabelRoundTrips(t *testing.T) {
	for _, label := range []string{"plain", "with space", "a [b] (c)", `say "hi"`, "pipe | here", "two\nlines", "end", "#35; literal", "a<b>c", "x;y", "50% off", "", " padded "} {
		d := parse("graph TD\nA[" + QuoteLabel(label) + "]")
		want := strings.TrimSpace(label)
		if len(d.Problems) > 0 || d.Node("A") == nil || d.Node("A").Label != want {
			t.Errorf("%q quoted as %q parses to %+v %+v", label, QuoteLabel(label), d.Nodes, d.Problems)
		}
	}
}

func TestDeterministic(t *testing.T) {
	src := "graph LR\n  A & B --> C & D\n  classDef x fill:#fff\n  class A,B,C x\n  subgraph s\n  C --> E\n  end"
	first := fmt.Sprintf("%+v", dumpModel(parse(src)))
	for range 20 {
		if got := fmt.Sprintf("%+v", dumpModel(parse(src))); got != first {
			t.Fatalf("parse is not deterministic")
		}
	}
}

func dumpModel(d *graph.Diagram) []string {
	var out []string
	for _, n := range d.Nodes {
		out = append(out, fmt.Sprintf("%+v", *n))
	}
	for _, e := range d.Edges {
		out = append(out, fmt.Sprintf("%+v", *e))
	}
	for _, g := range d.Groups {
		out = append(out, fmt.Sprintf("%+v", *g))
	}
	return out
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"graph TD\nA-->B", "flowchart LR\n  a[x] -- t --> b((y)) & c{z}\n subgraph s [S]\n d\n end",
		"sequenceDiagram\nA->>+B: hi\nloop x\nB-->>-A: yo\nend\nNote over A,B: n",
		"classDiagram\nclass A {\n+x\n}\nA <|-- B : y", "stateDiagram-v2\n[*] --> A\nstate A {\n[*] --> B\n}\nnote left of A\nx\nend note",
		"erDiagram\nA ||--o{ B : r\nA {\nstring x\n}", "mindmap\n r((x))\n  a\n   b", "pie title x\n\"a\" : 1",
		"graph\nA@{ shape: cyl }-.->B[\"#quot;\"]", "%% mdo: pos A 1 2\ngraph\nA", "---\ntitle: t\n---\ngraph RL;A-->B",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, src string) {
		lines := strings.Split(src, "\n")
		d, s := Analyze(lines)
		if d == nil || s == nil {
			t.Fatal("nil result")
		}
		for _, p := range d.Problems {
			if p.Line < 0 || p.Line >= max(1, len(lines)) {
				t.Fatalf("problem line %d out of range for %d lines", p.Line, len(lines))
			}
		}
		for _, e := range d.Edges {
			if e.From == "" || e.To == "" {
				t.Fatalf("edge with an empty end %+v", *e)
			}
		}
		for _, st := range s.Statements {
			if st.Line < 0 || st.Line >= len(lines) || st.Span.Start < 0 || st.Span.End > len(lines[st.Line]) || st.Span.Start > st.Span.End {
				t.Fatalf("bad statement span %+v", st)
			}
		}
	})
}

func BenchmarkParseThousandLineFlowchart(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("flowchart TD\n")
	for i := range 1000 {
		fmt.Fprintf(&sb, "  n%d[Step %d] -->|go| n%d{Check %d}\n", i, i, i+1, i+1)
	}
	lines := strings.Split(sb.String(), "\n")
	b.ResetTimer()
	for range b.N {
		Parse(lines)
	}
}
