// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Ground
//
// Draws the landscape of the focus view: the ground as lines, with what
// is behind a hill hidden by it.
//
// It is drawn a column of dots at a time. A column is one direction over
// the ground (camera.go), so the ground is walked along it from the
// camera outwards, a dot's worth at a step. Each step's height puts it
// somewhere up the column; it can be seen only if that is above
// everything nearer, and the highest dot reached so far is all that has
// to be remembered to know.
//
// What is lit is not the surface but the lines on it:
//
//   contours   a line wherever the ground crosses a round height, brighter
//              the higher it is: slopes read as stacked lines, the way a
//              walking map shows them
//   mesh       a faint net of diamonds laid on the ground, which is what
//              gives flat country its floor and its sense of distance
//   ridges     the top of a hill where it stands in front of something
//              further off, in white
//   shore      where land meets water
//
// Under the lines the land can be given a surface: every cell the land
// covers takes a dark shade of background, lighter the higher the ground
// and lighter again where it faces the light, which comes from the left
// and a little from the camera. The sea is left black. That is what
// tells land from water at a glance, and a mountain's lit side from its
// dark one.
//
// A line is found by comparing a step with the one before it and with the
// same step in the column to its left: where the two fall either side of
// a contour (or a mesh line, or the shore), the line passes between them.
//
// The walk also leaves behind, for every column and step, how high the
// ground had reached by then. That is what tells a layer whether a point
// of its own (a border, a pin) is in view or behind a hill.

package iso

import "math"

// Heights is where the ground's shape comes from (internal/world/terrain):
// the height at a place, asked for at a grain in km.
type Heights interface {
	Height(lat, lon, grain float64) (metres float64, water, ok bool)
}

// What a step of the walk found.
const (
	kindVoid = iota // no terrain here
	kindWater
	kindLand
)

// step is one sample of the ground.
type step struct {
	kind    uint8
	contour int16   // which band of height it is in
	m       float32 // metres
	a, b    int32   // which diamond of the mesh it is in
}

// ground is the landscape of one frame.
type ground struct {
	o       optics
	ahead   []float64 // km ahead of the camera, per step
	skyline []int32   // per column and step: the highest dot reached by then
	spot    []Spot    // per cell: the ground last drawn in it
	light   []float32 // per cell: how lit the land in it is, summed
	lights  []uint16  // per cell: how many steps that sum is of
	steps   int
	// what the walk learned about the view
	low, high float64 // metres, of the land in view
	any       bool
}

// Spot is the ground behind a cell of the canvas. A cell no ground was
// drawn in has the zero Spot: latitude and longitude both 0.
type Spot struct {
	Lat, Lon float64
	Metres   float64
	Land     bool
}

// contourStep picks how far apart the contours are, metres: the finest
// round step that puts no more than ten between the lowest and highest
// ground in view, and 1000 at the most.
func contourStep(relief float64) float64 {
	for _, s := range []float64{10, 20, 25, 50, 100, 200, 250, 500, 1000} {
		if relief/s <= 10 {
			return s
		}
	}
	return 1000
}

// meshSize picks the mesh's diamond, km from corner to corner: the
// largest round size that still puts twelve or more across the span.
func meshSize(span float64) float64 {
	size := 1.0
	for _, s := range []float64{1, 2, 5, 10, 20, 50, 100, 200, 500} {
		if span/s >= 12 {
			size = s
		}
	}
	return size
}

/**
 * drawGround - Draws the landscape and remembers what hides what
 *
 * Whatever lit and shaded say, the walk is made in full: the skyline,
 * the ground behind each cell and the heights in view are always worked
 * out.
 *
 * @param cv - The canvas
 * @param o - The camera, worked out for this canvas
 * @param hs - The ground's shape
 * @param every - Metres between contours
 * @param lit - Whether to light the lines; false only works out what
 *              hides what
 * @param shaded - Whether to shade the land's surface
 * @param keep - Last frame's landscape, to reuse its memory; may be nil
 * @returns *ground - The frame's landscape, for layers to ask about: keep
 *                    itself when it was given
 */
