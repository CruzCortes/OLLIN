// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Fast Travel
//
// Going from one place to another without leaving the focus view. The
// ground between is not flown over: the way through is a portal, built
// out of the lattice's diamonds on the glass and then laid down on the
// new place's floor.
//
//   turn     the camera swings round to face the way the place lies,
//            and the ground under it lies down flat
//   cross    the picture goes dark. Diamonds gather in the middle of
//            the glass, a big one among smaller; the small ones fall
//            away as the big one opens into an outline, the portal. It
//            tips over, from standing on the glass to lying on the
//            floor seen through the camera, and draws in to a tile
//   land     the camera is at the new place, the tile where it lay;
//            round waves set off from it one after another and run
//            out past the edges of the screen, each a thin line lying
//            over the hills it crosses, while the ground stands up
//
// The camera is left facing the way it travelled, unless Face asked for
// a heading on the way. The tile and the waves follow any arrival, not
// only a journey's: Arrive sets them off as well.

package iso

import (
	"math"
	"time"
)

const (
	turnTime  = 650 * time.Millisecond
	crossTime = 1500 * time.Millisecond
	ringTime  = 1500 * time.Millisecond // rings running outwards after landing

	// The crossing's parts, as shares of it: the diamonds gather, the
	// small ones go as the big one opens, it grows to the portal, the
	// portal tips onto the floor, and draws in to a tile.
	untilGathered = 0.28
	untilOpen     = 0.48
	untilPortal   = 0.60
	untilTipped   = 0.82

	// portalUnit is the diamonds' measure, and portalSize the portal's
	// half-height, as shares of the canvas's height; portalTile is the
	// half-width of the floor the portal tips onto, as a share of the
	// span.
	portalUnit = 0.085
	portalSize = 0.36
	portalTile = 0.22

	// tripNear is how close a place must be, in spans, for the camera
	// not to bother turning towards it.
	tripNear = 0.2
	// firstTile is the half-width of the tile the portal becomes, as a
	// share of the span; ringReach is how much further a ring's edge gets, far
	// enough to be off the screen; ringApart is how long after one ring
	// the next sets off, as a share of ringTime.
	firstTile = 0.10
	ringReach = 1.5
	ringApart = 0.11
	rings     = 5
	// ringPoints is how many places round a ring it is drawn through.
	ringPoints = 96
)

// trip is a journey under way: where to, and the span to have there.
type trip struct {
	lat, lon, span float64
	from, by       float64 // the heading at the start, and how far it turns
	face           float64 // the heading to end on, if faced
	faced          bool
	start          time.Time
	lit            bool // the lattice has been pulsed for the portal
}

/**
 * Travel - Goes to another place from inside the view
 *
 * The camera first turns the short way round to face the place, unless
 * it is nearer than tripNear spans, when it keeps its heading. A journey
 * already under way is replaced, and the tracker forgets what it
 * followed.
 *
 * @param lat, lon - Where to, degrees
 * @param span - Km of ground across the screen there
 * @param now - Wall-clock time
 */
func (v *View) Travel(lat, lon, span float64, now time.Time) {
	t := &trip{lat: lat, lon: lon, span: span, from: v.Cam.Heading, start: now}
	if km := distanceKm(v.Cam.Lat, v.Cam.Lon, lat, lon); km > v.Cam.Span*tripNear {
		t.by = math.Mod(bearing(v.Cam.Lat, v.Cam.Lon, lat, lon)-t.from+540, 360) - 180
	}
	v.trip = t
	v.tracker.Reset()
}

/**
 * Face - Turns the camera to a heading
 *
 * On a journey the camera keeps facing the way it travels, and takes
 * the heading on landing.
 *
 * @param heading - Degrees clockwise from north
 */
func (v *View) Face(heading float64) {
	if v.trip != nil {
		v.trip.face, v.trip.faced = heading, true
		return
	}
	v.Cam.Heading = heading
	v.Cam.Clamp()
}

// Travelling reports whether a journey is under way.
func (v *View) Travelling() bool { return v.trip != nil }

// The legs of a journey.
const (
	legNone  = iota
	legTurn  // turning to face the place, the ground lying down
	legCross // in the dark, the portal being made
)

/**
 * journey - Moves the journey under way on; landing ends it
 *
 * Paint calls it once a frame. It turns the camera through the turn,
 * pulses the lattice once as the crossing starts, and when both are
 * over puts the camera at the new place, at the tilt it had and facing
 * the way it travelled or the heading Face asked for.
 *
 * @param now - Wall-clock time
 * @returns leg - The leg it is on; legNone with no journey, and on landing
 * @returns along - How far through that leg it is, 0 to 1
 */
