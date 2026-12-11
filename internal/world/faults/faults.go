// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Faults
//
// Where the Earth's crust is broken: the world layer /world=faults draws,
// and the lines an earthquake breaks along.
//
// Two kinds of line are kept, and the layer colours them apart:
//
//   MAJOR  The boundaries between the tectonic plates (Bird's model
//          PB2002): the Ring of Fire, the mid-ocean ridges, the
//          Himalayan front. Named for the two plates they part,
//          "Pacific / North America". Nearly every great earthquake is
//          on one of these.
//
//   OTHER  Active faults inside the plates (GEM Global Active Faults
//          Database, CC BY-SA 4.0), about half of them named: "San
//          Andreas (Parkfield)", "North Anatolian". Thousands of them, so
//          they are drawn only once the view is close enough to tell
//          them apart.
//
// Both are embedded (res/data/faults/faults.bin, built by cmd/faultbuild);
// nothing is fetched at runtime.
//
// The package knows where faults are and how to trace them onto a screen
// it is given a projection for. It knows nothing of colours beyond the
// two tones it names, nor of earthquakes: ruin asks it for the stretch of
// fault nearest an epicentre (Rupture) and does the rest.
//
// A Set is read-only once loaded and safe to share.

package faults

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/geo"
	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// ID is the layer's canonical name.
const ID = "faults"

// The layer's variants: one kind of line without the other.
const (
	OnlyMain   = "main"
	OnlyOthers = "others"
)

// Kind is how the two sides of a fault move.
type Kind uint8

// The values are the kind byte of faults.bin, as cmd/faultbuild writes
// it: a kind's place in this list must not change.
const (
	Subduction Kind = iota // one plate dives under another
	Ridge                  // plates part and new sea floor is made
	Transform              // plates slide past each other
	Rift                   // a continent pulling apart
	Collision              // plates meeting with neither diving
	Normal                 // the crust stretching
	Reverse                // the crust shortening
	StrikeSlip             // the sides sliding past
	Other
)

// String is the kind in words; a value past Other reads as "fault".
func (k Kind) String() string {
	return [...]string{"subduction zone", "spreading ridge", "transform fault", "rift",
		"collision zone", "normal fault", "reverse fault", "strike-slip fault", "fault"}[min(k, Other)]
}

// Tones the layer paints in; the caller places them in its palette.
const (
	ToneMajor uint8 = iota
	ToneOther
)

/**
 * Palette - The colours behind the tones
 *
 * @returns []string - Hex colours indexed by tone
 */
func Palette() []string {
	return []string{
		ToneMajor: "#E5484D", // red
		ToneOther: "#E6D9A3", // pale yellow
	}
}

// earthKm is the Earth's mean radius, which turns an angle into km.
const earthKm = 6371.0

// Fault is one line.
type Fault struct {
	Name  string // "" for the many unnamed ones
	Kind  Kind
	Major bool // a boundary between plates

	Points   [][3]float64 // unit vectors along it
	LengthKm float64

	centre [3]float64 // the middle of the cap that holds it
	reach  float64    // that cap's angular radius, radians

	runs [][][]float64 // the line as places, each {lon, lat}; cut at the date line
	box  [4]float64    // what holds it: west, south, east, north
	mid  [2]float64    // its middle point by count, {lon, lat}
}

// Set is every fault.
type Set struct {
	faults []Fault
	major  int // how many are plate boundaries
}

/**
 * Load - Decodes the embedded fault map
 *
 * The file is the four bytes "GFL1" and then, gzipped and little-endian,
 * a uint32 count of faults and for each: a kind byte, a name length byte
 * and the name, a uint16 count of points, and each point as two int16s,
 * latitude then longitude in hundredths of a degree. A fault with fewer
 * than two points is taken as corruption.
 *
 * @param data - Contents of res/data/faults/faults.bin
 * @returns *Set - The faults; nil on error
 * @returns error - When the file is not a fault map or is cut short
 */
