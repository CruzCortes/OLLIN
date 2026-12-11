// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Logo: Leaving
//
// What the logo does when the title screen is left. It does not turn
// and it does not grow: it changes where it stands, beats, and lets go.
//
//   0 .. dropUntil            the wordmark fades and the mark slides to
//                             the middle of the screen, while its
//                             equator draws back to the centre and is
//                             gone
//   dropUntil .. alignUntil   the three dashed circles slide to the
//                             centre one after another, largest first,
//                             each slowing to rest with a dash at the
//                             top, until they sit one inside the other
//                             like a target
//   alignUntil .. beatUntil   a heartbeat: the mark swells a little and
//                             settles, twice, and each beat sends a
//                             faint ring a short way out
//   beatUntil .. 1            it lets go (waves.go): the ring runs out
//                             to the edges of the screen as a thin
//                             line, then each circle after it in turn,
//                             and what the first one passes is uncovered
//
// The caller says how far along the leaving is (0 = just begun, 1 =
// over); nothing here has a clock of its own. The circles' spin is
// taken from where it stood when the leaving began and carried on by
// the progress alone, so each circle slows into place instead of
// jumping there.

package splash

import (
	"math"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

// LeaveTime is how long the leaving is meant to take. The caller keeps
// the time; this is what the parts below were paced for.
const LeaveTime = 3900 * time.Millisecond

const (
	// wordGoneBy is how far into the leaving the wordmark has faded out,
	// and with it everything else written on the title screen.
	wordGoneBy = 0.08

	// dropUntil is how far into the leaving the mark reaches the middle.
	dropUntil = 0.13

	// alignUntil is when the last circle is in its place.
	alignUntil = 0.47

	// beatUntil is when the heartbeat is over and the mark lets go.
	beatUntil = 0.69

	// rowAspect is how many columns tall a row is.
	rowAspect = 2
)

// beats are the two beats of the heart: when each falls, as a share of
// the heartbeat, and how much larger the mark is at its peak. beatWidth
// is how long a beat lasts, and echoFor how long its ring runs, in the
// same measure; echoReach is how far the ring gets, as a share of the
// mark's radius.
var beats = [2][2]float64{{0.16, 0.05}, {0.44, 0.08}}

const (
	beatWidth = 0.085
	echoFor   = 0.42
	echoReach = 0.4
)

/**
 * Leave - The logo as the title screen is left
 *
 * @param width, height - The screen, in cells
 * @param elapsed - Time since the app started, as it stood when the
 *                  leaving began: the same value for the whole of it
 * @param progress - How far along the leaving is, 0 to 1
 * @param reserve - Rows at the bottom of the screen kept clear at rest
 * @returns overlay.Element - Draws the wordmark fading and the mark
 *                            lining up, beating and letting go. Where
 *                            the screen is too small for the mark, the
 *                            wordmark fades and the rings run out from
 *                            the middle of the screen.
 */
func (l *Logo) Leave(width, height int, elapsed time.Duration, progress float64, reserve int) overlay.Element {
	progress = min(max(progress, 0), 1)
	rest := l.Element(width, height, elapsed, 1, reserve).(element)
	return leave{rest: rest, height: height, progress: progress}
}

// leave is one moment of the logo's leaving.
type leave struct {
	rest     element // the logo as it stands on the title screen
	height   int
	progress float64
}

// Draw paints one moment of the leaving.
func (d leave) Draw(f *screen.Frame) {
	e := d.rest
	word := e
	word.opacity = max(1-d.progress/wordGoneBy, 0)
	if !e.mark {
		word.drawWord(f, e.y) // no mark on this screen: the wordmark fades
		d.drawWaves(f)
		return
	}
	word.drawWord(f, e.y+MarkRows+gap)

	// The row the mark's top is on once its centre is the screen's.
	midY := d.height/2 - MarkRows/2
	t := min(d.progress/dropUntil, 1)
	y := e.y + int(math.Round(float64(midY-e.y)*(1-(1-t)*(1-t)))) // fast away, gentle arrival
	st := ink(f, white, 1)

	if scale := d.swell(); scale > 1 {
		grid, cols, rows := scaledDots(d.shape(restUnit/scale), scale)
		grid.draw(f, e.markX()-(cols-markCols)/2, y-(rows-MarkRows)/2, st)
	} else {
		restDots(d.shape(restUnit)).draw(f, e.markX(), y, st)
	}
	d.drawWaves(f)
}

// swell is how much larger than at rest the mark is: 1 except during a
// beat of the heart.
func (d leave) swell() float64 {
	b := (d.progress - alignUntil) / (beatUntil - alignUntil)
	if b <= 0 || b >= 1 {
		return 1
	}
	scale := 1.0
	for _, beat := range beats {
		x := (b - beat[0]) / beatWidth
		scale += beat[1] * math.Exp(-x*x)
	}
	if scale < 1.004 {
		return 1
	}
	return scale
}

// settle is when, in the lining up (0 to 1), each circle starts for the
// centre and when it is there: one after another, overlapping a little.
var settle = [3][2]float64{{0, 0.42}, {0.27, 0.72}, {0.56, 1}}

// shape is the mark at this moment of the leaving, where a column covers
// unit logo units: the equator drawing back, each circle on its way to
// the centre with a dash at the top, and what has let go left out.
func (d leave) shape(unit float64) shape {
	s := shapeAt(d.rest.seconds, unit)
	s.line = 1 - smooth(d.progress/dropUntil)
	t := (d.progress - dropUntil) / (alignUntil - dropUntil)
	for i, c := range circles {
		s.centres[i] = c.cx * (1 - smooth((t-settle[i][0])/(settle[i][1]-settle[i][0])))

		// It spins on the way it was going, from the start of the
		// leaving, slowing to a stop as it arrives: as far as the next
		// time a dash is at the top, and one dash more so it is seen to
		// turn.
		period := 2 * math.Pi / c.count()
		dir := math.Copysign(1, c.dashesPerSec)
		ahead := math.Mod(dir*(-math.Pi/2-s.phases[i]), period)
		if ahead < 0 {
			ahead += period
		}
		q := min(max(d.progress/(dropUntil+settle[i][1]*(alignUntil-dropUntil)), 0), 1)
		s.phases[i] += dir * (ahead + period) * (1 - (1-q)*(1-q))
	}
	left := d.left()
	s.noRing = left > 0
	for i := range s.gone {
		s.gone[i] = left > i+1
	}
	return s
}

// smooth eases 0..1 in and out; outside that it holds.
func smooth(x float64) float64 {
	x = min(max(x, 0), 1)
	return x * x * (3 - 2*x)
}
