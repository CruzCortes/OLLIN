// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Instruments
//
// What is laid round the turning globe on the title screen so that it
// reads as an instrument watching the Earth, not a picture of it:
//
//   the lattice   a diamond grid in the empty corners, where a few
//                 diamonds light up as an unseen ring runs out from
//                 the middle of the screen (lattice.go)
//   the dial      a ring of ticks round the globe, with a pointer for
//                 the meridian facing the viewer and a mark for where
//                 the sun stands (dial.go)
//   the locks     corner brackets on a few of the countries in view,
//                 each followed until it turns out of sight (locks.go)
//   the readouts  four small tables in the corners (readout.go)
//
// Everything written is true: it is worked out by the caller from the
// globe as it is drawn, and handed over as Facts. The instruments go
// under the logo, and no lock is taken where the logo stands. The
// lattice and the dial's ticks are drawn only where the screen is empty;
// the dial's numbers, the locks and the tables are written over whatever
// is there.
//
// When the title screen is left, the words, the dial and the locks fade
// with the wordmark. The lattice stays, lit by the waves running out,
// and is taken off by the first of them (waves.go).

package splash

import (
	"math"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

// Facts is what is known about the globe at one moment.
type Facts struct {
	Now time.Time // the moment, for the clock

	Lat, Lon float64 // the place facing the viewer, degrees
	Over     string  // its name
	Tilt     float64 // how far the view is tipped from the equator, degrees
	Spin     float64 // how fast the globe turns, degrees a second
	Zoom     float64 // 1 = the whole globe

	SunLat, SunLon float64 // where the sun is overhead, degrees
	SunBearing     float64 // which way that is from the middle of the globe, radians clockwise from up
	SunInView      bool    // false when it is on the far side
	Daylight       bool    // whether it is day at the place facing the viewer

	GlobeX, GlobeY int     // the cell at the middle of the globe
	GlobeR         float64 // its radius, in columns

	Found []Blob // the countries in view that could be locked on
}

// Blob is a country as it shows on the screen: its name, where it is on
// the Earth, and the cells its outline covers (x1, y1 are the last
// cells, not one past them).
type Blob struct {
	Name           string
	Lat, Lon       float64
	X0, Y0, X1, Y1 int
}

// dialReach is how far past the globe's edge the dial reaches, and so
// where the lattice may begin. Columns.
const dialReach = 9.0

// HUD is the title screen's instruments. It remembers what it is locked
// on from one frame to the next.
type HUD struct {
	logo   *Logo
	facts  Facts
	locks  []lock
	lastAt time.Duration // when the last Track was
	named  int           // how many locks have been numbered

	// Kept from frame to frame so that they need not be made again: the
	// lattice at rest and what it was worked out for, and the sheets
	// the lattice and the dial are drawn on.
	still       *sheet
	stillFor    layout
	grid, ticks *sheet
}

// HUD makes the instruments for this logo's title screen.
func (l *Logo) HUD() *HUD { return &HUD{logo: l} }

/**
 * Element - The instruments, to draw under the logo
 *
 * @param width, height - The screen, in cells
 * @param elapsed - Time since the app started; it drives the scan
 * @param reserve - Rows at the bottom of the screen to keep clear
 * @returns overlay.Element - Draws the lattice, dial, locks and readouts
 *                            for the facts last given to Track
 */
func (h *HUD) Element(width, height int, elapsed time.Duration, reserve int) overlay.Element {
	return hud{HUD: h, width: width, height: height, reserve: reserve,
		scan: scanAt(elapsed.Seconds(), width, height), elapsed: elapsed, opacity: 1}
}

/**
 * Leaving - The instruments as the title screen is left
 *
 * They stand as they did at the last Track: the scan is held where it
 * was then, and no lock is shown as new.
 *
 * @param width, height - The screen, in cells
 * @param progress - How far along the leaving is, 0 to 1
 * @param reserve - Rows at the bottom of the screen kept clear
 * @returns overlay.Element - Draws them fading, and the lattice being
 *                            lit and then taken off by the waves
 */
func (h *HUD) Leaving(width, height int, progress float64, reserve int) overlay.Element {
	d := h.logo.Leave(width, height, 0, progress, reserve).(leave)
	return hud{HUD: h, width: width, height: height, reserve: reserve,
		scan: scanAt(h.lastAt.Seconds(), width, height), elapsed: lockFresh + h.lastAt, opacity: max(1-d.progress/wordGoneBy, 0), leaving: true, leave: d}
}

// hud is the instruments on a screen of one size, at one moment.
type hud struct {
	*HUD
	width, height int
	reserve       int
	scan          scan
	elapsed       time.Duration
	opacity       float64 // of everything but the lattice
	leaving       bool
	leave         leave
}

// Draw paints the instruments.
func (e hud) Draw(f *screen.Frame) {
	bottom := e.height - e.reserve // the first row not to draw on
	tables := e.tables()

	// The lattice: as it is at rest, less what the first wave has taken
	// off, lit by the scan's pings or by the waves.
	s := blankSheet(&e.HUD.grid, e.width, e.height)
	s.copyOf(e.rest(tables, bottom))
	if e.leaving {
		fl := e.leave.field()
		ws := fl.waves(e.leave.progress)
		s.wipe(fl.cx, fl.cy, fl.uncovered(e.leave.progress))
		if len(ws) > 0 {
			lightLattice(s, func(mx, my float64, i, j, dir int) float64 { return fl.heat(ws, mx, my) })
		}
	} else {
		lightLattice(s, func(mx, my float64, i, j, dir int) float64 {
			return math.Max(e.scan.heat(i, j+1), e.scan.heat(i+dir, j))
		})
	}
	s.draw(f, 1, true)

	if e.opacity <= 0 {
		return
	}
	e.drawDial(f, bottom)
	e.drawLocks(f, bottom)
	for _, t := range tables {
		t.draw(f, e.opacity)
	}
}

// layout is everything the lattice at rest depends on.
type layout struct {
	width, height, bottom int
	globeX, globeY        int
	globeR                float64
	tables                int
}

// rest is the lattice at rest on this screen: in the empty corners,
// clear of the globe, of its dial and of the tables. It is the same
// from one frame to the next until the screen, the globe or the number
// of tables changes, so it is worked out once and kept.
func (e hud) rest(tables []table, bottom int) *sheet {
	fx := e.facts
	now := layout{e.width, e.height, bottom, fx.GlobeX, fx.GlobeY, fx.GlobeR, len(tables)}
	if e.HUD.still != nil && e.HUD.stillFor == now {
		return e.HUD.still
	}
	gx, gy := float64(fx.GlobeX*2+1), float64(fx.GlobeY*4+2)
	keepOut := (fx.GlobeR + dialReach) * 2
	s := newSheet(e.width, e.height)
	drawLattice(s, func(cx, cy int) bool {
		if cy >= bottom || math.Hypot(float64(cx*2+1)-gx, float64(cy*4+2)-gy) < keepOut {
			return false
		}
		for _, t := range tables {
			if t.holds(cx, cy) {
				return false
			}
		}
		return true
	})
	e.HUD.still, e.HUD.stillFor = s, now
	return s
}
