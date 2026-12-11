// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Lattice
//
// The diamond lattice: a grid of short diagonal strokes that sits on the
// glass, over the map and not on the ground. It does not move with the
// camera. At rest it is barely there, and only where nothing else is
// drawn; strokes of it light up blue-white and cool again.
//
// A stroke is lit only by a pulse: when the view arrives somewhere, or
// the camera is moved, turned or taken up or down, a ring of lit strokes
// runs outwards from the middle of the screen and is gone. Left alone,
// the lattice is still.
//
// The strokes run along the two diagonals and stop short of where they
// would cross, so the crossings stay dark: lit, a stroke reads as a bar
// of light between two dark studs.

package iso

import (
	"math"
	"time"
)

const (
	latticeReach  = 10   // dots from a crossing to the next, across and down
	latticeGap    = 2    // dots left dark at each end of a stroke
	pulseSpeed    = 70.0 // dots a second
	pulseWidth    = 9.0  // dots: how far from the ring its light reaches
	pulseLife     = 1.6  // seconds
	pulsesKept    = 6
	pulseQuietFor = 250 * time.Millisecond // the least time between two pulses
)

// pulse is a ring of light running outwards.
type pulse struct {
	x, y  float64 // dots
	since time.Time
}

// Lattice is the diamond grid.
type Lattice struct {
	pulses []pulse
}

// Pulse starts a ring at a point (dots). Pulses too close together in
// time are dropped: holding a key down is one event, not thirty.
func (l *Lattice) Pulse(x, y float64, now time.Time) {
	if n := len(l.pulses); n > 0 && now.Sub(l.pulses[n-1].since) < pulseQuietFor {
		return
	}
	l.pulses = append(l.pulses, pulse{x, y, now})
	if len(l.pulses) > pulsesKept {
		l.pulses = l.pulses[len(l.pulses)-pulsesKept:]
	}
}

// Busy reports whether a pulse is still running.
func (l *Lattice) Busy(now time.Time) bool {
	for _, p := range l.pulses {
		if now.Sub(p.since).Seconds() < pulseLife {
			return true
		}
	}
	return false
}

/**
 * Draw - Lays the lattice over the canvas
 * @param cv - The canvas
 * @param free - Per cell, whether nothing else was drawn there: only
 *               there is the lattice shown at rest
 * @param now - Wall-clock time, for the pulses running through it
 */
func (l *Lattice) Draw(cv *Canvas, free []bool, now time.Time) {
	w, h := cv.DotsW(), cv.DotsH()
	for j := -1; j*latticeReach < h; j++ {
		for i := -1; i*latticeReach <= w; i++ {
			if (i+j)%2 != 0 {
				continue // crossings sit on every other point
			}
			x, y := i*latticeReach, j*latticeReach
			l.stroke(cv, free, x, y, 1, now)
			l.stroke(cv, free, x, y, -1, now)
		}
	}
}

/**
 * stroke - Draws the stroke that runs down from a crossing
 *
 * A stroke a pulse is passing over is lit, warm or glowing by how near
 * the ring's edge its middle is and how young the pulse, and is drawn
 * over whatever is there. At rest it is drawn only in free cells.
 *
 * @param cv - The canvas
 * @param free - Per cell, whether the lattice may rest there
 * @param x, y - The crossing, in dots
 * @param dir - 1 for the stroke down to the right, -1 to the left
 * @param now - Wall-clock time
 */
func (l *Lattice) stroke(cv *Canvas, free []bool, x, y, dir int, now time.Time) {
	mx, my := float64(x+dir*latticeReach/2), float64(y+latticeReach/2)
	heat := 0.0

	// The pulses passing over it.
	for _, p := range l.pulses {
		age := now.Sub(p.since).Seconds()
		if age < 0 || age > pulseLife {
			continue
		}
		off := math.Abs(math.Hypot(mx-p.x, my-p.y) - age*pulseSpeed)
		heat = math.Max(heat, (1-off/pulseWidth)*(1-age/pulseLife))
	}

	tone := ToneGrid
	switch {
	case heat > 0.55:
		tone = ToneGlow
	case heat > 0.2:
		tone = ToneWarm
	}
	for k := latticeGap; k <= latticeReach-latticeGap; k++ {
		px, py := x+dir*k, y+k
		if px < 0 || py < 0 || px >= cv.DotsW() || py >= cv.DotsH() {
			continue
		}
		if tone == ToneGrid && !free[(py/4)*cv.W+px/2] {
			continue
		}
		cv.Dot(px, py, tone)
	}
}

// mixBits spreads a number's bits (splitmix64). The tracker's dice and
// the night's lights are made with it.
func mixBits(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}
