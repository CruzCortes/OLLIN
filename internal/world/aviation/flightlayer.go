// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flights Layer
//
// The flights as a world layer (/world=flights): every aircraft in the
// air as an arrow pointing the way it is heading across the screen.
//
//     → ↗ ↑ ↖ ← ↙ ↓ ↘   the world's traffic            steel
//     the same, named    a tracked flight              white
//     the same, named    a diverted flight             amber
//     the same, named    a flight in an emergency      red
//     ·                  what a tracked flight has left to fly
//
// A tracked flight (one somebody launched, diverted or declared an
// emergency on) is drawn over the rest, with its name beside it and the
// rest of its way dotted ahead of it. From far out the world's traffic
// is thinned to every other flight; tracked flights never are.

package aviation

import (
	"math"
	"strconv"

	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// FlightsID is the layer's canonical name.
const FlightsID = "flights"

// OnlyTracked is the layer's variant: tracked flights and nothing else.
const OnlyTracked = "tracked"

// Tones the flights are painted in. They follow the airports' tones in
// Palette.
const (
	ToneTraffic uint8 = iota + ToneLocal + 1
	ToneTracked
	ToneDiverted
	ToneEmergency
	ToneRoute
)

// flightColours are the colours behind the flights' tones, in order.
var flightColours = []string{
	"#8FA7B8", // traffic: steel
	"#FFFFFF", // tracked: white
	"#F5A524", // diverted: amber
	"#E5484D", // emergency: red
	"#6E8DA6", // the way ahead: the theme's blue-grey
}

// arrows are the eight ways a flight can point on screen, from east
// round by north.
var arrows = [8]rune{'→', '↗', '↑', '↖', '←', '↙', '↓', '↘'}

// IsFlight reports whether a glyph is an aircraft this layer draws.
func IsFlight(r rune) bool {
	for _, a := range arrows {
		if a == r {
			return true
		}
	}
	return false
}

// routeDot marks the way a tracked flight has left to fly.
const routeDot = '·'

// FlightsLayer is the layer's descriptor for the world layer set.
func (t *Traffic) FlightsLayer() world.Layer {
	return world.Layer{
		ID:      FlightsID,
		Aliases: []string{"flight", "planes", "traffic"},
		Title:   "Flights",
		Description: "Aircraft in the air (" + t.SourceName() + "), as arrows heading their way; " +
			"tracked flights in white with their names. /flight launches and changes them.",
		Variants: []world.Variant{
			{Name: OnlyTracked, Aliases: []string{"mine", "named"}, Title: "tracked flights only"},
		},
		Status: func() string { return t.SourceName() + ", time runs " + t.Pace().Says },
	}
}

// FlightView is what tracing flights needs to know about the screen.
type FlightView struct {
	W, H int
	// Point maps a place to a screen cell, which may lie off screen;
	// front is false when the place is on the far side of the Earth.
	Point func(v [3]float64) (x, y int, front bool)
	// Span is the degrees of ground one screen column covers.
	Span float64
	// TrackedOnly leaves the world's traffic out.
	TrackedOnly bool
}

/**
 * TraceFlights - Draws flights for a view
 *
 * Landed flights are not drawn. Of the world's traffic one aircraft is
 * drawn to a cell; tracked flights are all drawn, whatever lies under
 * them. The set is only used to find where a tracked flight is going.
 *
 * @param v - The view
 * @param flights - The flights at this instant (Traffic.Flights)
 * @returns []Mark - Cells to draw, in order: traffic, then tracked
 *                   flights' ways ahead, then tracked flights and names
 * @returns shown - How many aircraft were drawn
 */
func (s *Set) TraceFlights(v FlightView, flights []Flight) (marks []Mark, shown int) {
	if v.W <= 0 || v.H <= 0 || v.Point == nil {
		return nil, 0
	}
	taken := make([]bool, v.W*v.H)
	on := func(x, y int) bool { return x >= 0 && y >= 0 && x < v.W && y < v.H }
	thin := v.Span > crowdedBeyond

	if !v.TrackedOnly {
		for i := range flights {
			f := &flights[i]
			if f.Tracked || f.Status == Landed || (thin && odd(f.ID)) {
				continue
			}
			p := vecOf(f.Lat, f.Lon)
			x, y, front := v.Point(p)
			if !front || !on(x, y) || taken[y*v.W+x] {
				continue
			}
			taken[y*v.W+x] = true
			marks = append(marks, Mark{x, y, arrow(v, p, f.Heading), ToneTraffic})
			shown++
		}
	}

	// The way ahead of each tracked flight, under the flights themselves.
	for i := range flights {
		f := &flights[i]
		to, ok := s.Find(f.To)
		if !f.Tracked || f.Status == Landed || !ok {
			continue
		}
		p := vecOf(f.Lat, f.Lon)
		// A dot a cell, but never so many that a close view of a long
		// way costs more than the screen is worth: then the dots are
		// spread over the whole way, farther apart.
		steps := min(int(angle(p, to.at)*180/math.Pi/math.Max(v.Span, 0.01))+1, 8*(v.W+v.H))
		lastX, lastY := -1, -1
		for k := 1; k <= steps; k++ {
			x, y, front := v.Point(along(p, to.at, float64(k)/float64(steps)))
			if !front || !on(x, y) || (x == lastX && y == lastY) {
				continue
			}
			lastX, lastY = x, y
			marks = append(marks, Mark{x, y, routeDot, ToneRoute})
		}
	}

	for i := range flights {
		f := &flights[i]
		if !f.Tracked || f.Status == Landed {
			continue
		}
		p := vecOf(f.Lat, f.Lon)
		x, y, front := v.Point(p)
		if !front || !on(x, y) {
			continue
		}
		tone := ToneTracked
		switch f.Status {
		case Diverted:
			tone = ToneDiverted
		case Emergency:
			tone = ToneEmergency
		}
		marks = append(marks, Mark{x, y, arrow(v, p, f.Heading), tone})
		shown++
		// Its name: to the right, or to the left at the screen's edge.
		x0 := x + 2
		if x0+len(f.ID) > v.W {
			x0 = x - 1 - len(f.ID)
		}
		for k, r := range f.ID {
			if on(x0+k, y) {
				marks = append(marks, Mark{x0 + k, y, r, tone})
			}
		}
	}
	return marks, shown
}

// odd splits flights into two halves by name, so thinning leaves the
// same ones out from frame to frame.
func odd(id string) bool {
	sum := 0
	for i := 0; i < len(id); i++ {
		sum += int(id[i])
	}
	return sum%2 == 1
}

/**
 * arrow - Picks the glyph for a flight as the view shows it
 *
 * The arrow points the way a place a little ahead of the flight lies on
 * screen, so it follows the projection and not the compass. When that
 * place is out of sight or falls on the same cell, the compass heading is
 * used as it stands.
 *
 * @param v - The view
 * @param p - Where the flight is
 * @param headingDeg - Its heading, degrees clockwise from north
 * @returns rune - One of the eight arrows
 */
func arrow(v FlightView, p vec, headingDeg float64) rune {
	x, y, _ := v.Point(p)
	// Far enough ahead to land a few cells away at this zoom.
	reach := math.Max(v.Span, 0.01) * 4 * math.Pi / 180
	ax, ay, front := v.Point(ahead(p, headingDeg, reach))
	dx, dy := float64(ax-x), float64(y-ay)*2 // a row is two columns tall; up is positive
	if !front || (dx == 0 && dy == 0) {
		// Nothing to go by on screen: fall back on the compass.
		rad := (90 - headingDeg) * math.Pi / 180
		dx, dy = math.Cos(rad), math.Sin(rad)
	}
	turn := math.Atan2(dy, dx) / (math.Pi / 4)
	return arrows[((int(math.Round(turn))%8)+8)%8]
}

/**
 * ahead - The place a little farther on along a compass heading
 *
 * @param p - Where to start
 * @param headingDeg - The heading, degrees clockwise from north
 * @param by - How far to go, as an angle in radians
 * @returns vec - The place reached
 */
func ahead(p vec, headingDeg, by float64) vec {
	east := cross(p, vec{0, 1, 0})
	if dot(east, east) < 1e-18 {
		east = vec{0, 0, 1}
	}
	east = unit(east)
	north := cross(east, p)
	sinH, cosH := math.Sincos(headingDeg * math.Pi / 180)
	dir := vec{north[0]*cosH + east[0]*sinH, north[1]*cosH + east[1]*sinH, north[2]*cosH + east[2]*sinH}
	sinB, cosB := math.Sincos(by)
	return unit(vec{p[0]*cosB + dir[0]*sinB, p[1]*cosB + dir[1]*sinB, p[2]*cosB + dir[2]*sinB})
}

// InWords says how many are flying, for status lines: "1,204 in the air".
func InWords(n int) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s + " in the air"
}
