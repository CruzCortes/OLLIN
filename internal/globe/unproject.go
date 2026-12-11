// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Unprojection
//
// The renderer's projection run backwards: from a screen cell to the place
// on Earth that cell shows. Drawing outlines (globe.go) goes from place to
// cell; a layer that shades AREAS (the day/night cycle) needs the place
// for every cell of the disc.
//
// It inverts exactly what the renderer does, the same turntable rotation
// and the same 2:1 cell, so a shaded cell and an outline drawn through it
// always agree about where they are.

package globe

import "math"

// Unprojector maps screen cells back to geographic coordinates for one
// frame. Build one per frame; it caches the rotation's sines and cosines.
type Unprojector struct {
	cx, cy     int
	radius     float64
	limb       float64 // squared reach, slightly past the rim (see NewUnprojector)
	sinX, cosX float64
	sinY, cosY float64
}

/**
 * NewUnprojector - Prepares cell-to-place lookups for one frame
 * @param c - The view being drawn
 * @returns Unprojector - The lookup, good for this view only
 * @example
 * un := globe.NewUnprojector(cfg)
 * lat, lon, ok := un.At(x, y)
 */
func NewUnprojector(c Config) Unprojector {
	u := Unprojector{cx: c.CenterX, cy: c.CenterY, radius: c.Radius}
	u.sinX, u.cosX = math.Sincos(c.RotationX)
	u.sinY, u.cosY = math.Sincos(c.RotationY)
	// The rim is drawn AT the radius and lands up to a cell outside it once
	// truncated to the grid; reach that far so the rim is shaded too.
	reach := 1 + 2/c.Radius
	u.limb = reach * reach
	return u
}

/**
 * At - The place shown by a screen cell
 * @param sx - The cell's column
 * @param sy - The cell's row
 * @returns lat - Degrees north
 * @returns lon - Degrees east, in [-180, 180]
 * @returns edge - True when the cell is on the rim rather than the face
 * @returns ok - False when the cell is off the globe
 */
func (u Unprojector) At(sx, sy int) (lat, lon float64, edge, ok bool) {
	// View-space point for the cell. The disc is half as many rows tall as
	// it is columns wide (the 2:1 cell), and screen y grows downward.
	vx := cellCentre(sx-u.cx) / u.radius
	vy := -cellCentre(sy-u.cy) / (u.radius * 0.5)

	r2 := vx*vx + vy*vy
	if r2 > u.limb {
		return 0, 0, false, false
	}
	vz := 0.0
	if r2 >= 1 {
		// On the rim: pull back onto the edge of the sphere.
		r := math.Sqrt(r2)
		vx, vy = vx/r, vy/r
		edge = true
	} else {
		vz = math.Sqrt(1 - r2)
	}

	// Undo pitch, then undo yaw (rotate3D applies yaw then pitch).
	y := vy*u.cosX + vz*u.sinX
	z1 := -vy*u.sinX + vz*u.cosX
	x := vx*u.cosY - z1*u.sinY
	z := vx*u.sinY + z1*u.cosY

	lat = math.Asin(clampUnit(y)) * 180 / math.Pi
	// The renderer negates geographic longitude (lon := -coord[0]); undo it.
	lon = -math.Atan2(z, x) * 180 / math.Pi
	return lat, lon, edge, true
}

// cellCentre is the middle of the span of projected values that the
// renderer truncates into cell offset k. int() truncates toward zero, so
// offset 0 collects (-1, 1) and every other offset collects one unit on
// its own side of zero.
func cellCentre(k int) float64 {
	switch {
	case k > 0:
		return float64(k) + 0.5
	case k < 0:
		return float64(k) - 0.5
	default:
		return 0
	}
}

/**
 * DegreesPerCell - How much ground one screen column spans at the centre
 * @param c - The view
 * @returns float64 - Degrees of arc per column (a row spans twice this)
 */
func DegreesPerCell(c Config) float64 {
	return 180 / math.Pi / c.Radius
}

/**
 * VisibleCap - Angular radius of the part of the Earth that is on screen
 *
 * Zoomed out, the whole near hemisphere is visible (90°). Zoomed in, the
 * screen crops the disc and only a smaller cap around the centre shows.
 *
 * @param c - The view
 * @returns float64 - Radius of the visible cap in radians, at most Pi/2
 */
func VisibleCap(c Config) float64 {
	halfW := float64(c.Width) / 2 / c.Radius
	halfH := float64(c.Height) / 2 / (c.Radius * 0.5)
	reach := math.Hypot(halfW, halfH)
	if reach >= 1 {
		return math.Pi / 2
	}
	return math.Asin(reach)
}
