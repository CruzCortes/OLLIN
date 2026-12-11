// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Globe Renderer
//
// Draws the Earth as characters: the outlines of countries and states and
// a latitude/longitude grid, projected onto a sphere that turns and laid
// into a grid of runes, one per terminal cell. The far side is not drawn,
// and what is out of view is rejected before its outline is walked.
//
// The globe turns like a turntable: yaw about the poles first, then pitch
// about the screen's horizontal, so up and down always tilt toward a pole
// and never roll (see rotate3D). A cell is twice as tall as it is wide, so
// rows count for half a column everywhere a place becomes a cell.
//
// project.go and unproject.go are the same projection for other callers:
// a place to its cell, and a cell back to its place.

package globe

import (
	"math"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// Color is the globe's tone: outlines, grid and rim share it. The app
// derives the sky's palette from it and writes its loading line in it.
const Color = "#536378"

// The characters the globe is drawn in.
const (
	outlineGlyph = '▪' // a country's or a state's outline
	gridGlyph    = '·' // the latitude/longitude grid
	rimGlyph     = '•' // the edge of the disc
)

// limb is how far past the edge of the near side an outline is still
// drawn, as a view-space z (about 6 degrees), so outlines meet the rim.
const limb = -0.1

// Config is one view of the globe: its size on screen, how it is turned
// and what is drawn besides the outlines.
type Config struct {
	Radius      float64 // the disc's radius, in columns
	BaseRadius  float64 // Radius at zoom 1 for this size of screen
	RotationX   float64 // pitch, radians: the latitude at the centre
	RotationY   float64 // yaw, radians: the centre longitude is -90° less this
	CenterX     int     // the cell the centre of the disc is in
	CenterY     int
	Width       int // the screen, in cells
	Height      int
	ShowGrid    bool // draw the latitude/longitude grid
	ShowOutline bool // draw the edge of the disc
}

/**
 * NewConfig - The view the app opens on, sized to the screen
 * @param width - The screen's width in cells
 * @param height - The screen's height in cells
 * @returns Config - Zoom 1, grid and rim on, centred near 17°N 90°W
 * @example
 * cfg := globe.NewConfig(120, 40)
 */
func NewConfig(width, height int) Config {
	cfg := Config{
		RotationX:   0.3,
		RotationY:   0.0,
		Width:       width,
		Height:      height,
		ShowGrid:    true,
		ShowOutline: true,
	}
	cfg.Resize(width, height)
	return cfg
}

/**
 * Resize - Fits the globe to a new size of screen
 *
 * The rotation is kept; the zoom goes back to 1.
 *
 * @param width - The screen's width in cells
 * @param height - The screen's height in cells
 */
func (c *Config) Resize(width, height int) {
	c.Width = width
	c.Height = height
	c.CenterX = width / 2
	c.CenterY = height / 2

	radius := float64(height) * 0.7
	maxRadius := float64(width) / 2.8
	if radius > maxRadius {
		radius = maxRadius
	}
	if radius < 5 {
		radius = 5
	}
	c.BaseRadius = radius
	c.Radius = radius
}

/**
 * CenterCoord - The place at the centre of the view
 *
 * The renderer's rotation run backwards: the place whose projected point
 * lands at the centre of the screen, facing the viewer (view-space
 * (0, 0, 1)). It is exact, because it inverts the very rotation the
 * renderer applies.
 *
 * @param c - The view (its RotationX and RotationY)
 * @returns lat - Degrees north
 * @returns lon - Degrees east, in (-180, 180]
 * @example
 * lat, lon := globe.CenterCoord(cfg)
 */
func CenterCoord(c Config) (lat, lon float64) {
	sinX, cosX := math.Sincos(c.RotationX)
	sinY, cosY := math.Sincos(c.RotationY)

	// Inverse of the turntable rotation (yaw then pitch) applied to the
	// view-space front-centre point (0, 0, 1). With this model the centre
	// latitude is exactly RotationX and the longitude is exactly -90°-RotationY.
	x := -cosX * sinY
	y := sinX
	z := cosX * cosY

	latRad := math.Asin(clampUnit(y))
	internalLon := math.Atan2(z, x)

	lat = latRad * 180 / math.Pi
	// The renderer negates geographic longitude (lon := -coord[0]); undo it.
	lon = -internalLon * 180 / math.Pi

	for lon > 180 {
		lon -= 360
	}
	for lon <= -180 {
		lon += 360
	}
	return lat, lon
}

// clampUnit holds a value to [-1, 1], where Asin is defined.
func clampUnit(v float64) float64 {
	if v < -1 {
		return -1
	}
	if v > 1 {
		return 1
	}
	return v
}

/**
 * Grid - Draws the globe as a grid of runes, with no colour
 *
 * Colour is the caller's: the painter (internal/ui/scene) decides each
 * cell's from what the cell shows.
 *
 * @param config - The view
 * @param layers - The features to outline (countries, states), in order
 * @returns [][]rune - config.Height rows of config.Width runes; a space
 *                     where nothing is drawn
 */
func Grid(config Config, layers ...[]geo.Feature) [][]rune {
	grid := make([][]rune, config.Height)
	for i := range grid {
		grid[i] = make([]rune, config.Width)
		for j := range grid[i] {
			grid[i][j] = ' '
		}
	}

	zoom := zoomLevel(config)
	fr := newFrame(config)
	for _, layer := range layers {
		for i := range layer {
			// By pointer: a Feature is large, and this loop runs every frame.
			if f := &layer[i]; zoom >= f.MinZoom && fr.visible(f) {
				fr.drawFeature(grid, f)
			}
		}
	}

	if config.ShowGrid {
		drawLatitudeLines(grid, config)
		drawLongitudeLines(grid, config)
	}

	if config.ShowOutline {
		drawOuterCircle(grid, config)
	}

	return grid
}

// zoomLevel is how far the view is zoomed in: 1 fits the globe to the
// screen.
func zoomLevel(c Config) float64 {
	if c.BaseRadius <= 0 {
		return 1
	}
	return c.Radius / c.BaseRadius
}

// frame holds everything about one frame that is the same for every
// feature and every vertex, computed once: the rotation's sines and cosines
// (rotate3D recomputes them on each call — four trig calls per vertex), and
// the part of the Earth that is actually on screen.
type frame struct {
	cfg        Config
	sinX, cosX float64
	sinY, cosY float64

	viewCenter [3]float64 // centre of view as a geographic unit vector
	viewRadius float64    // angular radius of what is on screen, radians
}

// newFrame works out what one frame needs before anything is drawn.
func newFrame(c Config) frame {
	fr := frame{cfg: c}
	fr.sinX, fr.cosX = math.Sincos(c.RotationX)
	fr.sinY, fr.cosY = math.Sincos(c.RotationY)

	lat, lon := CenterCoord(c)
	fr.viewCenter = geo.UnitVector(lat, lon)
	// Outlines are drawn a little past the near side (see limb); cull with
	// the same reach.
	fr.viewRadius = VisibleCap(c) + 0.11
	return fr
}

// rotate is rotate3D with the frame's precomputed sines and cosines.
func (fr *frame) rotate(x, y, z float64) (float64, float64, float64) {
	x1 := x*fr.cosY + z*fr.sinY
	z1 := -x*fr.sinY + z*fr.cosY
	return x1, y*fr.cosX - z1*fr.sinX, y*fr.sinX + z1*fr.cosX
}

/**
 * visible - Reports whether any part of a feature can be on screen
 *
 * Indexed features (everything loaded through geo.LoadFeatures) carry a
 * bounding cap, so this is one dot product: the feature can only be seen
 * if its cap overlaps the cap of the Earth that is on screen. Zoomed out
 * that is the near hemisphere; zoomed in it is a few degrees, and almost
 * every feature on the planet is rejected here without touching its
 * vertices.
 *
 * @param f - The feature
 * @returns bool - False when the feature is certainly out of view
 */
func (fr *frame) visible(f *geo.Feature) bool {
	if f.Unit == nil {
		return featureVisible(fr.cfg, *f)
	}
	reach := fr.viewRadius + f.CapRadius
	if reach >= math.Pi {
		return true
	}
	c := f.CapCenter
	return c[0]*fr.viewCenter[0]+c[1]*fr.viewCenter[1]+c[2]*fr.viewCenter[2] >= math.Cos(reach)
}

// featureVisible is visible for a feature built by hand, with no render
// index: it keeps the feature if a corner of its bounding box or its
// centroid is on the near side, or within limb of it.
func featureVisible(config Config, f geo.Feature) bool {
	pts := [][2]float64{
		{f.BBox[0], f.BBox[1]}, {f.BBox[2], f.BBox[1]},
		{f.BBox[2], f.BBox[3]}, {f.BBox[0], f.BBox[3]},
		{f.Centroid[0], f.Centroid[1]},
	}
	for _, p := range pts {
		lon := -p[0] * math.Pi / 180
		lat := p[1] * math.Pi / 180
		x, y, z := sphericalToCartesian(lat, lon)
		_, _, z = rotate3D(x, y, z, config.RotationX, config.RotationY)
		if z > limb {
			return true
		}
	}
	return false
}

/**
 * rotate3D - Rotates a 3D point for a turntable globe (yaw, then pitch)
 *
 * Order matters. Yaw (about the polar Y axis) comes FIRST, so left and
 * right always turn the globe about its poles. Pitch (about the X axis)
 * comes LAST, so it stays level with the screen: up and down always tilt
 * toward a pole and never roll, however far the globe has been turned.
 * The other order makes pitch roll the globe at any yaw but zero.
 *
 * @param x, y, z - A point on the unit sphere
 * @param rotX - Pitch, radians
 * @param rotY - Yaw, radians
 * @returns x, y, z - The point as the viewer sees it; +z faces the viewer
 */
func rotate3D(x, y, z, rotX, rotY float64) (float64, float64, float64) {
	cosY := math.Cos(rotY)
	sinY := math.Sin(rotY)
	x1 := x*cosY + z*sinY
	z1 := -x*sinY + z*cosY

	cosX := math.Cos(rotX)
	sinX := math.Sin(rotX)
	y2 := y*cosX - z1*sinX
	z2 := y*sinX + z1*cosX

	return x1, y2, z2
}

// sphericalToCartesian is a latitude and longitude, in radians, as a
// point on the unit sphere.
func sphericalToCartesian(lat, lon float64) (float64, float64, float64) {
	x := math.Cos(lat) * math.Cos(lon)
	y := math.Sin(lat)
	z := math.Cos(lat) * math.Sin(lon)
	return x, y, z
}

// drawLatitudeLines dots the parallels, 15 degrees apart, on the near
// side.
func drawLatitudeLines(grid [][]rune, config Config) {
	numLatLines := 12

	for i := 1; i < numLatLines; i++ {
		lat := math.Pi * (float64(i)/float64(numLatLines) - 0.5)

		numPoints := 120
		for j := 0; j < numPoints; j++ {
			lon := 2 * math.Pi * float64(j) / float64(numPoints)

			x, y, z := sphericalToCartesian(lat, lon)
			x, y, z = rotate3D(x, y, z, config.RotationX, config.RotationY)

			if z > 0 {
				screenX := int(x*config.Radius) + config.CenterX
				screenY := int(-y*config.Radius*0.5) + config.CenterY
				if inBounds(config, screenX, screenY) {
					grid[screenY][screenX] = gridGlyph
				}
			}
		}
	}
}

// drawLongitudeLines dots the meridians, 22.5 degrees apart, on the near
// side.
func drawLongitudeLines(grid [][]rune, config Config) {
	numLonLines := 16

	for i := 0; i < numLonLines; i++ {
		lon := 2 * math.Pi * float64(i) / float64(numLonLines)

		numPoints := 80
		for j := 0; j < numPoints; j++ {
			lat := math.Pi * (float64(j)/float64(numPoints) - 0.5)

			x, y, z := sphericalToCartesian(lat, lon)
			x, y, z = rotate3D(x, y, z, config.RotationX, config.RotationY)

			if z > 0 {
				screenX := int(x*config.Radius) + config.CenterX
				screenY := int(-y*config.Radius*0.5) + config.CenterY
				if inBounds(config, screenX, screenY) {
					grid[screenY][screenX] = gridGlyph
				}
			}
		}
	}
}

// drawOuterCircle draws the edge of the disc: an ellipse in cells, since
// a cell is twice as tall as it is wide.
func drawOuterCircle(grid [][]rune, config Config) {
	numPoints := 360
	for i := 0; i < numPoints; i++ {
		angle := 2 * math.Pi * float64(i) / float64(numPoints)
		x := int(config.Radius * math.Cos(angle))
		y := int(config.Radius * 0.5 * math.Sin(angle))

		screenX := x + config.CenterX
		screenY := y + config.CenterY
		if inBounds(config, screenX, screenY) {
			grid[screenY][screenX] = rimGlyph
		}
	}
}

/**
 * drawFeature - Draws one feature's outline on the visible hemisphere
 *
 * Indexed features are drawn from their precomputed unit vectors; features
 * built by hand fall back to converting each coordinate on the spot. Both
 * feed the same pen, so they draw identically.
 *
 * @param grid - The grid to draw into
 * @param f - The feature
 */
func (fr *frame) drawFeature(grid [][]rune, f *geo.Feature) {
	if f.Unit != nil {
		for _, ring := range f.Unit {
			p := pen{fr: fr, grid: grid}
			for _, v := range ring {
				// The renderer mirrors longitude (lon := -coord[0] below),
				// which is a flip of z.
				p.to(v[0], v[1], -v[2])
			}
		}
		return
	}

	for _, poly := range f.Geometry {
		if len(poly) == 0 {
			continue
		}
		p := pen{fr: fr, grid: grid}
		for _, coord := range poly[0] {
			if len(coord) < 2 {
				continue
			}
			lon := -coord[0] * math.Pi / 180
			lat := coord[1] * math.Pi / 180
			p.to(sphericalToCartesian(lat, lon))
		}
	}
}

// pen draws one ring: it remembers the previous vertex and joins each new
// one to it when both are nearer than limb and the new one is on screen.
type pen struct {
	fr           *frame
	grid         [][]rune
	prevX, prevY int
	down         bool // a previous vertex exists to join to
}

// to moves the pen to the next vertex, given as a point on the unit sphere.
func (p *pen) to(x, y, z float64) {
	cfg := &p.fr.cfg
	x, y, z = p.fr.rotate(x, y, z)

	screenX := int(x*cfg.Radius) + cfg.CenterX
	screenY := int(-y*cfg.Radius*0.5) + cfg.CenterY

	if z <= limb { // past the limb: lift the pen
		p.down = false
		return
	}
	if p.down && inBounds(*cfg, screenX, screenY) {
		drawLine(p.grid, p.prevX, p.prevY, screenX, screenY, outlineGlyph)
	}
	p.prevX, p.prevY = screenX, screenY
	p.down = true
}

/**
 * drawLine - Draws a line between two cells (Bresenham)
 * @param grid - The grid to draw into; cells outside it are skipped
 * @param x0, y0 - One end
 * @param x1, y1 - The other end
 * @param char - The rune to draw with
 */
func drawLine(grid [][]rune, x0, y0, x1, y1 int, char rune) {
	dx := abs(x1 - x0)
	dy := abs(y1 - y0)
	sx := -1
	if x0 < x1 {
		sx = 1
	}
	sy := -1
	if y0 < y1 {
		sy = 1
	}
	err := dx - dy

	for {
		if y0 >= 0 && y0 < len(grid) && x0 >= 0 && x0 < len(grid[0]) {
			grid[y0][x0] = char
		}
		if x0 == x1 && y0 == y1 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// inBounds reports whether a cell is on the screen.
func inBounds(config Config, x, y int) bool {
	return x >= 0 && x < config.Width && y >= 0 && y < config.Height
}

// abs is a whole number without its sign.
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
