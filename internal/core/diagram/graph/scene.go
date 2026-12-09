package graph

type BoxRole int

const (
	RoleNode BoxRole = iota
	RoleParticipant
	RoleNote
	RoleActivation
	RoleLegend
)

type Box struct {
	ID       string
	Role     BoxRole
	Rect     Rect
	Shape    Shape
	Label    []string
	Sections [][]string
	Style    Style
	Classes  []string
}

type Path struct {
	Edge      int
	Points    []Point
	Stroke    Stroke
	Head      Head
	Tail      Head
	Label     []string
	LabelAt   Point
	HeadLabel string
	HeadAt    Point
	TailLabel string
	TailAt    Point
}

type Divider struct {
	Y     int
	Label string
}

type FrameKind int

const (
	FrameGroup FrameKind = iota
	FrameFragment
)

type Frame struct {
	ID          string
	Kind        FrameKind
	Rect        Rect
	Title       string
	TitleOffset int
	Dividers    []Divider
	Style       Style
	Depth       int
}

type Segment struct {
	From, To Point
	Stroke   Stroke
}

type TextRole int

const (
	TextPlain TextRole = iota
	TextTitle
	TextMuted
	TextNumber
)

type Text struct {
	At   Point
	Text string
	Role TextRole
}

type Wedge struct {
	Label   string
	Value   float64
	Percent float64
	Index   int
	Rect    Rect
}

type Scene struct {
	Kind      Kind
	Direction Direction
	W, H      int
	Frames    []Frame
	Segments  []Segment
	Boxes     []Box
	Paths     []Path
	Texts     []Text
	Wedges    []Wedge
	Notes     []string
}

func (s *Scene) BoxAt(p Point) int {
	for i := len(s.Boxes) - 1; i >= 0; i-- {
		if s.Boxes[i].Rect.Contains(p) {
			return i
		}
	}
	return -1
}

func (s *Scene) BoxByID(id string) int {
	for i, b := range s.Boxes {
		if b.ID == id && b.Role == RoleNode {
			return i
		}
	}
	return -1
}
