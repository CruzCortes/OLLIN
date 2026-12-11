// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Projection
//
// A place to its screen cell, for things that are drawn AT a place rather
// than as a border: an earthquake's rings, a missile's trail, an aircraft.
// It is the projection the renderer uses for borders (and the inverse of
// Unprojector), so whatever is drawn with it lands exactly where the map
// says it should.

package globe

import "math"

// Projector maps places to screen cells for one frame. Build one per
// frame; it caches the rotation's sines and cosines.
type Projector struct {
	cx, cy     int
	w, h       int
	radius     float64
	sinX, cosX float64
	sinY, cosY float64
}

/**
 * NewProjector - Prepares place-to-cell lookups for one frame
 * @param c - The view being drawn
 * @returns Projector - The lookup, good for this view only
 */
func NewProjector(c Config) Projector {
	p := Projector{cx: c.CenterX, cy: c.CenterY, w: c.Width, h: c.Height, radius: c.Radius}
	p.sinX, p.cosX = math.Sincos(c.RotationX)
	p.sinY, p.cosY = math.Sincos(c.RotationY)
	return p
}

/**
 * Vec - The screen cell showing a place given as a vector
 * @param v - geo.UnitVector(lat, lon) for a place on the ground; the same
 *            made longer for a point above it (1.2 = a fifth of an Earth
 *            radius up), which is how something flying is drawn
 * @returns x, y - Screen cell (column, row)
 * @returns ok - False when the point is hidden behind the Earth or off
 *               screen
 */
func (p Projector) Vec(v [3]float64) (x, y int, ok bool) {
	// The renderer mirrors longitude, which is a flip of z; then yaw, then
	// pitch (see rotate3D).
	vx, vy, vz := v[0], v[1], -v[2]
	x1 := vx*p.cosY + vz*p.sinY
	z1 := -vx*p.sinY + vz*p.cosY
	y2 := vy*p.cosX - z1*p.sinX
	z2 := vy*p.sinX + z1*p.cosX
	// Behind the Earth's disc: on the far half and inside its outline. A
	// point high enough to clear the outline shows past the rim.
	if z2 <= 0 && x1*x1+y2*y2 < 1 {
		return 0, 0, false
	}
	x = int(x1*p.radius) + p.cx
	y = int(-y2*p.radius*0.5) + p.cy
	return x, y, x >= 0 && y >= 0 && x < p.w && y < p.h
}

/**
 * Point - The screen cell a place on the ground falls in, on screen or off
 *
 * For drawing lines: a line with one end off screen still has to be drawn
 * as far as the edge, so the cell is returned even when it is outside the
 * screen.
 *
 * @param v - geo.UnitVector(lat, lon)
 * @returns x, y - Screen cell (column, row); may lie outside the screen
 * @returns front - False when the place is on the far side of the Earth
 */
func (p Projector) Point(v [3]float64) (x, y int, front bool) {
	vx, vy, vz := v[0], v[1], -v[2]
	x1 := vx*p.cosY + vz*p.sinY
	z1 := -vx*p.sinY + vz*p.cosY
	y2 := vy*p.cosX - z1*p.sinX
	z2 := vy*p.sinX + z1*p.cosX
	return int(x1*p.radius) + p.cx, int(-y2*p.radius*0.5) + p.cy, z2 > 0
}