func Load(data []byte) (*Set, error) {
	if len(data) < 4 || string(data[:4]) != "GFL1" {
		return nil, errors.New("faults: not a fault map")
	}
	zr, err := gzip.NewReader(bytes.NewReader(data[4:]))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	bad := errors.New("faults: fault map is cut short")
	if len(raw) < 4 {
		return nil, bad
	}
	count := int(binary.LittleEndian.Uint32(raw))
	raw = raw[4:]

	s := &Set{}
	for i := 0; i < count; i++ {
		if len(raw) < 2 || len(raw) < 4+int(raw[1]) {
			return nil, bad
		}
		kind, n := Kind(raw[0]), int(raw[1])
		name := string(raw[2 : 2+n])
		points := int(binary.LittleEndian.Uint16(raw[2+n:]))
		raw = raw[4+n:]
		if len(raw) < points*4 || points < 2 {
			return nil, bad
		}
		f := Fault{Name: name, Kind: kind, Points: make([][3]float64, points)}
		for j := range f.Points {
			lat := float64(int16(binary.LittleEndian.Uint16(raw[j*4:]))) / 100
			lon := float64(int16(binary.LittleEndian.Uint16(raw[j*4+2:]))) / 100
			f.Points[j] = geo.UnitVector(lat, lon)
		}
		raw = raw[points*4:]
		s.add(f)
	}
	return s, nil
}

/**
 * FromLines - Builds a set from lines given directly
 *
 * For tests, and for callers with faults of their own rather than the
 * embedded map. Every line must have at least one point: an empty one
 * panics.
 *
 * @param lines - The faults, each with its places as lat, lon pairs
 * @returns *Set - The set, with the lines in the order given
 */
func FromLines(lines ...Line) *Set {
	s := &Set{}
	for _, l := range lines {
		f := Fault{Name: l.Name, Kind: l.Kind}
		for _, p := range l.Points {
			f.Points = append(f.Points, geo.UnitVector(p[0], p[1]))
		}
		s.add(f)
	}
	return s
}

// Line is a fault as it is written down: a name, a kind, and places.
type Line struct {
	Name   string
	Kind   Kind
	Points [][2]float64 // latitude, longitude
}

/**
 * add - Works out what is kept about a fault and adds it to the set
 *
 * From the points alone it derives: whether the fault is a plate
 * boundary, its length, the cap that holds it (centre and reach), its
 * box in degrees, its middle point, and the line as runs of places, cut
 * wherever two neighbouring points are more than 180 degrees of
 * longitude apart.
 *
 * @param f - The fault, with Name, Kind and Points set
 */
func (s *Set) add(f Fault) {
	// A plate boundary is named for its two plates; that is also how the
	// file tells them from faults of the same kind inside a plate.
	f.Major = f.Kind <= Collision && strings.Contains(f.Name, " / ")
	var sum [3]float64
	for i, p := range f.Points {
		for j := range sum {
			sum[j] += p[j]
		}
		if i > 0 {
			f.LengthKm += angle(f.Points[i-1], p) * earthKm
		}
	}
	if n := math.Sqrt(dot(sum, sum)); n > 0 {
		f.centre = [3]float64{sum[0] / n, sum[1] / n, sum[2] / n}
	} else {
		f.centre = f.Points[0]
	}
	for _, p := range f.Points {
		f.reach = math.Max(f.reach, angle(f.centre, p))
	}
	if f.Major {
		s.major++
	}
	f.box = [4]float64{180, 90, -180, -90}
	var run [][]float64
	for i, p := range f.Points {
		lat := math.Asin(math.Min(math.Max(p[1], -1), 1)) * 180 / math.Pi
		lon := math.Atan2(p[2], p[0]) * 180 / math.Pi
		if len(run) > 0 && math.Abs(lon-run[len(run)-1][0]) > 180 {
			// Over the date line: the line carries on as another run.
			f.runs, run = append(f.runs, run), nil
		}
		run = append(run, []float64{lon, lat})
		f.box = [4]float64{math.Min(f.box[0], lon), math.Min(f.box[1], lat), math.Max(f.box[2], lon), math.Max(f.box[3], lat)}
		if i == len(f.Points)/2 {
			f.mid = [2]float64{lon, lat}
		}
	}
	f.runs = append(f.runs, run)
	s.faults = append(s.faults, f)
}

/**
 * Within - The faults that may cross a rectangle of the world
 *
 * For views that draw the ground themselves (the focus view) and lay the
 * lines over it: each fault is handed over as runs of places.
 *
 * @param south, north, west, east - The rectangle, degrees
 * @param visit - Called for each fault: the fault, its line as runs of
 *                {lon, lat} places, and its middle point
 */
