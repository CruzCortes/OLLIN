// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Logo: The Mark
//
// The mark is drawn by arithmetic, not read from a file: one solid ring,
// a line across its middle like an equator, and three dashed circles
// nested toward the right rim like meridians on a turning globe. Each
// dashed circle spins around its own centre, so the mark is always
// moving.
//
// The shape is a distance: for any point, how far it is from the nearest
// stroke (negative inside one). Points are measured in "logo units", in
// which the ring's radius is 1. To draw it, every braille dot of the
// area is asked whether it is inside a stroke; a cell is two dots wide
// and four tall.
//
//   shapeAt    the mark at a moment in time; leaving then changes it
//              (takes the equator away, moves the circles)
//   restDots   a shape at the title screen's size, MarkRows rows tall
//   dots.draw  packs dots into braille characters on the frame; a cell
//              with no dot is left alone, so the globe shows through
//
// Leaving the title screen (leave.go) changes the shape, and for its
// heartbeat asks it a little larger (scaledDots).

package splash

import (
	"math"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

const (
	// MarkRows is how tall the mark is on the title screen, in rows.
	MarkRows = 28

	// markCols is how wide it is: twice as many columns as rows, since a
	// cell is twice as tall as it is wide.
	markCols = MarkRows * rowAspect

	ringHalfWidth = 0.055 // half the ring's stroke
	lineHalfWidth = 0.055 // half the equator's
	dashHalfWidth = 0.048 // half a dashed circle's

	dashPeriod = 0.36 // along the circle, from one dash to the next
	dashBody   = 0.17 // the straight part of a dash; round ends add the rest

	// rimGap is the clear space between the dashes and the ring. A dash
	// that reaches it shrinks and goes, "over the horizon", instead of
	// being cut off.
	rimGap = 0.06

	// loopSeconds is how long the spin takes to come back to where it
	// began. Every circle moves a whole number of dashes in that time.
	loopSeconds = 4.0

	// extent is how far the mark reaches from its centre.
	extent = 1 + ringHalfWidth

	// restUnit is how many logo units a column covers on the title screen.
	restUnit = 2 * extent / markCols

	// blank is the braille character with no dots.
	blank = '⠀'
)

// dashed is one dashed circle: its centre on the equator, its radius, and
// its spin in dashes a second (the sign is the direction).
type dashed struct {
	cx, r, dashesPerSec float64
}

// circles are the three dashed circles, largest first.
var circles = [3]dashed{
	{cx: 0.221, r: 0.773, dashesPerSec: 0.5},
	{cx: 0.464, r: 0.533, dashesPerSec: -0.75},
	{cx: 0.715, r: 0.351, dashesPerSec: 1.0},
}

// count is how many dashes a circle has: a whole number, so it closes.
func (c dashed) count() float64 {
	return math.Max(3, math.Round(2*math.Pi*c.r/dashPeriod))
}

// radiusAt is how far from the ring's centre the circle is at angle phi.
func (c dashed) radiusAt(phi float64) float64 {
	return math.Sqrt(c.cx*c.cx + c.r*c.r + 2*c.cx*c.r*math.Cos(phi))
}

// maxRadius is the largest radiusAt between angles a and b.
func (c dashed) maxRadius(a, b float64) float64 {
	m := math.Max(c.radiusAt(a), c.radiusAt(b))
	if math.Floor(a/(2*math.Pi)) != math.Floor(b/(2*math.Pi)) || math.Mod(a, 2*math.Pi) == 0 {
		m = math.Max(m, c.cx+c.r)
	}
	return m
}

// shape is the mark at one moment and one size.
type shape struct {
	phases  [3]float64 // how far each circle has turned
	centres [3]float64 // where on the equator each circle's centre is
	line    float64    // how much of the equator is there: 1 all, 0 none
	minHalf float64    // no stroke is thinner than twice this
	noRing  bool       // the ring has left (see leave.go)
	gone    [3]bool    // and so has this circle
}

// shapeAt is the mark at a time, where a column covers unit logo units.
// Strokes are never thinner than one dot.
func shapeAt(seconds, unit float64) shape {
	s := shape{minHalf: 0.5 * unit / 2, line: 1}
	t := math.Mod(seconds, loopSeconds)
	if t < 0 {
		t += loopSeconds
	}
	for i, c := range circles {
		s.phases[i] = c.dashesPerSec * t * 2 * math.Pi / c.count()
		s.centres[i] = c.cx
	}
	return s
}

// half is half the width of a stroke whose drawn half-width is h, at
// this size: never thinner than minHalf.
func (s shape) half(h float64) float64 { return math.Max(h, s.minHalf) }

// clipR is the radius the dashes stay inside.
func (s shape) clipR() float64 { return 1 - s.half(ringHalfWidth) - rimGap }

// dist is how far (x, y) is from the mark: negative inside a stroke.
func (s shape) dist(x, y float64) float64 {
	rho := math.Hypot(x, y)
	d := math.Inf(1)
	if !s.noRing {
		d = math.Abs(rho-1) - s.half(ringHalfWidth)
	}
	if s.line > 0 { // the equator draws back to the centre from both ends
		d = math.Min(d, math.Max(math.Abs(y)-s.half(lineHalfWidth), math.Abs(x)-s.line))
	}
	if clip := rho - s.clipR(); clip < 0 {
		for i, c := range circles {
			if s.gone[i] {
				continue
			}
			c.cx = s.centres[i]
			d = math.Min(d, s.dash(x, y, c, s.phases[i]))
		}
	}
	return d
}

// dash is the distance to one dashed circle, turned by phase. A dash
// that would cross clipR is scaled down about its own middle until it
// fits, and is gone once that leaves it about a third of its size.
func (s shape) dash(x, y float64, c dashed, phase float64) float64 {
	lx, ly := x-c.cx, y
	rho := math.Hypot(lx, ly)
	// Far from the circle's line: no dash can reach, skip the angles.
	if off := math.Abs(rho-c.r) - s.half(dashHalfWidth); off > 0 {
		return off
	}

	period := 2 * math.Pi / c.count()
	theta := math.Atan2(ly, lx) - phase
	mid := math.Floor(theta/period+0.5)*period + phase // the nearest dash's middle
	off := math.Remainder(theta+phase-mid, 2*math.Pi)

	halfBody := (dashBody / 2) / c.r
	hw := dashHalfWidth
	limit := s.clipR()
	midR := c.radiusAt(mid)
	reach := c.maxRadius(mid-halfBody, mid+halfBody) + hw - midR
	scale := 1.0
	if midR+reach > limit {
		scale = (limit - midR) / reach
		if scale <= 0.35 {
			return math.Inf(1)
		}
	}
	halfBody *= scale
	hw = math.Max(hw*scale, s.minHalf)

	if math.Abs(off) <= halfBody {
		return math.Abs(rho-c.r) - hw
	}
	end := mid + math.Copysign(halfBody, off)
	return math.Hypot(lx-c.r*math.Cos(end), ly-c.r*math.Sin(end)) - hw
}

// dots is a grid of braille dots, two to a column and four to a row.
type dots struct {
	w, h int
	on   []bool
}

// sample fills a grid of cols x rows cells by asking every dot.
func sample(cols, rows int, inside func(i, j int) bool) dots {
	d := dots{w: cols * 2, h: rows * 4}
	d.on = make([]bool, d.w*d.h)
	for j := 0; j < d.h; j++ {
		for i := 0; i < d.w; i++ {
			d.on[j*d.w+i] = inside(i, j)
		}
	}
	return d
}

// despeckle drops dots with at most one lit neighbour: the slivers left
// at the tips of strokes. A real stroke is at least two dots thick.
func (d dots) despeckle() dots {
	out := make([]bool, len(d.on))
	for y := 0; y < d.h; y++ {
		for x := 0; x < d.w; x++ {
			if !d.on[y*d.w+x] {
				continue
			}
			n := 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					xx, yy := x+dx, y+dy
					if (dx != 0 || dy != 0) && xx >= 0 && yy >= 0 && xx < d.w && yy < d.h && d.on[yy*d.w+xx] {
						n++
					}
				}
			}
			out[y*d.w+x] = n >= 2
		}
	}
	return dots{w: d.w, h: d.h, on: out}
}