func (v *View) journey(now time.Time) (leg int, along float64) {
	t := v.trip
	if t == nil {
		return legNone, 0
	}
	e := now.Sub(t.start)
	switch {
	case e < turnTime:
		along = float64(e) / float64(turnTime)
		v.Cam.Heading = t.from + t.by*ease(along)
		v.Cam.Clamp()
		return legTurn, along
	case e < turnTime+crossTime:
		v.Cam.Heading = t.from + t.by
		v.Cam.Clamp()
		if !t.lit {
			t.lit = true
			v.Pulse(now)
		}
		return legCross, float64(e-turnTime) / float64(crossTime)
	}
	v.trip = nil
	heading := t.from + t.by
	if t.faced {
		heading = t.face
	}
	v.arrive(Camera{Lat: t.lat, Lon: t.lon, Span: t.span, Heading: heading, Tilt: v.Cam.Tilt}, now)
	return legNone, 0
}

// part is how far along has got from one point of a leg to another: 0
// before from, 1 after to.
func part(along, from, to float64) float64 {
	return math.Min(math.Max((along-from)/(to-from), 0), 1)
}

// mix is the value a share of the way from a to b.
func mix(a, b, share float64) float64 { return a + (b-a)*share }

// gem is one of the small diamonds that gather round the portal: where
// it sits and how big it is, in portalUnits, and whether it is one of
// the four that stay as the portal opens.
type gem struct {
	x, y, size float64
	stays      bool
	late       float64 // how long after the first it appears, as a share of the gathering
}

// gems are the small diamonds of the crossing: the four that stay, then
// the four outer ones.
var gems = []gem{
	{-1.15, -1.15, 0.55, true, 0.10}, {1.15, -1.15, 0.55, true, 0.20},
	{-1.15, 1.15, 0.55, true, 0.30}, {1.15, 1.15, 0.55, true, 0.15},
	{-2.5, 0, 0.68, false, 0.25}, {3.4, 0, 0.32, false, 0.50},
	{0, -3.1, 0.32, false, 0.40}, {0.15, 3.1, 0.32, false, 0.45},
}

/**
 * cross - Draws a frame of the crossing
 *
 * The portal being made on the dark glass, and laid down on the floor.
 * The floor is level ground under the camera given, whatever the ground
 * there really is.
 *
 * @param cv - The canvas, empty
 * @param cam - The camera, as it stands at the end of the turn
 * @param along - How far through the crossing it is, 0 to 1
 */
func (v *View) cross(cv *Canvas, cam Camera, along float64) {
	cam.Rise = 0
	o := cam.optics(cv.DotsW(), cv.DotsH(), 0)
	cx, cy := float64(cv.DotsW())/2, float64(cv.DotsH())/2
	u := float64(cv.DotsH()) * portalUnit
	gather := part(along, 0, untilGathered)
	open := ease(part(along, untilGathered, untilOpen))
	grow := ease(part(along, untilOpen, untilPortal))
	tip := ease(part(along, untilPortal, untilTipped))
	draw := ease(part(along, untilTipped, 1))

	// The small diamonds: they come in from further out; the outer ones
	// go as the portal opens, the four round it move off and follow.
	for _, g := range gems {
		size := g.size * ease(part(gather, g.late, g.late+0.5))
		out := mix(1.5, 1, ease(gather))
		if g.stays {
			size *= mix(1, 1.6, open) * (1 - grow)
			out *= mix(1, 1.9, open) * mix(1, 1.4, grow)
		} else {
			size *= 1 - open
		}
		diamond(cv, cx+g.x*u*out, cy+g.y*u*out, size*u, 0, ToneHigh)
	}

	// The big one: whole, then an outline, then the portal.
	const thick = 4
	size := mix(mix(0.95*ease(part(gather, 0, 0.5)), 2.1, open)*u, float64(cv.DotsH())*portalSize, grow)
	if tip == 0 {
		diamond(cv, cx, cy, size, open*(size-thick), ToneHUD)
		return
	}
	// Tipping over: each corner of the diamond goes to a corner of the
	// floor it comes to lie on, which then draws in to a tile.
	floor, ok := o.tile(mix(portalTile, firstTile, draw), 0)
	if !ok {
		return
	}
	stood := [4][2]float64{{cx, cy - size}, {cx + size, cy}, {cx, cy + size}, {cx - size, cy}}
	for i := range floor {
		floor[i][0], floor[i][1] = mix(stood[i][0], floor[i][0], tip), mix(stood[i][1], floor[i][1], tip)
	}
	quad(cv, floor, thick-int(draw*2+0.5), ToneHUD)
}