func (s *Set) Within(south, north, west, east float64, visit func(f *Fault, runs [][][]float64, mid [2]float64)) {
	for i := range s.faults {
		f := &s.faults[i]
		if f.box[0] <= east && f.box[2] >= west && f.box[1] <= north && f.box[3] >= south {
			visit(f, f.runs, f.mid)
		}
	}
}

// Count reports how many plate-boundary lines and other faults there are.
func (s *Set) Count() (major, other int) { return s.major, len(s.faults) - s.major }

// Layer is the layer's descriptor for the world layer set.
func (s *Set) Layer() world.Layer {
	return world.Layer{
		ID:      ID,
		Aliases: []string{"fault", "flt", "faultlines", "plates"},
		Title:   "Fault lines",
		Description: "Plate boundaries in red; active faults inside the plates in pale yellow " +
			"once you zoom in. Earthquakes break along them.",
		Variants: []world.Variant{
			{Name: OnlyMain, Aliases: []string{"major", "plates"}, Title: "plate boundaries only"},
			{Name: OnlyOthers, Aliases: []string{"other", "minor"}, Title: "faults inside the plates only"},
		},
	}
}

// dot is the dot product of two vectors.
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

// angle is the angle between two unit vectors, in radians.
func angle(a, b [3]float64) float64 {
	return math.Acos(math.Min(math.Max(dot(a, b), -1), 1))
}

// View is what tracing needs to know about the screen.
type View struct {
	W, H int
	// Point maps a place to a screen cell, which may lie off screen;
	// front is false when the place is on the far side of the Earth.
	Point func(v [3]float64) (x, y int, front bool)
	// Centre is the place in the middle of the view and Reach how far
	// from it anything on screen can be, radians.
	Centre [3]float64
	Reach  float64
	// NoMajors leaves the plate boundaries out. Others says whether the
	// faults inside the plates are drawn, and Names whether those are
	// labelled.
	NoMajors      bool
	Others, Names bool
}

// Mark is one cell of the traced layer.
type Mark struct {
	X, Y  int
	Glyph rune
	Tone  uint8
}

/**
 * Trace - Draws the faults for a view
 *
 * Lines are drawn with the stroke that follows them (─ │ ╱ ╲), so a fault
 * reads as a line and never as a border, and plate boundaries go over
 * the other faults. Labels come last, where there is room.
 *
 * @param v - The view
 * @param free - Reports whether a cell is empty of everything else, for
 *               placing labels; nil = everywhere
 * @returns []Mark - Cells to draw, in order
 */
func (s *Set) Trace(v View, free func(x, y int) bool) []Mark {
	if v.W <= 0 || v.H <= 0 {
		return nil
	}
	// 0 = nothing, 1 = other fault, 2 = plate boundary, 3 = a label.
	mask := make([]uint8, v.W*v.H)
	glyphs := make([]rune, v.W*v.H)
	type seen struct {
		f     *Fault
		cells int
		x, y  int // where its label goes: the end of a step drawn near its middle
	}
	var shown []seen

	for i := range s.faults {
		f := &s.faults[i]
		if (f.Major && v.NoMajors) || (!f.Major && !v.Others) {
			continue
		}
		if angle(f.centre, v.Centre) > v.Reach+f.reach {
			continue
		}
		level := uint8(1)
		if f.Major {
			level = 2
		}
		sn := seen{f: f}
		var px, py int
		var prev bool
		for j, p := range f.Points {
			x, y, front := v.Point(p)
			if front && prev {
				n := line(mask, glyphs, v.W, v.H, px, py, x, y, level)
				if n > 0 && (sn.cells == 0 || j <= len(f.Points)/2+1) {
					sn.x, sn.y = min(max(x, 0), v.W-1), min(max(y, 0), v.H-1)
				}
				sn.cells += n
			}
			px, py, prev = x, y, front
		}
		if sn.cells > 0 {
			shown = append(shown, sn)
		}
	}

	var marks []Mark
	for i, level := range mask {
		if level != 0 {
			marks = append(marks, Mark{i % v.W, i / v.W, glyphs[i], ToneMajor + (2 - level)})
		}
	}

	// Labels: plate boundaries first, then whichever line shows the most
	// cells; one per name, never over or touching a line or another label.
	sort.SliceStable(shown, func(a, b int) bool {
		if shown[a].f.Major != shown[b].f.Major {
			return shown[a].f.Major
		}
		return shown[a].cells > shown[b].cells
	})
	named := map[string]bool{}
	labels := 0
	for _, sn := range shown {
		if labels >= maxLabels {
			break
		}
		text := sn.f.Label()
		if text == "" || named[text] || sn.cells < minLabelCells || (!sn.f.Major && !v.Names) {
			continue
		}
		tone := ToneOther
		if sn.f.Major {
			tone = ToneMajor
		}
		runes := []rune(text)
		for _, dy := range []int{-1, 1, -2, 2} {
			x0, y := sn.x+2, sn.y+dy
			if x0+len(runes)+1 >= v.W {
				x0 = sn.x - 2 - len(runes)
			}
			if y < 0 || y >= v.H || x0 < 1 {
				continue
			}
			ok := true
			for x := x0 - 1; x <= x0+len(runes) && ok; x++ {
				ok = mask[y*v.W+x] == 0 && (free == nil || free(x, y))
			}
			if !ok {
				continue
			}
			for k, r := range runes {
				mask[y*v.W+x0+k] = 3 // taken
				if r != ' ' {
					marks = append(marks, Mark{x0 + k, y, r, tone})
				}
			}
			mask[y*v.W+x0-1], mask[y*v.W+x0+len(runes)] = 3, 3
			named[text] = true
			labels++
			break
		}
	}
	return marks
}

