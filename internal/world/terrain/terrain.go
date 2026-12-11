// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Terrain
//
// The shape of the ground, finely enough to stand on: the heights the
// focus view (/focus) builds its landscape from. The globe's own
// elevation layer (internal/world/relief) keeps a quarter of a degree
// per cell for the whole world, which is right for a planet seen from
// space and far too coarse for a valley.
//
// The heights are kept as tiles: rectangles of the world, each a grid of
// metres above the sea. One tile is the whole world at two arc-minutes
// a cell (about 3.7 km); over it lie finer ones (the United States at
// one arc-minute, New York at three arc-seconds). Where tiles overlap
// the first listed is read, unless it is too fine for the grain asked
// for (see tileFor). Nothing in this package knows which places it
// holds: more tiles, or finer ones, are a matter of cutting them
// (cmd/terrainbuild).
//
// A tile is kept in pieces of 512 cells a side, each packed on its own,
// and a piece is unpacked the first time a place inside it is asked
// for: the world is far too much ground to unpack at once, and most of
// it is never looked at. A piece that is all sea is not stored at all.
//
// Looked at from far up, every cell is smaller than a dot of the screen,
// and the ground's fine grain turns into noise. So each piece is also
// kept coarser: a second grid of two-by-two averages, a third of
// four-by-four, and so on, up to five coarser grids. Height is asked for
// at a grain (how many km the asker can tell apart), and answers from
// the coarsest grid whose cells are no bigger than that.
//
// The sea is stored as Sea (-1), and any cell below zero is read as sea.
// The source does not say what is water, only how high the surface is,
// so ground below sea level (Death Valley, the Caspian shore, the Dutch
// polders) reads as water. That is the source's limit, not a choice.
//
// The data is res/data/terrain/terrain.bin, from NOAA's ETOPO 2022 (public
// domain; cite doi:10.25921/fd45-gt74) and, for New York, the USGS one
// arc-second model. File format (little-endian):
//   "GTR2"            4-byte magic
//   uint16 tiles
//   per tile: float32 north, float32 west   the top-left corner, degrees
//             uint16 perDegree              cells per degree
//             uint16 width, uint16 height   cells, west to east and
//                                           north to south
//   per tile, per piece (row by row from the north-west):
//             uint32 bytes                  how long the piece is packed;
//                                           0 for a piece that is all sea
//   the pieces in the same order, each deflate(its cells, int16 metres),
//   a cell written as its difference from the one to its west, and a
//   row's first cell as its difference from the first cell of the row
//   above; the piece's first cell is written as it is. A piece is 512
//   cells a side, or what is left of the tile at its east and south edges

package terrain

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sync"
)

// Magic opens a terrain file.
const Magic = "GTR2"

// Sea is the height stored for water.
const Sea = -1

const (
	// pieceBits says how big a piece is: 2^pieceBits cells a side.
	pieceBits = 9
	pieceSide = 1 << pieceBits

	// levels is how many coarser grids a piece keeps at the most (a small
	// tile has fewer: see lay): the coarsest has cells 2^levels times the
	// size of the finest. A piece's side halves evenly that many times, so
	// a coarse cell never straddles two pieces.
	levels = 5

	// kmPerDegree turns a cell's size into km: near enough for choosing a
	// grain.
	kmPerDegree = 111.2
)

// Tile is one rectangle of ground.
type Tile struct {
	North, West float64 // the top-left corner, degrees
	PerDegree   int     // cells per degree
	W, H        int     // cells across and down
	Metres      []int16 // as given to New: row by row from the north-west, Sea for water. Not set on a tile read from a file: see Cells.

	cols, rows int      // pieces across and down
	pieces     []*piece // row by row from the north-west
	depth      int      // how many coarser grids there are
	round      bool     // it goes all the way round the world
}

// piece is one square of a tile's cells, and the same ground coarser.
type piece struct {
	w, h   int    // cells
	packed []byte // as it is in the file, until it is first asked for
	once   sync.Once
	grids  [][]int16 // the finest first; nil when the piece is all sea
}

// side is how many cells a length of w is at a coarser level: w halved
// level times, rounding up each time.
func side(w, level int) int { return (w + 1<<level - 1) >> level }

