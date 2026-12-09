package draw

import (
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

func TestGraphicsReserveCellsAndHideWhenCoveredOrClipped(t *testing.T) {
	f := NewFrame(20, 10, theme.NewRegistry().GetOrDefault(""), icons.New("ascii"))
	c := f.Canvas()
	bg := RGB(1, 2, 3)
	c.Fill(c.Bounds(), Style{BG: bg})
	c.Text(2, 2, "text under", Style{})
	payload := func() []byte { return []byte{1} }
	c.Graphic(Rect{X: 2, Y: 2, W: 4, H: 2}, 1, payload)
	c.Graphic(Rect{X: 10, Y: 2, W: 4, H: 2}, 2, payload)
	c.Sub(Rect{X: 0, Y: 6, W: 20, H: 2}).Graphic(Rect{X: 0, Y: -1, W: 4, H: 3}, 3, payload)
	c.Text(11, 3, "menu", Style{})
	got := map[uint32]Graphic{}
	for _, g := range f.Graphics() {
		got[g.ID] = g
	}
	if g := got[1]; g.Hidden || g.Rect != (Rect{X: 2, Y: 2, W: 4, H: 2}) {
		t.Fatalf("graphic 1 = %+v", g)
	}
	if !got[2].Hidden || !got[3].Hidden {
		t.Fatalf("covered and clipped graphics should be hidden: %+v %+v", got[2], got[3])
	}
	if cell := f.CellAt(3, 3); cell.Text != " " || cell.Style.Attr&Conceal == 0 || cell.Style.BG != bg {
		t.Fatalf("a shown graphic keeps a concealed blank on the background: %+v", cell)
	}
	if cell := f.CellAt(10, 2); cell.Style.Attr&Conceal != 0 {
		t.Fatalf("a hidden graphic leaves plain blanks so the terminal repaints them: %+v", cell)
	}
}
