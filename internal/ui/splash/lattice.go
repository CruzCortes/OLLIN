// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Lattice
//
// The focus view's diamond lattice (internal/ui/iso/lattice.go), on the
// title screen: a grid of short diagonal strokes that stop short of
// where they would cross. At rest it is barely there. It is drawn only
// where the screen is empty, and not over the globe or its dial.
//
// What lights it:
//
//   the scan   a ring that sets off from the middle of the screen and
//              runs out to its corners, again and again. The ring is
//              not drawn and lights nothing by itself: it only decides
//              when things fire
//   pings      a few diamonds, different ones each pass, that light up
//              as the ring reaches them and cool again. These are all
//              that is seen of the scan
//   the waves  when the screen is left, the rings running out light the
//              strokes they pass (waves.go)

package splash

import "math"

const (
	latticeReach = 10 // dots from a crossing to the next, across and down
	latticeGap   = 2  // dots left dark at each end of a stroke

	// scanEvery is how often the scan sets off, scanTravel how long it
	// takes to reach the corners of the screen; between the two it is at
	// rest. Seconds.
	scanEvery  = 6.0
	scanTravel = 4.5

	pingShare = 0.06 // of the diamonds, each pass
	pingFor   = 2.4  // seconds a ping stays lit
)

// scan is where the scan's ring is, some seconds after the app started.
type scan struct {
	cx, cy float64 // its centre, the middle of the screen, in dots
	r      float64 // how far out it is, in dots; past reach once it has run out
	reach  float64 // from the centre to a corner of the screen
	speed  float64 // dots a second
	pass   int     // which pass this is, counted from 0
}

// scanAt is the scan's ring this many seconds after the app started, on
// a screen of width x height cells.
func scanAt(seconds float64, width, height int) scan {
	sc := scan{cx: float64(width), cy: float64(height) * 2, pass: int(seconds / scanEvery)}
	sc.reach = math.Hypot(sc.cx, sc.cy)
	sc.speed = sc.reach / scanTravel
	sc.r = math.Mod(seconds, scanEvery) * sc.speed
	return sc
}

// share is how far out to the corners the ring is, 0 to 1.
func (sc scan) share() float64 {
	if sc.reach <= 0 {
		return 1
	}
	return min(sc.r/sc.reach, 1)
}

// heat is how lit the diamond centred on grid point (i, j) is: 0 unless
// it is one of this pass's and the ring has lately reached it.
func (sc scan) heat(i, j int) float64 {
	if lot(i+sc.pass*7919, j) >= pingShare {
		return 0
	}
	away := math.Hypot(float64(i*latticeReach)-sc.cx, float64(j*latticeReach)-sc.cy)
	if age := (sc.r - away) / sc.speed; age >= 0 && age < pingFor {
		return 1 - 0.8*age/pingFor
	}
	return 0
}

// drawLattice lays the lattice, at rest, on a sheet. shown says whether
// the cell holding a dot may carry the lattice at all.
func drawLattice(s *sheet, shown func(cx, cy int) bool) {
	strokes(s, func(x, y, dir int) {
		for k := latticeGap; k <= latticeReach-latticeGap; k++ {
			if px, py := x+dir*k, y+k; px >= 0 && py >= 0 && px < s.w*2 && py < s.h*4 && shown(px/2, py/4) {
				s.dot(px, py, toneGrid)
			}
		}
	})
}

// lightLattice lights the strokes of a lattice already laid on a sheet.
// heat is how lit a stroke is, given its middle in dots, the crossing
// (i, j) it runs down from and its direction. No dot is added: where
// the lattice is not, nothing is lit.
func lightLattice(s *sheet, heat func(mx, my float64, i, j, dir int) float64) {
	strokes(s, func(x, y, dir int) {
		t := toneGrid
		switch v := heat(float64(x+dir*latticeReach/2), float64(y+latticeReach/2), x/latticeReach, y/latticeReach, dir); {
		case v > 0.55:
			t = toneGlow
		case v > 0.2:
			t = toneWarm
		default:
			return
		}
		for k := latticeGap; k <= latticeReach-latticeGap; k++ {
			if px, py := x+dir*k, y+k; s.has(px, py) {
				s.dot(px, py, t)
			}
		}
	})
}

// strokes visits every stroke of the lattice on a sheet: the crossing
// it runs down from, in dots, and whether to the right (1) or the left
// (-1).
func strokes(s *sheet, visit func(x, y, dir int)) {
	w, h := s.w*2, s.h*4
	for j := -1; j*latticeReach < h; j++ {
		for i := -1; i*latticeReach <= w; i++ {
			if (i+j)%2 != 0 {
				continue // crossings sit on every other point
			}
			visit(i*latticeReach, j*latticeReach, 1)
			visit(i*latticeReach, j*latticeReach, -1)
		}
	}
}

// lot is a fixed draw between 0 and 1 for a pair of numbers.
func lot(i, j int) float64 {
	h := uint32(i)*0x9E3779B1 ^ uint32(j)*0x85EBCA77
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	return float64(h>>8) / (1 << 24)
}