// open unpacks the piece and builds its coarser grids, the first time it
// is called; a piece that is all sea is left with no grids.
func (p *piece) open(depth int) {
	p.once.Do(func() {
		if p.packed != nil {
			raw := make([]byte, p.w*p.h*2)
			if _, err := io.ReadFull(flate.NewReader(bytes.NewReader(p.packed)), raw); err != nil {
				p.packed = nil
				return // a piece that cannot be read is sea
			}
			fine := make([]int16, p.w*p.h)
			for i := range fine {
				fine[i] = int16(binary.LittleEndian.Uint16(raw[i*2:]))
			}
			Undiff(fine, p.w)
			p.grids, p.packed = [][]int16{fine}, nil
		}
		if p.grids == nil {
			return
		}
		w, h := p.w, p.h
		for l := 0; l < depth; l++ {
			p.grids = append(p.grids, coarsen(p.grids[l], w, h))
			w, h = (w+1)/2, (h+1)/2
		}
	})
}

/**
 * coarsen - Makes a grid half as fine
 *
 * A cell is the average of the land among the four under it (fewer at
 * an odd east or south edge), rounded down, and sea when more than half
 * of them are.
 *
 * @param src - The finer grid, row by row
 * @param w, h - Its size in cells
 * @returns []int16 - The coarser grid, (w+1)/2 by (h+1)/2 cells
 */
func coarsen(src []int16, w, h int) []int16 {
	cw, ch := (w+1)/2, (h+1)/2
	out := make([]int16, cw*ch)
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			sum, land, all := 0, 0, 0
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					sx, sy := 2*x+dx, 2*y+dy
					if sx >= w || sy >= h {
						continue
					}
					all++
					if m := src[sy*w+sx]; m >= 0 {
						land++
						sum += int(m)
					}
				}
			}
			if land*2 >= all && land > 0 {
				out[y*cw+x] = int16(sum / land)
			} else {
				out[y*cw+x] = Sea
			}
		}
	}
	return out
}

// lay works out the tile's pieces from its size, how many coarser grids
// it keeps, and whether it goes all the way round the world.
func (t *Tile) lay() {
	t.cols, t.rows = side(t.W, pieceBits), side(t.H, pieceBits)
	t.pieces = make([]*piece, t.cols*t.rows)
	for i := range t.pieces {
		x, y := i%t.cols, i/t.cols
		t.pieces[i] = &piece{w: min(pieceSide, t.W-x*pieceSide), h: min(pieceSide, t.H-y*pieceSide)}
	}
	t.depth = 0
	for w, h := t.W, t.H; t.depth < levels && w > 2 && h > 2; t.depth++ {
		w, h = (w+1)/2, (h+1)/2
	}
	t.round = t.W == 360*t.PerDegree
}

// cut shares the tile's cells (Metres) out among its pieces. A piece
// with no cell other than Sea is given no grid.
func (t *Tile) cut() {
	t.lay()
	for i, p := range t.pieces {
		x0, y0 := i%t.cols*pieceSide, i/t.cols*pieceSide
		fine := make([]int16, p.w*p.h)
		land := false
		for y := 0; y < p.h; y++ {
			row := t.Metres[(y0+y)*t.W+x0:][:p.w]
			copy(fine[y*p.w:], row)
			for _, m := range row {
				land = land || m != Sea
			}
		}
		if land {
			p.grids = [][]int16{fine}
		}
	}
}

// cell is the height in one cell of the tile's grid at a level (0 the
// finest, t.depth the coarsest). x and y must be inside the grid.
func (t *Tile) cell(level, x, y int) int16 {
	shift := pieceBits - level
	p := t.pieces[(y>>shift)*t.cols+x>>shift]
	p.open(t.depth)
	if p.grids == nil {
		return Sea
	}
	mask := 1<<shift - 1
	return p.grids[level][(y&mask)*side(p.w, level)+x&mask]
}

// Cells are all the tile's cells, row by row from the north-west: Metres
// when it is set, otherwise every piece unpacked into a new grid.
func (t *Tile) Cells() []int16 {
	if t.Metres != nil {
		return t.Metres
	}
	out := make([]int16, t.W*t.H)
	for y := 0; y < t.H; y++ {
		for x := 0; x < t.W; x++ {
			out[y*t.W+x] = t.cell(0, x, y)
		}
	}
	return out
}

// South and East are the tile's other two edges, degrees.
func (t *Tile) South() float64 { return t.North - float64(t.H)/float64(t.PerDegree) }
func (t *Tile) East() float64  { return t.West + float64(t.W)/float64(t.PerDegree) }

// holds reports whether a place is inside the tile, its edges included.
func (t *Tile) holds(lat, lon float64) bool {
	return lat <= t.North && lat >= t.South() && lon >= t.West && lon <= t.East()
}

// Terrain is every tile there is.
type Terrain struct {
	tiles []Tile
}

