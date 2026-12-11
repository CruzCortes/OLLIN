// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak: By Air
//
// How the disease gets on a flight and off it again. The outbreak knows
// nothing of airports or flights: it is told "this many people boarded
// here" and "this many carriers stepped off there", by whatever keeps
// the record of who went where (OLLIN's movement ledger).

package outbreak

import "math"

const (
	// airReach is how far around an airport its passengers come from
	// and go to, in cells.
	airReach = 1
	// sickFly is how much a sick person flies, against a well one's 1.
	// Somebody who has caught it and does not know yet flies as usual.
	sickFly = 0.3
)

/**
 * Board - How many of a flight's passengers carry the disease
 *
 * As many as the place they come from would give: where one person in a
 * hundred has caught it, about one in a hundred aboard has (the sick
 * count for less: sickFly). The place is the cells within airReach of
 * the airport. A fraction of a carrier is a throw of the dice. Nobody
 * is taken out of the place's counts for having boarded.
 *
 * @param lat, lon - Where the flight leaves from
 * @param aboard - How many are on it
 * @returns int - The carriers among them; 0 when no outbreak is running
 */
func (s *State) Board(lat, lon float64, aboard int) int {
	if !s.Running() || aboard <= 0 {
		return 0
	}
	var carrying, alive float64
	s.grid.around(int32(spotOf(lat, lon)), airReach, func(c int32) {
		carrying += s.caught[c] + sickFly*s.sick[c]
		alive += s.never[c] + s.caught[c] + s.sick[c] + s.recovered[c]
	})
	if carrying <= 0 || alive <= 0 {
		return 0
	}
	expect := float64(aboard) * carrying / alive
	n := math.Floor(expect)
	if s.roll() < expect-n {
		n++
	}
	return int(math.Min(n, float64(aboard)))
}

/**
 * Land - Carriers step off a flight
 *
 * They go to the most peopled cell around the airport: the city it
 * serves. What changes there is that as many of its own people who
 * never had it now have it (fewer, if fewer are left); the carriers
 * stay counted where they boarded, so no cell gains or loses people.
 * Every carrier is added to the by-air count, whoever they reach.
 *
 * @param lat, lon - Where the flight came down
 * @param carriers - How many aboard carried the disease
 */
func (s *State) Land(lat, lon float64, carriers int) {
	if !s.Running() || carriers <= 0 {
		return
	}
	s.byAir += int64(carriers)
	// An airport nobody lives beside (an oil field, a far island): they
	// stepped off, and gave it to no one.
	if c := s.grid.nearest(lat, lon, airReach); c >= 0 {
		s.expose(c, float64(carriers), true)
	}
}
