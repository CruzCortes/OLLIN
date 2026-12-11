// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Data Layer
//
// Anything with a place, drawn over the globe: the engine behind /data.
// Where day/night and elevation are layers OLLIN carries with it, this one
// shows whatever it is handed: a file somebody collected (read.go turns
// OLLIN's own JSON, GeoJSON or CSV into a Set). Nothing here knows what
// the data means; it knows five shapes, and almost everything with a
// place is one of them:
//
//     regions   a country or a state filled with a colour   ░
//     points    a marker at a place, with a name             ● ▲ ■ ◆ ×
//     circles   a radius around a place: filled, ringed      ░ ○
//     paths     a line from place to place                   ─ │ ╱ ╲ ◆
//     grid      values on a latitude/longitude grid          ░ ▒ ▓
//
// TIME. A set may have time steps (frames). Whatever carries a time shows
// in its own frame only (each frame is a whole picture: this hour's
// clouds, not the last hour's as well), or from its frame onward when the
// set says Keep. A path with times grows from point to point. Whatever
// carries no time shows always. Which frame is showing is the caller's
// business: Trace is asked for one frame and has no clock.
//
// COLOUR. A tone is an index into Palette(): five ramps of five steps for
// values (heat, cool, cloud, hazard, diverging) and a few named colours
// for categories. Values are sorted into at most five classes once, over
// every frame, so a colour means the same thing from the first frame to
// the last.
//
// Fills give way to the globe's borders and rim (the painter sees to
// that); markers, lines and names go over everything.

package dataset