// New makes a terrain of tiles already in hand (the build tool, tests).
// Each needs North, West, PerDegree, W, H and W*H Metres.
func New(tiles ...Tile) *Terrain {
	for i := range tiles {
		tiles[i].cut()
	}
	return &Terrain{tiles: tiles}
}

// Tiles are the rectangles the terrain covers.
func (t *Terrain) Tiles() []Tile {
	if t == nil {
		return nil
	}
	return t.tiles
}

// around brings a longitude into -180 to 180. One already there is left
// as it is, 180 included.
func around(lon float64) float64 {
	if lon >= -180 && lon <= 180 {
		return lon
	}
	return math.Mod(math.Mod(lon+180, 360)+360, 360) - 180
}

// Covers reports whether there is terrain for a place.
func (t *Terrain) Covers(lat, lon float64) bool {
	return t.tileFor(lat, around(lon), 0) != nil
}

/**
 * tileFor - The tile to read a place from at a grain
 *
 * It is the first tile holding the place whose coarsest cells are more
 * than half the grain; a tile finer than that is passed over for one
 * under it. When every tile holding the place is finer than that, the
 * first of them is returned.
 *
 * @param lat, lon - The place, degrees; lon already within -180 to 180
 * @param grain - Km the asker can tell apart; 0 always gives the first
 * @returns *Tile - The tile; nil when no tile holds the place
 */
func (t *Terrain) tileFor(lat, lon, grain float64) *Tile {
	if t == nil {
		return nil
	}
	var fine *Tile
	for i := range t.tiles {
		tile := &t.tiles[i]
		if !tile.holds(lat, lon) {
			continue
		}
		coarsest := kmPerDegree / float64(tile.PerDegree) * float64(int(1)<<tile.depth)
		if coarsest*2 > grain {
			return tile
		}
		if fine == nil {
			fine = tile
		}
	}
	return fine
}

/**
 * Height - How high the ground stands at a place
 *
 * The four cells around the place are blended, so the ground has no
 * steps in it however closely it is looked at. Water counts as sea level
 * in the blend, and a place is water when the water cells among the four
 * carry more than half of the blend's weight. The cells come from the
 * coarsest grid of the tile whose cells are no bigger than the grain.
 *
 * @param lat, lon - Degrees, north and east positive
 * @param grain - Km the asker can tell apart; 0 for the finest there is
 * @returns metres - Above the sea; 0 over water
 * @returns water - Whether the place is sea (or below sea level)
 * @returns ok - False where there is no terrain for the place
 */
func (t *Terrain) Height(lat, lon, grain float64) (metres float64, water, ok bool) {
	lon = around(lon)
	tile := t.tileFor(lat, lon, grain)
	if tile == nil {
		return 0, false, false
	}
	// The coarsest grid whose cells are no bigger than the grain.
	per := float64(tile.PerDegree)
	level := 0
	for ; level < tile.depth && kmPerDegree/per*2 <= grain; level++ {
		per /= 2
	}
	w, h := side(tile.W, level), side(tile.H, level)
	// Cell centres sit half a cell in from the tile's edge.
	fx := (lon-tile.West)*per - 0.5
	fy := (tile.North-lat)*per - 0.5
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	ax, ay := fx-float64(x0), fy-float64(y0)

	// The four cells: past an edge the last cell is used again, but a
	// tile that goes round the world carries on from its other side.
	x1, y1 := x0+1, min(max(y0+1, 0), h-1)
	y0 = min(max(y0, 0), h-1)
	if tile.round {
		x0, x1 = (x0+w)%w, x1%w
	} else {
		x0, x1 = min(max(x0, 0), w-1), min(max(x1, 0), w-1)
	}
	a, b := tile.cell(level, x0, y0), tile.cell(level, x1, y0)
	c, d := tile.cell(level, x0, y1), tile.cell(level, x1, y1)

	// Sea where less than half of the ground around is land, weighing
	// the four cells as the height is weighed: the shore then runs
	// smoothly between the cells instead of stepping round each one.
	land := func(m int16) float64 {
		if m < 0 {
			return 0
		}
		return 1
	}
	if (land(a)*(1-ax)+land(b)*ax)*(1-ay)+(land(c)*(1-ax)+land(d)*ax)*ay < 0.5 {
		return 0, true, true
	}
	dry := func(m int16) float64 { return math.Max(float64(m), 0) }
	top := dry(a)*(1-ax) + dry(b)*ax
	bottom := dry(c)*(1-ax) + dry(d)*ax
	return top*(1-ay) + bottom*ay, false, true
}

