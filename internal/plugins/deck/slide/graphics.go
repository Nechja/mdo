package slide

import (
	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/ui/draw"
)

type shot struct {
	image *imagecell.Image
	cells [][]draw.Cell
	bg    draw.Color
}

type PagePicture struct {
	Image      *imagecell.Image
	X, Row     int
	W, H       int
	Background draw.Color
}

type PlacedPicture struct {
	Image      *imagecell.Image
	Rect       draw.Rect
	Background draw.Color
}

func locate(rows []Row, shots []shot) []PagePicture {
	var out []PagePicture
	for _, sh := range shots {
		if len(sh.cells) == 0 || len(sh.cells[0]) == 0 {
			continue
		}
		if x, y, ok := find(rows, sh.cells); ok {
			out = append(out, PagePicture{Image: sh.image, X: x, Row: y, W: len(sh.cells[0]), H: len(sh.cells), Background: sh.bg})
		}
	}
	return out
}

func find(rows []Row, grid [][]draw.Cell) (int, int, bool) {
	first := grid[0][0]
	for y := 0; y+len(grid) <= len(rows); y++ {
		line := rows[y].Cells
		for x := 0; x+len(grid[0]) <= len(line); x++ {
			if line[x] == first && matches(rows, grid, x, y) {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

func matches(rows []Row, grid [][]draw.Cell, x, y int) bool {
	for j, want := range grid {
		line := rows[y+j].Cells
		if x+len(want) > len(line) {
			return false
		}
		for i, cell := range want {
			if line[x+i] != cell {
				return false
			}
		}
	}
	return true
}

func (p *Page) PlacedPictures(step, scroll int) []PlacedPicture {
	var out []PlacedPicture
	offset := p.Top - min(max(scroll, 0), p.MaxScroll())
	for _, pic := range p.Pictures {
		top := pic.Row + offset
		if top < p.RoomTop || top+pic.H > p.RoomTop+p.room() {
			continue
		}
		shown := true
		for j := 0; j < pic.H && shown; j++ {
			row := p.Rows[pic.Row+j]
			shown = p.visible(row, pic.X, step) && p.visible(row, pic.X+pic.W-1, step)
		}
		if shown {
			out = append(out, PlacedPicture{Image: pic.Image, Rect: draw.Rect{X: pic.X, Y: top, W: pic.W, H: pic.H}, Background: pic.Background})
		}
	}
	return out
}
