// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Camera
//
// Where the focus view is looked at from: a camera in the air, behind
// and above the place it is aimed at, looking forward and down.
//
// The picture is a perspective with the lens shifted, the way old flight
// games drew the ground: what is far is small and near the top, but an
// upright thing stays upright on the glass wherever it is. So a column
// of the screen is one direction over the ground, which is what lets the
// landscape be drawn a column at a time (ground.go) and a point be hidden
// by the hill in front of it with one comparison.
//
// A shifted lens alone draws the ground deeper than it is wide the more
// the camera looks down (by the tangent of the tilt: nearly double at 62
// degrees). So the picture is squeezed from top to bottom by the cosine
// of the tilt, which is what a camera really tipped down would see at
// the middle of its view: a square of ground is as deep as the sine of
// the tilt says, a full square from straight above, and what stands
// upright grows shorter the more it is looked down on.
//
// Positions on the ground are kilometres east and north of the place the
// camera is aimed at; the flat-map sums that turn degrees into those are
// good for the few hundred kilometres a view holds.

package iso

import "math"

const (
	kmPerDegree = 111.2 // km to a degree along a meridian or the equator

	// Camera limits.
	MinSpan, MaxSpan = 12.0, 5200.0 // km of ground across the screen
	MinTilt, MaxTilt = 14.0, 80.0   // degrees the camera looks down
	DefaultTilt      = 27.0         // the tilt a view arrives with

	// grainDots is how many dots across the smallest feature of the ground
	// is drawn: finer, and the contours turn to noise.
	grainDots = 5.0

	lens = 0.52 // half the view's width over the distance to it (about 55 degrees across)
)

// Camera is the view's point of view.
type Camera struct {
	Lat, Lon float64 // the place it is aimed at, degrees
	Span     float64 // km of ground across the screen at that place
	Heading  float64 // degrees clockwise from north that it faces
	Tilt     float64 // degrees it looks down from level
	Rise     float64 // how tall the ground is drawn: 0 flat, 1 in full
}

// Clamp keeps the camera inside its limits.
func (c *Camera) Clamp() {
	c.Span = math.Min(math.Max(c.Span, MinSpan), MaxSpan)
	c.Tilt = math.Min(math.Max(c.Tilt, MinTilt), MaxTilt)
	c.Heading = math.Mod(math.Mod(c.Heading, 360)+360, 360)
	c.Lat = math.Min(math.Max(c.Lat, -85), 85)
	for c.Lon > 180 {
		c.Lon -= 360
	}
	for c.Lon < -180 {
		c.Lon += 360
	}
}

// Fly moves the place the camera is aimed at: forward and to the right
// are shares of the span (0.1 forward is a tenth of a screen).
func (c *Camera) Fly(forward, right float64) {
	h := c.Heading * math.Pi / 180
	east := (forward*math.Sin(h) + right*math.Cos(h)) * c.Span
	north := (forward*math.Cos(h) - right*math.Sin(h)) * c.Span
	c.Lat += north / kmPerDegree
	c.Lon += east / (kmPerDegree * math.Cos(c.Lat*math.Pi/180))
	c.Clamp()
}

// Stretch is how many times taller than life the ground is drawn. From
// far up, a mountain range true to scale is a ripple; close in, it needs
// little help.
func (c *Camera) Stretch() float64 {
	return math.Min(math.Max(c.Span/55, 1.6), 30) * c.Rise
}

// optics is the camera worked out for one size of canvas.
type optics struct {
	cam        Camera
	w, h       int     // dots
	focal      float64 // dots per unit of slope, across
	drop       float64 // the same down the canvas: focal squeezed by the tilt
	back       float64 // km the camera stands behind its aim
	height     float64 // km the camera is above the aim's own level
	horizon    float64 // the dot row level ground runs out at (often above the canvas)
	sinH, cosH float64
	cosLat     float64
	near, far  float64 // km ahead of the camera that the canvas shows of level ground
	stretch    float64 // km drawn per metre of height
	base       float64 // metres: the height taken as the floor
	grain      float64 // km: the finest ground worth asking for
	// Where the camera's aim is on the world, km: the mesh is counted from
	// the world and not from the camera, so it slides underfoot in flight.
	meshEast, meshNorth float64
	toneLow             float64 // metres: the ground drawn dimmest
	toneHigh            float64 // metres: the ground drawn in white
}