import (
	"fmt"
	"math"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// Limits. A file past any of the exported ones is refused, with the limit
// named: a screen of a few thousand cells cannot show more, and a file
// that large is more likely a mistake than a map. Text past maxText is
// cut short, not refused.
const (
	MaxFileBytes  = 8 << 20 // the file itself
	MaxFrames     = 600     // time steps
	MaxItems      = 20000   // regions, points and circles together
	MaxPathPoints = 50000   // over every path
	MaxGridCells  = 2000000 // over every frame
	MaxVertices   = 300000  // over every outline the file brings
	maxText       = 48      // runes of a title, a note, a unit, a name, a label
)

// rampSteps is how many classes a value can fall into.
const rampSteps = 5

// The ramps, in palette order.
var ramps = []struct {
	name string
	hex  [rampSteps]string
}{
	{"heat", [rampSteps]string{"#7A6A3A", "#B08A2E", "#D9912A", "#E8662A", "#F03A3A"}},
	{"cool", [rampSteps]string{"#2E4A66", "#2F6A9A", "#338CED", "#6FB4F5", "#C4E3FF"}},
	{"cloud", [rampSteps]string{"#4A5560", "#6E7A86", "#96A2AE", "#C4CCD4", "#FFFFFF"}},
	{"hazard", [rampSteps]string{"#4E3A6B", "#6F4AA0", "#9860D0", "#C07AF0", "#F0B0FF"}},
	{"diverging", [rampSteps]string{"#338CED", "#7FAEDD", "#9AA0A6", "#E08A7A", "#E5484D"}},
}

// The named colours, in palette order. The first few double as the
// colours handed to categories that name none.
var named = []struct{ name, hex string }{
	{"blue", "#338CED"},
	{"red", "#E5484D"},
	{"yellow", "#D28E05"},
	{"purple", "#9887EF"},
	{"orange", "#E76624"},
	{"teal", "#00A888"},
	{"pink", "#E24D8B"},
	{"cyan", "#7FE0FF"},
	{"green", "#3DD68C"},
	{"white", "#FFFFFF"},
	{"gray", "#888888"},
}

// autoColours is how many of the named colours categories are dealt.
const autoColours = 8

/**
 * Palette - The colours behind the layer's tones
 * @returns []string - Hex colours; index 0 is tone 1
 */
func Palette() []string {
	out := make([]string, 0, len(ramps)*rampSteps+len(named))
	for _, r := range ramps {
		out = append(out, r.hex[:]...)
	}
	for _, n := range named {
		out = append(out, n.hex)
	}
	return out
}

// rampTone is the tone of one step of a ramp.
func rampTone(ramp, step int) uint8 { return uint8(1 + ramp*rampSteps + step) }

// namedTone is the tone of a named colour, or 0 for a name not known.
func namedTone(name string) uint8 {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "grey" {
		name = "gray"
	}
	for i, n := range named {
		if n.name == name {
			return uint8(1 + len(ramps)*rampSteps + i)
		}
	}
	return 0
}

// ColourNames lists the named colours, for messages and documents.
func ColourNames() []string {
	out := make([]string, len(named))
	for i, n := range named {
		out[i] = n.name
	}
	return out
}

// RampNames lists the ramps, for messages and documents.
func RampNames() []string {
	out := make([]string, len(ramps))
	for i, r := range ramps {
		out[i] = r.name
	}
	return out
}

// The tones of what a file gives no colour of its own.
var (
	toneLabel  = namedTone("white") // names and labels
	toneAccent = namedTone("cyan")  // whatever was given no colour and no value
)

// Key is one row of the legend.
type Key struct {
	Tone uint8
	Text string
}

// Set is one file's worth of data, ready to draw.
type Set struct {
	Title, Note string
	Unit        string   // what the values are counted in ("kt", "%")
	Frames      []string // a label per time step; none or one = a still picture
	Keep        bool     // what has appeared stays, instead of each frame standing alone
	Legend      []Key
	Warnings    []string // what was left out, and why

	features []*geo.Feature
	regions  []region
	points   []point
	circles  []circle
	paths    []path
	grids    []grid
}

// region is one colouring of a feature, in one frame or in all of them.
type region struct {
	feature int32
	frame   int32 // -1 = every frame
	tone    uint8
}

// point is a marker at a place; frame is -1 when it shows in every frame.
type point struct {
	vec   [3]float64
	frame int32
	tone  uint8
	glyph rune
	label string
}

// circle is a radius around a place. The centre is kept both as a unit
// vector (for Trace) and as lat, lon in degrees (for the rim in Lines).
type circle struct {
	vec      [3]float64
	radius   float64 // radians of arc
	frame    int32
	tone     uint8
	label    string
	lat, lon float64
}

// path is a line through places, each with the frame it is reached in.
type path struct {
	pts   [][3]float64
	at    []int32 // the frame each point is reached in
	tone  uint8
	label string
}

// grid is a block of cells, w by h, rows running south from north and
// cells east from west; frame is -1 when it shows in every frame.
type grid struct {
	frame       int32
	north, west float64 // the top-left corner
	dlat, dlon  float64 // degrees a cell spans
	w, h        int
	tones       []uint8 // 0 = nothing there
}

// Animated reports whether the set has time steps to play.
func (s *Set) Animated() bool { return len(s.Frames) > 1 }

// Steps is how many frames there are: at least 1.
func (s *Set) Steps() int { return max(1, len(s.Frames)) }

// FrameLabel is the label of a frame, or "" when it has none.
func (s *Set) FrameLabel(frame int) string {
	if frame < 0 || frame >= len(s.Frames) {
		return ""
	}
	return s.Frames[frame]
}

/**
 * Summary - What the set holds, in a few words
 * @returns string - e.g. "50 regions, 1 path, 12 time steps"
 */
func (s *Set) Summary() string {
	var parts []string
	count := func(n int, one, many string) {
		if n == 1 {
			parts = append(parts, "1 "+one)
		} else if n > 1 {
			parts = append(parts, fmt.Sprintf("%d %s", n, many))
		}
	}
	seen := map[int32]bool{}
	for _, r := range s.regions {
		seen[r.feature] = true
	}
	count(len(seen), "region", "regions")
	count(len(s.points), "point", "points")
	count(len(s.circles), "circle", "circles")
	count(len(s.paths), "path", "paths")
	count(len(s.grids), "grid", "grids")
	if s.Animated() {
		parts = append(parts, fmt.Sprintf("%d time steps", len(s.Frames)))
	}
	if len(parts) == 0 {
		return "nothing"
	}
	return strings.Join(parts, ", ")
}

/**
 * Centre - The middle of everything the set places
 * @returns lat, lon - Degrees
 * @returns ok - False for a set that places nothing
 */
func (s *Set) Centre() (lat, lon float64, ok bool) {
	var sum [3]float64
	add := func(v [3]float64) {
		sum[0] += v[0]
		sum[1] += v[1]
		sum[2] += v[2]
	}
	for _, f := range s.features {
		add(geo.UnitVector(f.Centroid[1], f.Centroid[0]))
	}
	for _, p := range s.points {
		add(p.vec)
	}
	for _, c := range s.circles {
		add(c.vec)
	}
	for _, p := range s.paths {
		for _, v := range p.pts {
			add(v)
		}
	}
	for _, g := range s.grids {
		add(geo.UnitVector(g.north-g.dlat*float64(g.h)/2, g.west+g.dlon*float64(g.w)/2))
	}
	n := math.Sqrt(sum[0]*sum[0] + sum[1]*sum[1] + sum[2]*sum[2])
	if n < 1e-9 {
		return 0, 0, false
	}
	// geo.UnitVector: x at 0N 0E, y at the pole, z at 0N 90E.
	return math.Asin(sum[1]/n) * 180 / math.Pi, math.Atan2(sum[2], sum[0]) * 180 / math.Pi, true
}

// shows reports whether something of a given frame is on in the frame
// being drawn.
func (s *Set) shows(of int32, frame int) bool {
	return of < 0 || int(of) == frame || (s.Keep && int(of) < frame)
}

// View is one view of the globe, as Trace needs it.
type View struct {
	W, H int
	// Places is the place each cell shows: latitude then longitude, row
	// by row; a NaN latitude where the cell is off the globe.
	Places []float32
	// Point is the screen cell a place falls in, which may be off screen;
	// front is false on the far side of the Earth.
	Point func(v [3]float64) (x, y int, front bool)
	// Span is the degrees of ground one screen column covers.
	Span float64
	// Fine says the caller draws lines itself, finer than a cell (see
	// Lines): the strokes of paths and the rings of circles are left out
	// of the marks. Heads, markers, names and fills are not.
	Fine bool
}

// Mark is one cell of the layer.
type Mark struct {
	X, Y  int
	Glyph rune
	Tone  uint8
	// Fill is true for ground that is coloured in (a region, a circle's
	// inside, a grid cell): it gives way to borders. Markers, lines and
	// names do not.
	Fill bool
}

// Cache holds what a view costs to work out and no frame changes: which
// region each cell falls in, and each cell's place as a unit vector. One
// per view per set; the zero value is ready. It is rebuilt only when the
// view's cell count changes, so a view that moves needs a fresh one.
type Cache struct {
	regionAt []int16 // index into Set.features, -1 = none
	vecs     [][3]float32
}

// The marks of each shape.
const (
	glyphFill = '░'
	glyphRing = '○'
	glyphHead = '◆'
)

// markers are the glyphs a point may ask for by name.
var markers = map[string]rune{
	"": '●', "dot": '●', "triangle": '▲', "square": '■', "diamond": '◆', "cross": '×',
}

// densityGlyph is the fill for a grid cell of a class: thin for the low
// classes, solid for the top one.
func densityGlyph(step int) rune {
	switch {
	case step >= rampSteps-1:
		return '▓'
	case step >= 2:
		return '▒'
	}
	return '░'
}

/**
 * Trace - The layer's cells for one view and one frame
 *
 * Grids come first, then regions, circles, paths, points and last the
 * names. Fills, strokes and points are given only for cells of the view;
 * a path's head and the ring of a circle too small to cover a cell are
 * given wherever Point puts them, which may be off screen.
 *
 * @param v - The view
 * @param frame - Which time step (0 for a still set)
 * @param c - This view's cache for this set
 * @returns []Mark - In drawing order: later marks go over earlier ones
 */
func (s *Set) Trace(v View, frame int, c *Cache) []Mark {
	if v.W <= 0 || v.H <= 0 || len(v.Places) < 2*v.W*v.H {
		return nil
	}
	var marks []Mark

	// Grids: the widest washes, under everything.
	for gi := range s.grids {
		g := &s.grids[gi]
		if !s.shows(g.frame, frame) {
			continue
		}
		for i := 0; i < v.W*v.H; i++ {
			lat := float64(v.Places[2*i])
			if lat != lat {
				continue
			}
			lon := float64(v.Places[2*i+1])
			row := int(math.Floor((g.north - lat) / g.dlat))
			col := int(math.Floor(wrap(lon-g.west) / g.dlon))
			if row < 0 || row >= g.h || col < 0 || col >= g.w {
				continue
			}
			if t := g.tones[row*g.w+col]; t != 0 {
				marks = append(marks, Mark{i % v.W, i / v.W, densityGlyph(int(t-1) % rampSteps), t, true})
			}
		}
	}

	// Regions.
	if len(s.regions) > 0 {
		tones := make([]uint8, len(s.features))
		any := false
		for _, r := range s.regions {
			if s.shows(r.frame, frame) {
				tones[r.feature], any = r.tone, true
			}
		}
		if any {
			for i, f := range c.regions(s, v) {
				if f >= 0 && tones[f] != 0 {
					marks = append(marks, Mark{i % v.W, i / v.W, glyphFill, tones[f], true})
				}
			}
		}
	}

	// Circles: the inside, then the ring.
	type name struct {
		x, y int
		text string
	}
	var names []name
	for ci := range s.circles {
		k := &s.circles[ci]
		if !s.shows(k.frame, frame) {
			continue
		}
		cx, cy, front := v.Point(k.vec)
		edge := math.Cos(k.radius)
		// The ring is the outermost cell and a half of the disc.
		inner := math.Cos(math.Max(0, k.radius-1.5*v.Span*math.Pi/180))
		drawn := 0
		for i, u := range c.vectors(v) {
			if u[0] == 0 && u[1] == 0 && u[2] == 0 {
				continue
			}
			d := float64(u[0])*k.vec[0] + float64(u[1])*k.vec[1] + float64(u[2])*k.vec[2]
			if d < edge {
				continue
			}
			drawn++
			if d < inner && !v.Fine {
				marks = append(marks, Mark{i % v.W, i / v.W, glyphRing, k.tone, false})
			} else {
				marks = append(marks, Mark{i % v.W, i / v.W, glyphFill, k.tone, true})
			}
		}
		if front && drawn == 0 && !v.Fine {
			// Too small to cover a cell from here: still a place.
			marks = append(marks, Mark{cx, cy, glyphRing, k.tone, false})
		}
		if front && k.label != "" {
			names = append(names, name{cx, cy, k.label})
		}
	}

	// Paths, each as far as it has got.
	for pi := range s.paths {
		p := &s.paths[pi]
		last := -1
		for i := range p.pts {
			if int(p.at[i]) > frame {
				break
			}
			if i > 0 && !v.Fine {
				marks = stroke(marks, v, p.pts[i-1], p.pts[i], p.tone)
			}
			last = i
		}
		if last < 0 {
			continue
		}
		x, y, front := v.Point(p.pts[last])
		if !front {
			continue
		}
		if s.Animated() || len(p.pts) == 1 {
			marks = append(marks, Mark{x, y, glyphHead, p.tone, false})
		}
		if p.label != "" {
			names = append(names, name{x, y, p.label})
		}
	}

	// Points.
	for pi := range s.points {
		p := &s.points[pi]
		if !s.shows(p.frame, frame) {
			continue
		}
		x, y, front := v.Point(p.vec)
		if !front || x < 0 || y < 0 || x >= v.W || y >= v.H {
			continue
		}
		marks = append(marks, Mark{x, y, p.glyph, p.tone, false})
		if p.label != "" {
			names = append(names, name{x, y, p.label})
		}
	}

	// Names, to the right of what they name, where there is room: a name
	// that would run into another is left out rather than garbled.
	taken := map[int]bool{}
	for _, n := range names {
		if n.y < 0 || n.y >= v.H {
			continue
		}
		text := []rune(n.text)
		x0 := n.x + 2
		if x0 < 0 || x0+len(text) > v.W {
			continue
		}
		free := true
		for i := -1; i <= len(text) && free; i++ {
			free = !taken[n.y*v.W+x0+i]
		}
		if !free {
			continue
		}
		for i, r := range text {
			taken[n.y*v.W+x0+i] = true
			marks = append(marks, Mark{x0 + i, n.y, r, toneLabel, false})
		}
	}
	return marks
}

// wrap brings a difference of longitudes into [0, 360).
func wrap(d float64) float64 {
	d = math.Mod(d, 360)
	if d < 0 {
		d += 360
	}
	return d
}

// regions works out, once per view, which of the set's regions each cell
// falls in.
func (c *Cache) regions(s *Set, v View) []int16 {
	if len(c.regionAt) == v.W*v.H {
		return c.regionAt
	}
	c.regionAt = make([]int16, v.W*v.H)
	prev := -1
	for i := range c.regionAt {
		c.regionAt[i] = -1
		if i%v.W == 0 {
			prev = -1
		}
		lat := float64(v.Places[2*i])
		if lat != lat {
			prev = -1
			continue
		}
		lon := float64(v.Places[2*i+1])
		// Most cells are in the same region as the one to their left.
		if prev >= 0 && s.features[prev].Contains(lon, lat) {
			c.regionAt[i] = int16(prev)
			continue
		}
		prev = -1
		for fi, f := range s.features {
			if f.Contains(lon, lat) {
				c.regionAt[i], prev = int16(fi), fi
				break
			}
		}
	}
	return c.regionAt
}

// vectors gives each cell's place as a unit vector, once per view; the
// zero vector where the cell is off the globe.
func (c *Cache) vectors(v View) [][3]float32 {
	if len(c.vecs) == v.W*v.H {
		return c.vecs
	}
	c.vecs = make([][3]float32, v.W*v.H)
	for i := range c.vecs {
		lat := float64(v.Places[2*i])
		if lat != lat {
			continue
		}
		u := geo.UnitVector(lat, float64(v.Places[2*i+1]))
		c.vecs[i] = [3]float32{float32(u[0]), float32(u[1]), float32(u[2])}
	}
	return c.vecs
}

/**
 * stroke - Draws the shortest way over the ground between two places
 *
 * The leg is walked in steps of at most two degrees of arc, so that a
 * long one bends with the globe, and drawn only where both ends of a
 * step are on the near side.
 *
 * @param marks - The marks so far
 * @param v - The view
 * @param a, b - The two places, as unit vectors
 * @param tone - The line's tone
 * @returns []Mark - The marks with the line's cells added
 */
func stroke(marks []Mark, v View, a, b [3]float64, tone uint8) []Mark {
	dot := a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
	steps := int(math.Acos(math.Max(-1, math.Min(1, dot)))*180/math.Pi/2) + 1
	px, py, pf := v.Point(a)
	for k := 1; k <= steps; k++ {
		t := float64(k) / float64(steps)
		m := [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
		if n := math.Sqrt(m[0]*m[0] + m[1]*m[1] + m[2]*m[2]); n > 1e-9 {
			m[0], m[1], m[2] = m[0]/n, m[1]/n, m[2]/n
		}
		x, y, f := v.Point(m)
		if pf && f {
			marks = segment(marks, v.W, v.H, px, py, x, y, tone)
		}
		px, py, pf = x, y, f
	}
	return marks
}

/**
 * segment - Marks the cells of a straight line on screen
 *
 * Each cell takes the stroke that follows the line into it. A line that
 * lies wholly off one side of the screen, or is longer than four times
 * the screen's width and height together, is left out.
 *
 * @param marks - The marks so far
 * @param w, h - The screen's size in cells
 * @param x0, y0 - The cell the line starts in
 * @param x1, y1 - The cell it ends in
 * @param tone - The line's tone
 * @returns []Mark - The marks with the line's cells added
 */
func segment(marks []Mark, w, h, x0, y0, x1, y1 int, tone uint8) []Mark {
	if (x0 < 0 && x1 < 0) || (y0 < 0 && y1 < 0) || (x0 >= w && x1 >= w) || (y0 >= h && y1 >= h) {
		return marks
	}
	dx, dy := abs(x1-x0), abs(y1-y0)
	if dx+dy > 4*(w+h) {
		return marks
	}
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx - dy
	mx, my := (x1-x0)*btoi(dx >= dy), (y1-y0)*btoi(dy > 0 && 2*dy >= dx)
	for {
		if x0 >= 0 && y0 >= 0 && x0 < w && y0 < h {
			marks = append(marks, Mark{x0, y0, strokeGlyph(mx, my), tone, false})
		}
		if x0 == x1 && y0 == y1 {
			return marks
		}
		e2 := 2 * err
		mx, my = 0, 0
		if e2 > -dy {
			err -= dy
			x0 += sx
			mx = sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
			my = sy
		}
	}
}

// strokeGlyph is the line character for a step of dx columns and dy rows
// (rows count downwards).
func strokeGlyph(dx, dy int) rune {
	switch {
	case dy == 0:
		return '─'
	case dx == 0:
		return '│'
	case (dx > 0) == (dy > 0):
		return '╲'
	}
	return '╱'
}

// btoi is 1 for true and 0 for false.
func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// abs is the size of v without its sign.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