// diamond draws a diamond about a point, size dots from its middle to a
// corner, hollow as far out as hollow.
func diamond(cv *Canvas, cx, cy, size, hollow float64, t Tone) {
	if size < 0.5 {
		return
	}
	for y := int(cy - size); y <= int(cy+size)+1; y++ {
		for x := int(cx - size); x <= int(cx+size)+1; x++ {
			if d := math.Abs(float64(x)-cx) + math.Abs(float64(y)-cy); d <= size && d >= hollow {
				cv.Dot(x, y, t)
			}
		}
	}
}

/**
 * ripple - Draws the rings running outwards over the ground
 *
 * They run for ringTime after the view arrives, by a journey's landing
 * or by Arrive, from a tile at the camera's aim: after a journey, the
 * tile the portal left.
 *
 * @param s - The frame's stage
 * @param now - Wall-clock time
 */
func (v *View) ripple(s *Stage, now time.Time) {
	p := float64(now.Sub(v.since)) / float64(ringTime)
	if p < 0 || p >= 1 {
		return
	}
	o := &s.g.o
	if p < 0.4 {
		// The tile at the camera's aim, a moment longer.
		if q, ok := o.tile(firstTile, 0); ok {
			quad(s.cv, q, 2, ToneHUD)
		}
	}
	// Each ring sets off a little after the one before it, and all run
	// the same way out: fast at first, slower as they go.
	run := 1 - ringApart*float64(rings-1)
	for i := 0; i < rings; i++ {
		own := (p - float64(i)*ringApart) / run
		if own <= 0 || own >= 1 {
			continue
		}
		half := (firstTile + (1-(1-own)*(1-own))*ringReach) * o.cam.Span
		// A circle on the ground, walked over the hills so that it
		// rises and dips with them: one thin line, bright while it is
		// young and cooling after.
		tone := ToneGlow
		if own > 0.55 {
			tone = ToneWarm
		}
		ring := make([][]float64, 0, ringPoints+1)
		for k := 0; k <= ringPoints; k++ {
			a := 2 * math.Pi * float64(k) / ringPoints
			lat, lon := o.place(half*math.Sin(a), half*math.Cos(a))
			ring = append(ring, []float64{lon, lat})
		}
		s.Path(ring, tone)
	}
}

/**
 * tile - A square of level floor, as it lies on the canvas
 * @param half - Its half-width, as a share of the span
 * @param ahead - How far beyond the camera's aim its middle is, km
 * @returns q - Its far-left, far-right, near-right and near-left corners
 * @returns ok - False when a corner cannot be projected
 */
func (o *optics) tile(half, ahead float64) (q [4][2]float64, ok bool) {
	h := half * o.cam.Span
	for i, c := range [4][2]float64{{-1, 1}, {1, 1}, {1, -1}, {-1, -1}} {
		x, y, seen := o.project(c[0]*h, c[1]*h+ahead+o.back, 0)
		if !seen {
			return q, false
		}
		q[i] = [2]float64{x, y}
	}
	return q, true
}

// quad draws a four-cornered outline, thick dots thick.
func quad(cv *Canvas, q [4][2]float64, thick int, t Tone) {
	for k := range q {
		n := (k + 1) % 4
		x0, y0, x1, y1 := int(q[k][0]), int(q[k][1]), int(q[n][0]), int(q[n][1])
		for d := 0; d < max(thick, 1); d++ {
			cv.Line(x0, y0+d, x1, y1+d, t)
		}
	}
}

// ease runs 0 to 1 slowly at both ends.
func ease(t float64) float64 {
	t = math.Min(math.Max(t, 0), 1)
	return t * t * (3 - 2*t)
}

// bearing is the compass direction from one place to another, degrees
// clockwise from north, 0 to 360.
func bearing(lat0, lon0, lat1, lon1 float64) float64 {
	a, b := lat0*math.Pi/180, lat1*math.Pi/180
	d := (lon1 - lon0) * math.Pi / 180
	return math.Mod(math.Atan2(math.Sin(d)*math.Cos(b), math.Cos(a)*math.Sin(b)-math.Sin(a)*math.Cos(b)*math.Cos(d))*180/math.Pi+360, 360)
}

// distanceKm is how far apart two places are, the short way round the
// Earth.
func distanceKm(lat0, lon0, lat1, lon1 float64) float64 {
	a, b := lat0*math.Pi/180, lat1*math.Pi/180
	d := (lon1 - lon0) * math.Pi / 180
	c := math.Sin(a)*math.Sin(b) + math.Cos(a)*math.Cos(b)*math.Cos(d)
	return math.Acos(math.Min(math.Max(c, -1), 1)) * 6371
}