// How many labels a view carries, and how much of a line must show to
// earn one.
const (
	maxLabels     = 14
	minLabelCells = 6
)

// Label is the name a fault is labelled with: plate boundaries in
// capitals, a fault's own name without the part in brackets that tells
// its sections apart ("San Andreas (Parkfield)" -> "San Andreas").
func (f *Fault) Label() string {
	name := f.Name
	if i := strings.IndexAny(name, "(["); i > 0 {
		name = name[:i]
	}
	name = strings.TrimSpace(name)
	if f.Major {
		// Either plate may be written first; one label for both ways.
		a, b, _ := strings.Cut(strings.ToUpper(name), " / ")
		if b < a {
			a, b = b, a
		}
		return a + " / " + b
	}
	return name
}

// stroke is the glyph for a line heading (dx, dy) across the screen.
func stroke(dx, dy int) rune {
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

/**
 * line - Marks the cells from one point to another (Bresenham)
 *
 * Each cell takes the stroke that follows the line into it. Where lines
 * cross, the higher level keeps the cell, and of two at the same level
 * the first drawn. A step more than 4*(w+h) cells long is not drawn at
 * all, even where it crosses the screen.
 *
 * @param mask - The level of each cell so far, row by row
 * @param glyphs - The stroke in each cell so far
 * @param w, h - Screen size
 * @param x0, y0 - Where the step starts; may be off screen
 * @param x1, y1 - Where it ends; may be off screen
 * @param level - 1 for a fault inside a plate, 2 for a plate boundary
 * @returns int - How many of the step's cells fell on screen
 */
func line(mask []uint8, glyphs []rune, w, h, x0, y0, x1, y1 int, level uint8) int {
	// Wholly off one side of the screen: nothing to mark, and nothing to
	// walk (zoomed in, an off-screen end can be a very long way off).
	if (x0 < 0 && x1 < 0) || (y0 < 0 && y1 < 0) || (x0 >= w && x1 >= w) || (y0 >= h && y1 >= h) {
		return 0
	}
	dx, dy := abs(x1-x0), abs(y1-y0)
	if dx+dy > 4*(w+h) {
		return 0
	}
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err, n := dx-dy, 0
	// The stroke into the first cell is the line's own heading.
	glyph := stroke((x1-x0)*boolInt(dx >= dy), (y1-y0)*boolInt(dy > 0 && 2*dy >= dx))
	for {
		if x0 >= 0 && y0 >= 0 && x0 < w && y0 < h {
			if i := y0*w + x0; mask[i] < level || (mask[i] == level && glyphs[i] == 0) {
				mask[i], glyphs[i] = level, glyph
			}
			n++
		}
		if x0 == x1 && y0 == y1 {
			return n
		}
		e2 := 2 * err
		mx, my := 0, 0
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
		glyph = stroke(mx, my)
	}
}

// boolInt is 1 for true and 0 for false.
func boolInt(b bool) int {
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

// greatLengthKm is the shortest break that counts as a great earthquake's
// (ruin.BreakKm gives it at about M7.6).
const greatLengthKm = 100.0

/**
 * Rupture - The stretch of fault an earthquake breaks
 *
 * Finds the fault nearest an epicentre and returns the part of it within
 * half the rupture's length either way along the line, or less where the
 * fault ends first. A plate boundary's distance is counted at 0.7 of what
 * it is, so one is chosen over a slightly nearer fault and may lie up to
 * withinKm/0.7 away. For a break of greatLengthKm or more only plate
 * boundaries are looked at first.
 *
 * @param lat, lon - Epicentre, degrees
 * @param lengthKm - How long the break is
 * @param withinKm - How far from the epicentre a fault may be and still
 *                   be the one that broke
 * @returns [][3]float64 - Unit vectors along the break; nil when no
 *                         fault is that near
 * @returns *Fault - The fault it is on
 */
func (s *Set) Rupture(lat, lon, lengthKm, withinKm float64) ([][3]float64, *Fault) {
	at := geo.UnitVector(lat, lon)
	within := withinKm / earthKm
	var best *Fault
	var origin [3]float64 // the point of the fault nearest the epicentre
	bestAt := 0           // the step of the fault it lies on
	// A great earthquake (a break of greatLengthKm or more) is the plate
	// boundary's doing if one is in reach, however many small faults lie
	// nearer the epicentre; otherwise the nearest fault of any kind, a
	// plate boundary winning a near tie.
	for _, majorOnly := range []bool{true, false} {
		if majorOnly && lengthKm < greatLengthKm {
			continue
		}
		bestGap := within
		for i := range s.faults {
			f := &s.faults[i]
			if (majorOnly && !f.Major) || angle(f.centre, at) > f.reach+within {
				continue
			}
			for j := 0; j+1 < len(f.Points); j++ {
				// The point of this step nearest the epicentre.
				p := between(f.Points[j], f.Points[j+1], at)
				gap := angle(p, at)
				if f.Major {
					gap *= 0.7
				}
				if gap < bestGap {
					best, bestAt, bestGap, origin = f, j, gap, p
				}
			}
		}
		if best != nil {
			break
		}
	}
	if best == nil {
		return nil, nil
	}

	// Walk half the length each way along the line from that point,
	// ending part-way along a step where the length runs out.
	half := lengthKm / 2 / earthKm
	walk := func(next, step int) [][3]float64 {
		var out [][3]float64
		from, left := origin, half
		for j := next; j >= 0 && j < len(best.Points) && left > 0; j += step {
			to := best.Points[j]
			d := angle(from, to)
			if d > left {
				t := left / d
				out = append(out, unit([3]float64{from[0] + (to[0]-from[0])*t, from[1] + (to[1]-from[1])*t, from[2] + (to[2]-from[2])*t}))
				break
			}
			if d > 0 {
				out = append(out, to)
			}
			from, left = to, left-d
		}
		return out
	}
	back := walk(bestAt, -1)
	line := make([][3]float64, 0, len(back)+1)
	for j := len(back) - 1; j >= 0; j-- {
		line = append(line, back[j])
	}
	line = append(line, origin)
	return append(line, walk(bestAt+1, 1)...), best
}

// between is the point of the step a-b nearest a place.
func between(a, b, at [3]float64) [3]float64 {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	l := dot(ab, ab)
	if l == 0 {
		return a
	}
	t := ((at[0]-a[0])*ab[0] + (at[1]-a[1])*ab[1] + (at[2]-a[2])*ab[2]) / l
	t = math.Min(math.Max(t, 0), 1)
	return unit([3]float64{a[0] + ab[0]*t, a[1] + ab[1]*t, a[2] + ab[2]*t})
}

// unit is v scaled to length one; v must not be the zero vector.
func unit(v [3]float64) [3]float64 {
	n := math.Sqrt(dot(v, v))
	return [3]float64{v[0] / n, v[1] / n, v[2] / n}
}