// brailleBits are the dot bits for (row, column) inside a cell.
var brailleBits = [4][2]rune{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// draw packs the dots into braille characters with the grid's top-left
// cell at (x0, y0). Cells without a dot are not touched.
func (d dots) draw(f *screen.Frame, x0, y0 int, st screen.Style) {
	for row := 0; row < d.h/4; row++ {
		for col := 0; col < d.w/2; col++ {
			bits := rune(0)
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 2; dx++ {
					if d.on[(row*4+dy)*d.w+col*2+dx] {
						bits |= brailleBits[dy][dx]
					}
				}
			}
			if bits != 0 && x0+col >= 0 && y0+row >= 0 && x0+col < f.W && y0+row < f.H {
				f.Set(x0+col, y0+row, blank+bits, st)
			}
		}
	}
}

// dotsAt is the mark as it stands on the title screen, this many seconds
// into its spin.
func dotsAt(seconds float64) dots { return restDots(shapeAt(seconds, restUnit)) }

// restDots is a shape drawn at the title screen's size.
func restDots(s shape) dots {
	return sample(markCols, MarkRows, func(i, j int) bool {
		x := ((float64(i)+0.5)/2 - markCols/2) * restUnit
		y := ((float64(j)+0.5)/4 - MarkRows/2) * restUnit * rowAspect
		return s.dist(x, y) <= 0
	}).despeckle()
}

// scaledDots is a shape drawn scale times the title screen's size, in a
// grid of cols x rows cells with the mark's centre in its middle. The
// shape must have been made for the unit restUnit/scale.
func scaledDots(s shape, scale float64) (d dots, cols, rows int) {
	rows = 2*int(math.Ceil(MarkRows*scale/2)) + 2
	cols = rows * rowAspect
	unit := restUnit / scale
	d = sample(cols, rows, func(i, j int) bool {
		x := ((float64(i)+0.5)/2 - float64(cols)/2) * unit
		y := ((float64(j)+0.5)/4 - float64(rows)/2) * unit * rowAspect
		return s.dist(x, y) <= 0
	}).despeckle()
	return d, cols, rows
}