func drawGround(cv *Canvas, o optics, hs Heights, every float64, lit, shaded bool, keep *ground) *ground {
	g := keep
	if g == nil {
		g = &ground{}
	}
	g.o = o
	w, h := o.w, o.h

	// The steps: each a dot further up level ground than the last.
	g.ahead = g.ahead[:0]
	for z := o.near; z < o.far && len(g.ahead) < 3*h; {
		g.ahead = append(g.ahead, z)
		z += math.Max(z*z/(o.height*o.drop), o.near/float64(h))
	}
	n := len(g.ahead)
	g.steps = n
	if cap(g.skyline) < w*n {
		g.skyline = make([]int32, w*n)
	}
	g.skyline = g.skyline[:w*n]
	if cap(g.spot) < cv.W*cv.H {
		g.spot = make([]Spot, cv.W*cv.H)
	}
	g.spot = g.spot[:cv.W*cv.H]
	clear(g.spot)
	if cap(g.light) < cv.W*cv.H {
		g.light, g.lights = make([]float32, cv.W*cv.H), make([]uint16, cv.W*cv.H)
	}
	g.light, g.lights = g.light[:cv.W*cv.H], g.lights[:cv.W*cv.H]
	clear(g.light)
	clear(g.lights)
	g.low, g.high, g.any = math.Inf(1), math.Inf(-1), false

	mesh := meshSize(o.cam.Span)
	prev := make([]step, n) // the column to the left
	cur := make([]step, n)
	for x := 0; x < w; x++ {
		// This column's direction over the ground.
		slope := (float64(x) + 0.5 - float64(w)/2) / o.focal
		top := int32(h) // the highest dot reached so far (smaller is higher)
		hidden := 0     // how many steps in a row have been behind something
		var last step
		for s := 0; s < n; s++ {
			z := g.ahead[s]
			right := slope * z
			fwd := z - o.back
			east := right*o.cosH + fwd*o.sinH
			north := -right*o.sinH + fwd*o.cosH
			lat, lon := o.place(east, north)
			m, water, ok := hs.Height(lat, lon, o.grain)

			st := step{kind: kindLand}
			switch {
			case !ok:
				st.kind = kindVoid
			case water:
				st.kind, m = kindWater, 0
			}
			if st.kind != kindVoid {
				st.contour = int16(math.Floor(m / every))
				st.a = int32(math.Floor((east + o.meshEast + north + o.meshNorth) / mesh))
				st.b = int32(math.Floor((east + o.meshEast - north - o.meshNorth) / mesh))
			}
			st.m = float32(m)
			cur[s] = st
			g.skyline[x*n+s] = top
			if st.kind == kindVoid {
				// Where the data ends the ground is taken as flat (at
				// zero metres) and bare, and hides what lies beyond it as
				// any ground would: nothing behind it is drawn down over
				// it.
				if edge := int32(math.Round(o.horizon + (o.height+o.base*o.stretch)/z*o.drop)); edge < top {
					top, hidden = max(edge, 0), 0
				}
				last = st
				continue
			}

			y := int32(math.Round(o.horizon + (o.height-(m-o.base)*o.stretch)/z*o.drop))
			if y >= top {
				hidden++
				last = st
				continue
			}
			if st.kind == kindLand {
				g.low, g.high, g.any = math.Min(g.low, m), math.Max(g.high, m), true
			}

			// In view. Which line, if any, passes here?
			tone := ToneNone
			left := prev[s]
			if x == 0 {
				left = st
			}
			before := last
			if s == 0 {
				before = st
			}
			// Stepping out from behind a hill: its top is a ridge.
			if lit && hidden >= ridgeSteps && top < int32(h) && st.kind == kindLand {
				cv.Dot(x, int(top), far(TonePeak, z, o))
			}
			steep := top-y > 2
			switch {
			case st.kind != before.kind && before.kind != kindVoid, st.kind != left.kind && left.kind != kindVoid:
				tone = ToneWater
			case st.kind == kindLand && (st.contour != before.contour || st.contour != left.contour):
				tone = far(heightTone(m, o), z, o)
			case steep, z > o.back*meshReach:
				// No mesh on a slope or far off: it only muddies them.
			case st.a != before.a || st.b != before.b || st.a != left.a || st.b != left.b:
				tone = ToneFar
				if st.kind == kindWater {
					tone = ToneGrid
				}
			}
			if tone != ToneNone && lit {
				// On a slope facing the camera a step climbs several
				// dots: the line is carried down to meet the last one.
				reach := int32(1)
				if tone != ToneFar && tone != ToneGrid {
					reach = min(top-y, 3)
				}
				for d := int32(0); d < reach; d++ {
					cv.Dot(x, int(y+d), tone)
				}
			}
			if shaded && st.kind == kindLand {
				// How lit the surface is here: by how the ground rises
				// to the right (it faces the light) and away from the
				// camera (it faces us), measured in the stretched picture.
				tilt := 0.0
				if left.kind == kindLand {
					tilt += 3.0 * float64(st.m-left.m) * o.stretch / (z / o.focal)
				}
				if before.kind == kindLand && s > 0 {
					tilt += 1.5 * float64(st.m-before.m) * o.stretch / (z - g.ahead[s-1])
				}
				high := 0.0
				if o.toneHigh-o.toneLow > 1 {
					high = math.Min(math.Max((m-o.toneLow)/(o.toneHigh-o.toneLow), 0), 1)
				}
				v := float32(0.16 + 0.34*high + 0.50*math.Min(math.Max(tilt, -1), 1))
				// Every cell the surface covers from this step's dot
				// down to the last one's.
				for cy := max(int(y)/4, 0); cy <= min(int(top-1)/4, cv.H-1); cy++ {
					g.light[cy*cv.W+x/2] += v
					g.lights[cy*cv.W+x/2]++
				}
			}
			if cx, cy := x/2, int(y)/4; cy >= 0 && cy < cv.H {
				g.spot[cy*cv.W+cx] = Spot{Lat: lat, Lon: lon, Metres: m, Land: st.kind == kindLand}
			}
			top, hidden, last = y, 0, st
		}
		prev, cur = cur, prev
	}
	if shaded {
		for i, n := range g.lights {
			if n > 0 {
				v := math.Min(math.Max(float64(g.light[i])/float64(n), 0), 1)
				cv.shade[i] = uint8(1 + int(v*float64(Shades-1)+0.5))
			}
		}
	}
	return g
}