/**
 * Load - Reads a terrain file (see the format at the top of this file)
 *
 * The pieces are left packed and are sliced out of data, not copied, so
 * data must stay as it is for as long as the terrain is used. Only the
 * layout is checked here: a piece that later fails to unpack reads as
 * sea.
 *
 * @param data - Contents of res/data/terrain/terrain.bin
 * @returns *Terrain - The terrain; nil when there is an error
 * @returns error - When the magic is wrong, a tile has no size, or the
 *                  file is shorter than its headers say
 */
func Load(data []byte) (*Terrain, error) {
	if len(data) < 6 || string(data[:4]) != Magic {
		return nil, fmt.Errorf("terrain: not a terrain file")
	}
	n := int(binary.LittleEndian.Uint16(data[4:]))
	const head = 14
	if len(data) < 6+n*head {
		return nil, fmt.Errorf("terrain: cut short")
	}
	t := &Terrain{tiles: make([]Tile, n)}
	pieces := 0
	for i := range t.tiles {
		h := data[6+i*head:]
		tile := &t.tiles[i]
		tile.North = float64(math.Float32frombits(binary.LittleEndian.Uint32(h)))
		tile.West = float64(math.Float32frombits(binary.LittleEndian.Uint32(h[4:])))
		tile.PerDegree = int(binary.LittleEndian.Uint16(h[8:]))
		tile.W = int(binary.LittleEndian.Uint16(h[10:]))
		tile.H = int(binary.LittleEndian.Uint16(h[12:]))
		if tile.PerDegree == 0 || tile.W == 0 || tile.H == 0 {
			return nil, fmt.Errorf("terrain: tile %d is empty", i)
		}
		tile.lay()
		pieces += len(tile.pieces)
	}
	sizes := data[6+n*head:]
	if len(sizes) < pieces*4 {
		return nil, fmt.Errorf("terrain: cut short")
	}
	body := sizes[pieces*4:]
	for i := range t.tiles {
		for _, p := range t.tiles[i].pieces {
			size := int(binary.LittleEndian.Uint32(sizes))
			sizes = sizes[4:]
			if size > len(body) {
				return nil, fmt.Errorf("terrain: cut short")
			}
			if size > 0 {
				p.packed = body[:size:size]
			}
			body = body[size:]
		}
	}
	return t, nil
}

// Diff rewrites a grid of w cells a row as differences (see the format):
// flat ground and steady slopes become small numbers, which pack smaller.
func Diff(cells []int16, w int) {
	for i := len(cells) - 1; i > 0; i-- {
		if i%w == 0 {
			cells[i] -= cells[i-w]
		} else {
			cells[i] -= cells[i-1]
		}
	}
}

// Undiff puts a grid of differences, w cells a row, back as heights.
func Undiff(cells []int16, w int) {
	for i := 1; i < len(cells); i++ {
		if i%w == 0 {
			cells[i] += cells[i-w]
		} else {
			cells[i] += cells[i-1]
		}
	}
}

/**
 * Encode - Writes a terrain as a file (the build tool's half of Load)
 *
 * Only each piece's finest grid is written; the coarser ones are built
 * again on reading. Sizes are not checked: a tile wider or taller than
 * 65,535 cells does not fit the header.
 *
 * @param t - The terrain, from New or from Load
 * @returns []byte - The file
 * @returns error - When a piece cannot be packed
 */
func Encode(t *Terrain) ([]byte, error) {
	var out, sizes, body bytes.Buffer
	out.WriteString(Magic)
	binary.Write(&out, binary.LittleEndian, uint16(len(t.tiles)))
	for i := range t.tiles {
		tile := &t.tiles[i]
		binary.Write(&out, binary.LittleEndian, math.Float32bits(float32(tile.North)))
		binary.Write(&out, binary.LittleEndian, math.Float32bits(float32(tile.West)))
		binary.Write(&out, binary.LittleEndian, [3]uint16{uint16(tile.PerDegree), uint16(tile.W), uint16(tile.H)})
		for _, p := range tile.pieces {
			p.open(tile.depth)
			before := body.Len()
			if p.grids != nil {
				zw, err := flate.NewWriter(&body, flate.BestCompression)
				if err != nil {
					return nil, err
				}
				cells := append([]int16(nil), p.grids[0]...)
				Diff(cells, p.w)
				if err := binary.Write(zw, binary.LittleEndian, cells); err != nil {
					return nil, err
				}
				if err := zw.Close(); err != nil {
					return nil, err
				}
			}
			binary.Write(&sizes, binary.LittleEndian, uint32(body.Len()-before))
		}
	}
	out.Write(sizes.Bytes())
	out.Write(body.Bytes())
	return out.Bytes(), nil
}
