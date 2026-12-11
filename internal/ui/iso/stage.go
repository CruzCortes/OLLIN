// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Stage
//
// What a layer of the focus view draws on. A layer knows places (a
// border's corners, an airport) and nothing about cameras; the stage
// takes a place and puts it on the glass, on the ground and behind the
// hills where it belongs.

package iso

import "math"

// Layer is one kind of thing the focus view can show over the ground.
type Layer interface {
	ID() string // what it is called in commands ("borders")
	Draw(s *Stage)
}

// Bounds is a rectangle of the world, degrees.
type Bounds struct {
	South, North, West, East float64
}

// Holds reports whether a place is inside.
func (b Bounds) Holds(lat, lon float64) bool {
	return lat >= b.South && lat <= b.North && lon >= b.West && lon <= b.East
}

// Meets reports whether a box (west, south, east, north: a feature's own
// order) touches the rectangle.
func (b Bounds) Meets(box [4]float64) bool {
	return box[0] <= b.East && box[2] >= b.West && box[1] <= b.North && box[3] >= b.South
}

// Stage is the glass a layer draws on, for one frame.
type Stage struct {
	cv     *Canvas
	g      *ground
	hs     Heights
	Labels bool // whether names are wanted
	bounds Bounds
}

// Bounds is the ground the view holds, a little generously.
func (s *Stage) Bounds() Bounds { return s.bounds }

// Span is how many km of ground cross the screen.
func (s *Stage) Span() float64 { return s.g.o.cam.Span }

/**
 * spot - Puts a place on the canvas, standing on the ground there
 * @param lat, lon - The place
 * @returns x, y - Where it falls, in dots; 0, 0 when it cannot be placed
 * @returns seen - Whether it can be seen: false where there is no
 *                 terrain, off the canvas, or behind a hill
 */
func (s *Stage) spot(lat, lon float64) (x, y int, seen bool) {
	o := &s.g.o
	east, north := o.ground(lat, lon)
	right, ahead := o.view(east, north)
	m, _, ok := s.hs.Height(lat, lon, o.grain)
	if !ok {
		return 0, 0, false
	}
	fx, fy, ok := o.project(right, ahead, o.drawn(m))
	if !ok || fx < -1 || fy < -1 || fx > float64(o.w) || fy > float64(o.h) {
		return 0, 0, false
	}
	x, y = int(fx), int(fy)
	return x, y, s.g.seen(x, y, ahead)
}

/**
 * Path - Draws a line through places
 *
 * The line is walked a little at a time, so on the ground it follows
 * every rise and dip and is cut where a hill hides it.
 *
 * @param points - The places in order, each {lon, lat}
 * @param t - The line's tone
 */
func (s *Stage) Path(points [][]float64, t Tone) {
	pace := s.Span() / 150 / kmPerDegree // degrees between dots of the walk
	havePrev, px, py := false, 0, 0
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if !s.near(a, b) {
			havePrev = false
			continue
		}
		n := int(math.Ceil(math.Hypot(b[0]-a[0], b[1]-a[1]) / pace))
		n = min(max(n, 1), 4000)
		for k := 0; k <= n; k++ {
			f := float64(k) / float64(n)
			x, y, seen := s.spot(a[1]+(b[1]-a[1])*f, a[0]+(b[0]-a[0])*f)
			if !seen {
				havePrev = false
				continue
			}
			if havePrev && abs(x-px) <= 6 && abs(y-py) <= 6 {
				s.cv.Line(px, py, x, y, t)
			} else {
				s.cv.Dot(x, y, t)
			}
			havePrev, px, py = true, x, y
		}
	}
}

// near reports whether a stretch of line could cross the view.
func (s *Stage) near(a, b []float64) bool {
	bd := s.bounds
	return math.Max(a[0], b[0]) >= bd.West && math.Min(a[0], b[0]) <= bd.East &&
		math.Max(a[1], b[1]) >= bd.South && math.Min(a[1], b[1]) <= bd.North
}

/**
 * Pin - Marks a place: a stalk standing on it, a mark at the top, a name
 * @param lat, lon - The place
 * @param mark - The character at the top of the stalk
 * @param name - Written beside the mark when names are wanted; may be ""
 * @param t - The tone of the mark and the name
 * @returns bool - Whether it was drawn (in view, and room for it)
 */
func (s *Stage) Pin(lat, lon float64, mark rune, name string, t Tone) bool {
	x, y, seen := s.spot(lat, lon)
	if !seen {
		return false
	}
	const stalk = 9 // dots
	cx, cy := x/2, (y-stalk)/4
	if cy < 1 || cx < 1 || cx >= s.cv.W-1 || s.cv.glyph[cy*s.cv.W+cx] != 0 {
		return false
	}
	if s.Labels && name != "" {
		// A name is written only where it does not run into another.
		for i := -1; i <= len([]rune(name))+2; i++ {
			if nx := cx + i; nx >= s.cv.W || s.cv.glyph[cy*s.cv.W+nx] != 0 {
				return false
			}
		}
	}
	s.cv.Line(x, y, x, cy*4+3, ToneDim)
	s.cv.Put(cx, cy, mark, t)
	if s.Labels && name != "" {
		s.cv.Text(cx+2, cy, name, t)
	}
	return true
}

// Word writes a name centred on a place, when names are wanted, the
// place is in view, and the name fits clear of the canvas's edge and of
// anything already written.
func (s *Stage) Word(lat, lon float64, name string, t Tone) {
	if !s.Labels || name == "" {
		return
	}
	x, y, seen := s.spot(lat, lon)
	if !seen {
		return
	}
	r := []rune(name)
	cx, cy := x/2-len(r)/2, y/4
	if cx < 1 || cx+len(r) >= s.cv.W || cy < 1 || cy >= s.cv.H-1 {
		return
	}
	for i := -1; i <= len(r); i++ {
		if s.cv.glyph[cy*s.cv.W+cx+i] != 0 {
			return
		}
	}
	s.cv.Text(cx, cy, name, t)
}

// viewBounds works out the ground a camera holds: the rectangle round
// the four corners of the level ground it shows, taken a tenth wider.
func viewBounds(o *optics) Bounds {
	b := Bounds{South: 90, North: -90, West: 180, East: -180}
	for _, z := range []float64{o.near, o.far} {
		for _, side := range []float64{-1, 1} {
			right, fwd := side*lens*z*1.1, z-o.back
			lat, lon := o.place(right*o.cosH+fwd*o.sinH, -right*o.sinH+fwd*o.cosH)
			b.South, b.North = math.Min(b.South, lat), math.Max(b.North, lat)
			b.West, b.East = math.Min(b.West, lon), math.Max(b.East, lon)
		}
	}
	return b
}
