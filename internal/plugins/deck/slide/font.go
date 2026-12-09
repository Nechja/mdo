package slide

import (
	"strings"
	"unicode"
)

type bigFont struct {
	height int
	gap    int
	glyphs map[rune][]string
}

const (
	halfNone = iota
	halfTop
	halfBottom
	halfBoth
)

var halfBlocks = [...]string{halfTop: "▀", halfBottom: "▄", halfBoth: "█"}

func parseFont(height int, source string) *bigFont {
	f := &bigFont{height: height, gap: 1, glyphs: map[rune][]string{}}
	for _, entry := range strings.Split(strings.TrimSpace(source), "\n") {
		entry = strings.TrimSpace(entry)
		r := []rune(entry)[0]
		rows := strings.Split(strings.TrimSpace(string([]rune(entry)[1:])), "/")
		f.glyphs[r] = rows
	}
	return f
}

var largeFont = parseFont(7, `
A .###./#...#/#...#/#####/#...#/#...#/#...#
B ####./#...#/#...#/####./#...#/#...#/####.
C .###./#...#/#..../#..../#..../#...#/.###.
D ####./#...#/#...#/#...#/#...#/#...#/####.
E #####/#..../#..../####./#..../#..../#####
F #####/#..../#..../####./#..../#..../#....
G .###./#...#/#..../#.###/#...#/#...#/.###.
H #...#/#...#/#...#/#####/#...#/#...#/#...#
I ###/.#./.#./.#./.#./.#./###
J ..###/...#./...#./...#./...#./#..#./.##..
K #...#/#..#./#.#../##.../#.#../#..#./#...#
L #..../#..../#..../#..../#..../#..../#####
M #...#/##.##/#.#.#/#.#.#/#...#/#...#/#...#
N #...#/##..#/#.#.#/#..##/#...#/#...#/#...#
O .###./#...#/#...#/#...#/#...#/#...#/.###.
P ####./#...#/#...#/####./#..../#..../#....
Q .###./#...#/#...#/#...#/#.#.#/#..#./.##.#
R ####./#...#/#...#/####./#.#../#..#./#...#
S .####/#..../#..../.###./....#/....#/####.
T #####/..#../..#../..#../..#../..#../..#..
U #...#/#...#/#...#/#...#/#...#/#...#/.###.
V #...#/#...#/#...#/#...#/#...#/.#.#./..#..
W #...#/#...#/#...#/#.#.#/#.#.#/##.##/#...#
X #...#/#...#/.#.#./..#../.#.#./#...#/#...#
Y #...#/#...#/.#.#./..#../..#../..#../..#..
Z #####/....#/...#./..#../.#.../#..../#####
0 .###./#...#/#..##/#.#.#/##..#/#...#/.###.
1 ..#../.##../..#../..#../..#../..#../.###.
2 .###./#...#/....#/...#./..#../.#.../#####
3 ####./....#/....#/.###./....#/....#/####.
4 ...#./..##./.#.#./#..#./#####/...#./...#.
5 #####/#..../####./....#/....#/#...#/.###.
6 .###./#..../#..../####./#...#/#...#/.###.
7 #####/....#/...#./..#../.#.../.#.../.#...
8 .###./#...#/#...#/.###./#...#/#...#/.###.
9 .###./#...#/#...#/.####/....#/....#/.###.
. ././././././#
, ../../../../../.#/#.
! #/#/#/#/#/./#
? .###./#...#/....#/...#./..#../...../..#..
: ././#/././#/.
; ../../.#/../../.#/#.
- ..../..../..../####/..../..../....
+ ...../..#../..#../#####/..#../..#../.....
' #/#/././././.
" #.#/#.#/.../.../.../.../...
/ ....#/....#/...#./..#../.#.../#..../#....
( .#/#./#./#./#./#./.#
) #./.#/.#/.#/.#/.#/#.
& .##../#..#./#.#../.#.../#.#.#/#..#./.##.#
# .#.#./.#.#./#####/.#.#./#####/.#.#./.#.#.
= ..../..../####/..../####/..../....
_ ...../...../...../...../...../...../#####
* ...../#.#.#/.###./#####/.###./#.#.#/.....
% ##..#/##..#/...#./..#../.#.../#..##/#..##
$ ..#../.####/#.#../.###./..#.#/####./..#..
€ ..###/.#.../####./.#.../####./.#.../..###
< ...#/..#./.#../#.../.#../..#./...#
> #.../.#../..#./...#/..#./.#../#...
`)

