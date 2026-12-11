// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Ocean
//
// Where the sea is, how deep it is, and how long a tsunami takes to cross
// it. The depths are NOAA's ETOPO 2022 relief model shrunk to half a
// degree a cell by cmd/depthbuild and embedded (res/data/ocean/depth.bin);
// nothing is fetched at runtime.
//
// The physics is one line. A tsunami is a wave so long that even the deep
// ocean is shallow to it, and such a wave travels at
//
//     speed = sqrt(g * depth)
//
// — about 710 km/h over 4,000 m of water, 160 km/h over 200 m. Everything
// else here is bookkeeping: Travel finds, for every cell of sea, the
// quickest way there from where the wave began, going round the land.
// That is the method behind NOAA's own tsunami travel-time maps (a
// shortest-time search over a depth grid, Huygens' principle); their maps
// come out within about half an hour of what tide gauges record, and the
// error is mostly in where the wave is taken to start, not in the search.
//
// What a grid this coarse gets wrong: a strait narrower than a cell is
// closed, a bay smaller than one does not exist, and a wave's last few
// kilometres over a shelf are averaged into the cell. Arrival times
// across an ocean are good to a few percent; along a complicated coast
// they are a guide.
//
// A Sea is read-only once loaded and safe to share.

package ocean

import (
	"bytes"
	"compress/gzip"
	"container/heap"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

const (
	gravity = 9.81   // m/s^2
	earthKm = 6371.0 // mean radius
)

// Sea is the ocean as a grid of depths.
type Sea struct {
	W, H  int
	deg   float64   // degrees per cell
	depth []uint16  // metres; 0 = land
	slow  []float32 // hours to cross one km of the cell; 0 = land

	hops []hop // the steps a wave may take from a cell to another
}

/**
 * Load - Decodes the embedded depth grid
 *
 * The file is the four bytes "GDP1", the width and the height as
 * little-endian uint16s, then the cells gzipped: one little-endian
 * uint16 a cell, row by row.
 *
 * @param data - Contents of res/data/ocean/depth.bin
 * @returns *Sea - The ocean; nil on error
 * @returns error - When the file is not a depth grid, cannot be
 *                  unpacked, or does not hold width*height cells
 */
func Load(data []byte) (*Sea, error) {
	if len(data) < 8 || string(data[:4]) != "GDP1" {
		return nil, errors.New("ocean: not a depth grid")
	}
	w := int(binary.LittleEndian.Uint16(data[4:]))
	h := int(binary.LittleEndian.Uint16(data[6:]))
	zr, err := gzip.NewReader(bytes.NewReader(data[8:]))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	if w == 0 || h == 0 || len(raw) != w*h*2 {
		return nil, errors.New("ocean: depth grid is the wrong size")
	}
	depth := make([]uint16, w*h)
	for i := range depth {
		depth[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	return FromDepths(w, h, depth), nil
}

/**
 * FromDepths - Builds an ocean from depths given directly
 *
 * The cell size is taken from the width alone (360/w degrees), so the
 * grid is expected to be twice as wide as it is high. The slice is kept,
 * not copied, and its length is not checked against w*h.
 *
 * @param w, h - Grid size; row 0 is the north, column 0 is 180°W
 * @param depth - Metres, row by row; 0 = land
 * @returns *Sea - The ocean
 */
func FromDepths(w, h int, depth []uint16) *Sea {
	s := &Sea{W: w, H: h, deg: 360 / float64(w), depth: depth, slow: make([]float32, len(depth))}
	for i, d := range depth {
		if d > 0 {
			s.slow[i] = float32(1 / SpeedKmh(float64(d)))
		}
	}
	s.hops = hopsFor()
	return s
}

/**
 * SpeedKmh - How fast a tsunami travels over water of a given depth
 *
 * @param metres - Depth
 * @returns float64 - km/h: sqrt(g * depth)
 */
func SpeedKmh(metres float64) float64 {
	return math.Sqrt(gravity*metres) * 3.6
}

/**
 * Index - The cell a place falls in
 *
 * @param lat, lon - Degrees; longitude wraps, latitude is held to the grid
 * @returns int32 - Cell index (land or sea)
 */
func (s *Sea) Index(lat, lon float64) int32 {
	x := int(math.Floor((lon + 180) / s.deg))
	y := int((90 - lat) / s.deg)
	x = ((x % s.W) + s.W) % s.W
	y = min(max(y, 0), s.H-1)
	return int32(y*s.W + x)
}

// Wet reports whether a cell is sea.
func (s *Sea) Wet(i int32) bool { return s.depth[i] > 0 }

// Depth is a cell's depth in metres; 0 for land.
func (s *Sea) Depth(i int32) float64 { return float64(s.depth[i]) }

// Cells is how many cells the grid has.
func (s *Sea) Cells() int { return len(s.depth) }

// Centre is the middle of a cell, in degrees.
func (s *Sea) Centre(i int32) (lat, lon float64) {
	x, y := int(i)%s.W, int(i)/s.W
	return 90 - (float64(y)+0.5)*s.deg, (float64(x)+0.5)*s.deg - 180
}

// Around calls visit with each of the up to eight cells touching a cell.
func (s *Sea) Around(i int32, visit func(j int32)) {
	x, y := int(i)%s.W, int(i)/s.W
	for dy := -1; dy <= 1; dy++ {
		if y+dy < 0 || y+dy >= s.H {
			continue
		}
		for dx := -1; dx <= 1; dx++ {
			if dx != 0 || dy != 0 {
				visit(int32((y+dy)*s.W + ((x+dx)%s.W+s.W)%s.W))
			}
		}
	}
}

/**
 * Within - Visits the cells whose centres lie within a distance of a place
 *
 * Each row is searched radius/cos(row latitude) either side of the place.
 * That is enough up to a few hundred km below about 80 degrees; nearer a
 * pole, or with a radius in the thousands of km, some cells in range are
 * not visited, and one on the opposite meridian may be visited twice.
 *
 * @param lat, lon - Degrees
 * @param km - Radius
 * @param visit - Receives each cell and its distance in km
 */
func (s *Sea) Within(lat, lon, km float64, visit func(i int32, km float64)) {
	span := km / earthKm * 180 / math.Pi
	rows := int(span/s.deg) + 1
	y0 := int((90 - lat) / s.deg)
	for y := max(y0-rows, 0); y <= min(y0+rows, s.H-1); y++ {
		rowLat := 90 - (float64(y)+0.5)*s.deg
		cols := s.W / 2
		if c := math.Cos(rowLat * math.Pi / 180); c > 0.02 {
			cols = min(int(span/s.deg/c)+1, s.W/2)
		}
		x0 := int(math.Floor((lon + 180) / s.deg))
		for dx := -cols; dx <= cols; dx++ {
			x := ((x0+dx)%s.W + s.W) % s.W
			i := int32(y*s.W + x)
			cLat, cLon := s.Centre(i)
			if d := ArcKm(lat, lon, cLat, cLon); d <= km {
				visit(i, d)
			}
		}
	}
}

// ArcKm is the great-circle distance between two places.
func ArcKm(lat1, lon1, lat2, lon2 float64) float64 {
	const rad = math.Pi / 180
	sinLat, sinLon := math.Sin((lat2-lat1)*rad/2), math.Sin((lon2-lon1)*rad/2)
	a := sinLat*sinLat + math.Cos(lat1*rad)*math.Cos(lat2*rad)*sinLon*sinLon
	return 2 * earthKm * math.Asin(math.Min(math.Sqrt(a), 1))
}

// hop is one step a wave may take: to a touching cell, or a knight's move
// away. The knight's moves are what stop the wave front coming out as an
// octagon: with touching cells only, a wave heading between the compass
// points and the diagonals would be up to 8% late; with these, under 3%.
type hop struct {
	dx, dy int
	// The cells a knight's move passes between; both must be sea. Zero
	// for a step to a touching cell.
	ax, ay, bx, by int
}

// polarLat is the latitude beyond which waves do not go: there the cells
// are slivers, and nothing a tsunami does happens that far north or
// south anyway.
const polarLat = 85.0

// hopsFor lists the sixteen hops: eight to touching cells and eight
// knight's moves.
func hopsFor() []hop {
	var hops []hop
	for dy := -2; dy <= 2; dy++ {
		for dx := -2; dx <= 2; dx++ {
			ax, ay := abs(dx), abs(dy)
			switch {
			case ax <= 1 && ay <= 1 && ax+ay > 0:
				hops = append(hops, hop{dx: dx, dy: dy})
			case ax == 2 && ay == 1:
				hops = append(hops, hop{dx, dy, dx / 2, 0, dx / 2, dy})
			case ax == 1 && ay == 2:
				hops = append(hops, hop{dx, dy, 0, dy / 2, dx, dy / 2})
			}
		}
	}
	return hops
}

// abs is the size of v without its sign.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// Field is how long a wave takes to reach every cell, and how far it has
// travelled to get there.
type Field struct {
	Hours []float32 // +Inf where the wave never arrives
	Km    []float32 // distance along the way it came; 0 where it never arrives
}

// Never is the arrival time of a cell the wave does not reach.
var Never = float32(math.Inf(1))

/**
 * Travel - Works out when a wave reaches every cell of sea
 *
 * A shortest-time search (Dijkstra) outward from the sources. A hop
 * takes its length times the mean of the two cells' hours per km. The
 * wave does not enter the rows beyond polarLat.
 *
 * @param sources - Cells where the wave begins (land cells are ignored)
 * @param maxKm - How far the wave is followed, measured along the way it
 *                came; 0 = to the ends of the sea
 * @returns *Field - Arrival times and distances travelled
 */
func (s *Sea) Travel(sources []int32, maxKm float64) *Field {
	f := &Field{Hours: make([]float32, len(s.depth)), Km: make([]float32, len(s.depth))}
	for i := range f.Hours {
		f.Hours[i] = Never
	}
	edge := int(math.Round((90 - polarLat) / s.deg)) // rows left alone at each pole

	// The length of each hop depends only on the row it starts from.
	lengths := make([]float32, s.H*len(s.hops))
	for y := 0; y < s.H; y++ {
		lat := 90 - (float64(y)+0.5)*s.deg
		for k, h := range s.hops {
			lengths[y*len(s.hops)+k] = float32(ArcKm(lat, 0, lat-float64(h.dy)*s.deg, float64(h.dx)*s.deg))
		}
	}

	var queue front
	for _, i := range sources {
		if s.depth[i] > 0 && f.Hours[i] != 0 {
			f.Hours[i] = 0
			queue = append(queue, reached{0, i})
		}
	}
	heap.Init(&queue)

	for len(queue) > 0 {
		at := heap.Pop(&queue).(reached)
		if at.hours > f.Hours[at.cell] {
			continue // a quicker way here was found since
		}
		x, y := int(at.cell)%s.W, int(at.cell)/s.W
		for k, h := range s.hops {
			ny := y + h.dy
			if ny < edge || ny >= s.H-edge {
				continue
			}
			to := int32(ny*s.W + ((x+h.dx)%s.W+s.W)%s.W)
			if s.depth[to] == 0 {
				continue
			}
			if h.ax != 0 || h.ay != 0 { // a knight's move must not jump land
				a := (y+h.ay)*s.W + ((x+h.ax)%s.W+s.W)%s.W
				b := (y+h.by)*s.W + ((x+h.bx)%s.W+s.W)%s.W
				if s.depth[a] == 0 || s.depth[b] == 0 {
					continue
				}
			}
			km := lengths[y*len(s.hops)+k]
			far := f.Km[at.cell] + km
			if maxKm > 0 && float64(far) > maxKm {
				continue
			}
			hours := at.hours + km*(s.slow[at.cell]+s.slow[to])/2
			if hours < f.Hours[to] {
				f.Hours[to], f.Km[to] = hours, far
				heap.Push(&queue, reached{hours, to})
			}
		}
	}
	return f
}

// reached is a cell the wave has got to, and when.
type reached struct {
	hours float32
	cell  int32
}

// front is the wave front as a priority queue: earliest arrival first.
type front []reached

func (q front) Len() int           { return len(q) }
func (q front) Less(i, j int) bool { return q[i].hours < q[j].hours }
func (q front) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *front) Push(v any)        { *q = append(*q, v.(reached)) }
func (q *front) Pop() any {
	old := *q
	v := old[len(old)-1]
	*q = old[:len(old)-1]
	return v
}

/**
 * At - When the wave reaches a place, smoothed between cells
 *
 * The grid is coarse; read cell by cell, a wave front zoomed in on would
 * come out in half-degree blocks. This blends the four cells nearest the
 * place, leaving out land and cells the wave never reaches. The place's
 * own cell need not have been reached, so long as it is sea and the cells
 * that were carry a fifth of the blend or more.
 *
 * @param s - The sea the field was worked out over
 * @param lat, lon - Degrees
 * @returns hours - Arrival time
 * @returns km - Distance travelled
 * @returns ok - False on land, and where the reached cells carry less
 *               than a fifth of the blend
 */
func (f *Field) At(s *Sea, lat, lon float64) (hours, km float64, ok bool) {
	fx := (lon+180)/s.deg - 0.5
	fy := (90-lat)/s.deg - 0.5
	x0, y0 := int(math.Floor(fx)), int(math.Floor(fy))
	tx, ty := fx-float64(x0), fy-float64(y0)

	var weight float64
	for dy := 0; dy <= 1; dy++ {
		y := y0 + dy
		if y < 0 || y >= s.H {
			continue
		}
		wy := 1 - ty
		if dy == 1 {
			wy = ty
		}
		for dx := 0; dx <= 1; dx++ {
			i := y*s.W + ((x0+dx)%s.W+s.W)%s.W
			if f.Hours[i] == Never {
				continue
			}
			w := wy * (1 - tx)
			if dx == 1 {
				w = wy * tx
			}
			hours += w * float64(f.Hours[i])
			km += w * float64(f.Km[i])
			weight += w
		}
	}
	if weight < 0.2 || !s.Wet(s.Index(lat, lon)) {
		return 0, 0, false
	}
	return hours / weight, km / weight, true
}
