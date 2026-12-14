package graph

type Kind int

const (
	MaxNodes    = 400
	MaxEdges    = 1500
	MaxSlices   = 1000
	MaxMessages = 1000
)

func (d *Diagram) TooLarge() bool {
	switch {
	case d == nil:
		return false
	case d.Pie != nil && len(d.Pie.Slices) > MaxSlices:
		return true
	case d.Sequence != nil && len(d.Sequence.Steps) > MaxMessages:
		return true
	}
	return len(d.Nodes) > MaxNodes || len(d.Edges) > MaxEdges
}

const (
	Flowchart Kind = iota
	Sequence
	Class
	State
	ER
	Mindmap
	Pie
	Gantt
	Timeline
	Unknown
)

var kindNames = [...]string{"flowchart", "sequence", "class", "state", "er", "mindmap", "pie", "gantt", "timeline", "unknown"}

func (k Kind) String() string {
	if k < 0 || int(k) >= len(kindNames) {
		return "unknown"
	}
	return kindNames[k]
}

type Direction int

const (
	TopDown Direction = iota
	LeftRight
	BottomUp
	RightLeft
)

var directionNames = [...]string{"TD", "LR", "BT", "RL"}

func (d Direction) String() string {
	if d < 0 || int(d) >= len(directionNames) {
		return "TD"
	}
	return directionNames[d]
}

func (d Direction) Horizontal() bool { return d == LeftRight || d == RightLeft }

type Shape int

const (
	ShapeRect Shape = iota
	ShapeRound
	ShapeStadium
	ShapeSubroutine
	ShapeDatabase
	ShapeCircle
	ShapeDoubleCircle
	ShapeDiamond
	ShapeHexagon
	ShapeParallelogram
	ShapeParallelogramAlt
	ShapeTrapezoid
	ShapeTrapezoidAlt
	ShapeAsymmetric
	ShapeStart
	ShapeEnd
	ShapeFork
	ShapeNote
	ShapeActor
	ShapeText
)

type Stroke int

const (
	StrokeSolid Stroke = iota
	StrokeDotted
	StrokeThick
	StrokeInvisible
)

type Head int

const (
	HeadNone Head = iota
	HeadArrow
	HeadOpenArrow
	HeadCircle
	HeadCross
	HeadTriangle
	HeadDiamond
	HeadDiamondOpen
	HeadOne
	HeadZeroOrOne
	HeadOneOrMore
	HeadZeroOrMore
)

type Style struct {
	Fill   string
	Stroke string
	Color  string
	Dashed bool
	Bold   bool
}

func (s Style) Empty() bool { return s == Style{} }

func (s Style) Over(base Style) Style {
	if s.Fill == "" {
		s.Fill = base.Fill
	}
	if s.Stroke == "" {
		s.Stroke = base.Stroke
	}
	if s.Color == "" {
		s.Color = base.Color
	}
	s.Dashed = s.Dashed || base.Dashed
	s.Bold = s.Bold || base.Bold
	return s
}

type Point struct{ X, Y int }

type Rect struct{ X, Y, W, H int }

func (r Rect) Right() int  { return r.X + r.W }
func (r Rect) Bottom() int { return r.Y + r.H }
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.X < r.Right() && p.Y >= r.Y && p.Y < r.Bottom()
}

func (r Rect) Overlaps(o Rect) bool {
	return r.X < o.Right() && o.X < r.Right() && r.Y < o.Bottom() && o.Y < r.Bottom()
}

func (r Rect) Center() Point { return Point{r.X + r.W/2, r.Y + r.H/2} }

type Node struct {
	ID       string
	Label    string
	Shape    Shape
	Classes  []string
	Style    Style
	Sections [][]string
	Parent   string
	Pin      *Point
	Line     int
	Implicit bool
}

type Edge struct {
	From, To   string
	Label      string
	Stroke     Stroke
	Head, Tail Head
	HeadLabel  string
	TailLabel  string
	MinLength  int
	Line       int
}

type Group struct {
	ID        string
	Label     string
	Parent    string
	Direction *Direction
	Line      int
}

type Problem struct {
	Line        int
	Column      int
	Message     string
	Unsupported bool
}

type Diagram struct {
	Kind      Kind
	Direction Direction
	Title     string
	Nodes     []*Node
	Edges     []*Edge
	Groups    []*Group
	Classes   map[string]Style
	Sequence  *SequenceModel
	Pie       *PieModel
	Problems  []Problem
}

func (d *Diagram) Node(id string) *Node {
	for _, n := range d.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func (d *Diagram) Group(id string) *Group {
	for _, g := range d.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

func (d *Diagram) NodeStyle(n *Node) Style {
	s := n.Style
	for i := len(n.Classes) - 1; i >= 0; i-- {
		s = s.Over(d.Classes[n.Classes[i]])
	}
	return s.Over(d.Classes["default"])
}

type Participant struct {
	ID    string
	Label string
	Actor bool
	Line  int
}

type Message struct {
	From, To   string
	Text       string
	Stroke     Stroke
	Head       Head
	Tail       Head
	Activate   bool
	Deactivate bool
	Line       int
}

type NoteSide int

const (
	NoteRight NoteSide = iota
	NoteLeft
	NoteOver
)

type Note struct {
	Over []string
	Side NoteSide
	Text string
	Line int
}

type Step struct {
	Message    *Message
	Note       *Note
	Activate   string
	Deactivate string
}

type Section struct {
	Label string
	At    int
}

type Fragment struct {
	Kind     string
	Label    string
	Start    int
	End      int
	Sections []Section
	Line     int
}

type SequenceModel struct {
	Participants []*Participant
	Steps        []Step
	Fragments    []Fragment
	Autonumber   bool
}

type Slice struct {
	Label string
	Value float64
}

type PieModel struct {
	Slices   []Slice
	ShowData bool
}