var smallFont = parseFont(5, `
A .#./#.#/###/#.#/#.#
B ##./#.#/##./#.#/##.
C .##/#../#../#../.##
D ##./#.#/#.#/#.#/##.
E ###/#../##./#../###
F ###/#../##./#../#..
G .###/#.../#.##/#..#/.###
H #.#/#.#/###/#.#/#.#
I ###/.#./.#./.#./###
J ..#/..#/..#/#.#/.#.
K #.#/#.#/##./#.#/#.#
L #../#../#../#../###
M #...#/##.##/#.#.#/#...#/#...#
N #..#/##.#/#.##/#..#/#..#
O .##./#..#/#..#/#..#/.##.
P ##./#.#/##./#../#..
Q .##./#..#/#..#/#.#./.#.#
R ##./#.#/##./#.#/#.#
S .##/#../.#./..#/##.
T ###/.#./.#./.#./.#.
U #.#/#.#/#.#/#.#/###
V #.#/#.#/#.#/#.#/.#.
W #...#/#...#/#.#.#/##.##/#...#
X #.#/#.#/.#./#.#/#.#
Y #.#/#.#/.#./.#./.#.
Z ###/..#/.#./#../###
0 ###/#.#/#.#/#.#/###
1 .#./##./.#./.#./###
2 ##./..#/.#./#../###
3 ##./..#/.#./..#/##.
4 #.#/#.#/###/..#/..#
5 ###/#../##./..#/##.
6 .##/#../###/#.#/###
7 ###/..#/.#./.#./.#.
8 ###/#.#/###/#.#/###
9 ###/#.#/###/..#/##.
. ././././#
, ../../../.#/#.
! #/#/#/./#
? ##./..#/.#./.../.#.
: ./#/./#/.
; ../.#/../.#/#.
- .../.../###/.../...
+ .../.#./###/.#./...
' #/#/././.
" #.#/#.#/.../.../...
/ ..#/..#/.#./#../#..
( .#/#./#./#./.#
) #./.#/.#/.#/#.
& .#../#.#./.#../#.#./.#.#
# .#.#./#####/.#.#./#####/.#.#.
= .../###/.../###/...
_ .../.../.../.../###
* .../#.#/.#./#.#/...
% ##..#/##.#./..#../.#.##/#..##
$ .###/#.#./.##./..##/###.
€ .##/###/#../###/.##
< ..#/.#./#../.#./..#
> #../.#./..#/.#./#..
`)

func (f *bigFont) glyph(r rune) ([]string, bool) {
	g, ok := f.glyphs[unicode.ToUpper(r)]
	return g, ok
}

func (f *bigFont) spaceWidth() int { return f.height/2 + 1 }

func (f *bigFont) supports(text string) bool {
	seen := false
	for _, r := range text {
		if r == ' ' {
			continue
		}
		if _, ok := f.glyph(r); !ok {
			return false
		}
		seen = true
	}
	return seen
}

func (f *bigFont) width(text string) int {
	w := 0
	for _, r := range text {
		if w > 0 {
			w += f.gap
		}
		if g, ok := f.glyph(r); ok {
			w += len(g[0])
		} else {
			w += f.spaceWidth()
		}
	}
	return w
}

func (f *bigFont) rows() int { return (f.height + 1) / 2 }

func (f *bigFont) pixels(text string) [][]bool {
	grid := make([][]bool, f.height)
	width := f.width(text)
	for y := range grid {
		grid[y] = make([]bool, width)
	}
	x := 0
	for i, r := range text {
		if i > 0 {
			x += f.gap
		}
		g, ok := f.glyph(r)
		if !ok {
			x += f.spaceWidth()
			continue
		}
		for y, row := range g {
			for dx, c := range row {
				if c == '#' {
					grid[y][x+dx] = true
				}
			}
		}
		x += len(g[0])
	}
	return grid
}

func (f *bigFont) render(text string) [][]uint8 {
	px := f.pixels(text)
	out := make([][]uint8, f.rows())
	for r := range out {
		top := px[2*r]
		var bottom []bool
		if 2*r+1 < len(px) {
			bottom = px[2*r+1]
		}
		row := make([]uint8, len(top))
		for x := range top {
			if top[x] {
				row[x] |= halfTop
			}
			if bottom != nil && bottom[x] {
				row[x] |= halfBottom
			}
		}
		out[r] = row
	}
	return out
}

func (f *bigFont) wrap(text string, width int) ([]string, bool) {
	var lines []string
	current := ""
	for _, word := range strings.Fields(text) {
		if f.width(word) > width {
			return nil, false
		}
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if f.width(candidate) <= width {
			current = candidate
			continue
		}
		lines = append(lines, current)
		current = word
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines, len(lines) > 0
}

func (f *bigFont) renderScaled(text string, scale int) [][]uint8 {
	if scale <= 1 {
		return f.render(text)
	}
	px := f.pixels(text)
	tall := make([][]bool, 0, len(px)*scale)
	for _, row := range px {
		wide := make([]bool, len(row)*scale)
		for x, on := range row {
			for i := 0; i < scale; i++ {
				wide[x*scale+i] = on
			}
		}
		for i := 0; i < scale; i++ {
			tall = append(tall, wide)
		}
	}
	out := make([][]uint8, (len(tall)+1)/2)
	for r := range out {
		row := make([]uint8, len(tall[2*r]))
		for x := range row {
			if tall[2*r][x] {
				row[x] |= halfTop
			}
			if 2*r+1 < len(tall) && tall[2*r+1][x] {
				row[x] |= halfBottom
			}
		}
		out[r] = row
	}
	return out
}