const (
	// ridgeSteps is how many steps must be hidden behind a rise for its
	// top to count as a ridge; fewer, and every bump on a plain is one.
	ridgeSteps = 3
	// meshReach is how far out the mesh is drawn, in camera distances.
	meshReach = 2.2
	// hazeFrom is where the ground starts to dim with distance, likewise.
	hazeFrom = 2.0
)

// far dims a tone a step for ground a long way off.
func far(t Tone, ahead float64, o optics) Tone {
	if ahead < o.back*hazeFrom {
		return t
	}
	switch t {
	case TonePeak:
		return ToneHigh
	case ToneHigh:
		return ToneMid
	case ToneMid:
		return ToneLow
	}
	return ToneFar
}

// heightTone is the tone of a contour at a height: by where it stands
// between the lowest and highest ground the last frame had in view.
func heightTone(m float64, o optics) Tone {
	lo, hi := o.toneLow, o.toneHigh
	if hi-lo < 1 {
		return ToneMid
	}
	switch t := (m - lo) / (hi - lo); {
	case t > 0.86:
		return TonePeak
	case t > 0.6:
		return ToneHigh
	case t > 0.3:
		return ToneMid
	}
	return ToneLow
}

/**
 * seen - Reports whether a point is in front of the ground
 *
 * The point is seen when it is no lower than the highest dot the ground
 * nearer than it reached in its column. A point up to two dots below
 * that still counts.
 *
 * @param x, y - The point on the canvas, in dots
 * @param ahead - How far ahead of the camera it is, km
 * @returns bool - Whether it can be seen; false off the canvas's sides
 */
func (g *ground) seen(x, y int, ahead float64) bool {
	if x < 0 || x >= g.o.w || g.steps == 0 {
		return false
	}
	// The last step nearer than the point.
	lo, hi := 0, g.steps-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if g.ahead[mid] <= ahead {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return int32(y) <= g.skyline[x*g.steps+lo]+2
}