/**
 * optics - Works out, once a frame, what the camera needs to project with
 *
 * toneLow and toneHigh are left at zero: the view fills them in from the
 * heights it remembers (view.go).
 *
 * @param w, h - The canvas, in dots
 * @param base - The height taken as the floor, metres
 * @returns optics - The camera's place behind and above its aim, the
 *                   horizon's row, how much level ground the canvas
 *                   shows, the stretch, the grain and the mesh's origin
 */
func (c Camera) optics(w, h int, base float64) optics {
	o := optics{cam: c, w: w, h: h, base: base}
	o.focal = float64(w) / 2 / lens
	o.back = c.Span / (2 * lens)
	tilt := math.Tan(c.Tilt * math.Pi / 180)
	o.drop = o.focal * math.Cos(c.Tilt*math.Pi/180)
	o.height = o.back * tilt
	o.horizon = float64(h)/2 - tilt*o.drop
	rad := c.Heading * math.Pi / 180
	o.sinH, o.cosH = math.Sin(rad), math.Cos(rad)
	o.cosLat = math.Max(math.Cos(c.Lat*math.Pi/180), 0.05)
	o.stretch = c.Stretch() / 1000
	o.meshEast, o.meshNorth = c.Lon*kmPerDegree*o.cosLat, c.Lat*kmPerDegree
	o.grain = c.Span / float64(w) * grainDots
	// Level ground meets the bottom row at near, and the top row at far.
	// If the horizon is on the canvas, or less than four dots above it,
	// far is the ground four dots below the horizon. Either way far is
	// no more than five times the camera's distance from its aim.
	o.near = o.height * o.drop / (float64(h) - o.horizon)
	if top := -o.horizon; top > 4 {
		o.far = o.height * o.drop / top
	} else {
		o.far = o.height * o.drop / 4
	}
	o.far = math.Min(o.far, o.back*5)
	return o
}

// ground turns a place into km east and north of the camera's aim.
func (o *optics) ground(lat, lon float64) (east, north float64) {
	d := lon - o.cam.Lon
	if d > 180 {
		d -= 360
	} else if d < -180 {
		d += 360
	}
	return d * kmPerDegree * o.cosLat, (lat - o.cam.Lat) * kmPerDegree
}

// place is ground's inverse.
func (o *optics) place(east, north float64) (lat, lon float64) {
	return o.cam.Lat + north/kmPerDegree, o.cam.Lon + east/(kmPerDegree*o.cosLat)
}

// view turns km east and north into km to the right of the camera's line
// of sight and km ahead of the camera.
func (o *optics) view(east, north float64) (right, ahead float64) {
	return east*o.cosH - north*o.sinH, east*o.sinH + north*o.cosH + o.back
}

// drawn is how far above the floor a height is drawn, km.
func (o *optics) drawn(metres float64) float64 { return (metres - o.base) * o.stretch }

/**
 * project - Puts a point on the canvas
 * @param right, ahead - Km right of the line of sight and ahead of the
 *                       camera (see view)
 * @param up - Km it is drawn above the floor (see drawn)
 * @returns x, y - Where it falls, in dots; it may be off the canvas
 * @returns ok - False for a point nearer the camera than half of near
 */
func (o *optics) project(right, ahead, up float64) (x, y float64, ok bool) {
	if ahead < o.near*0.5 {
		return 0, 0, false
	}
	return float64(o.w)/2 + right/ahead*o.focal, o.horizon + (o.height-up)/ahead*o.drop, true
}
