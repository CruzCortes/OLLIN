// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak: The Count
//
// The outbreak in numbers: for the whole world, by country, and at one
// place (which is what the map is drawn from).

package outbreak

import "sort"

// Count is how many people are in each state.
type Count struct {
	Carrying  int64 // have it now: caught it or sick
	Sick      int64 // of those, the ones who are sick
	Recovered int64
	Dead      int64
}

// Ever is everybody who has had it.
func (c Count) Ever() int64 { return c.Carrying + c.Recovered + c.Dead }

// Report is the outbreak summed up.
type Report struct {
	Running   bool
	Day       int
	World     Count
	People    int64 // everybody on the grid, before
	Cells     int   // places it is in now
	Countries int   // countries it has reached
	ByAir     int64 // carriers who have stepped off a flight
}

// Report sums the outbreak up.
func (s *State) Report() Report {
	if !s.Begun() {
		return Report{}
	}
	var carrying, sick, recovered, dead float64
	for _, c := range s.touched {
		carrying += s.caught[c] + s.sick[c]
		sick += s.sick[c]
		recovered += s.recovered[c]
		dead += s.dead[c]
	}
	return Report{
		Running: s.running, Day: s.Day(),
		World:  Count{whole(carrying), whole(sick), whole(recovered), whole(dead)},
		People: whole(s.grid.world), Cells: len(s.active),
		Countries: len(s.reached), ByAir: s.byAir,
	}
}

// Land is one country's count.
type Land struct {
	Country int // the grid's number for it
	Count
}

/**
 * Worst - The countries with the most people who have or have had it
 *
 * @param n - How many to list at most; none for zero or less
 * @returns []Land - Most first, ties by the lower country number; nil
 *                   when there has been no outbreak
 */
func (s *State) Worst(n int) []Land {
	if !s.Begun() {
		return nil
	}
	sums := map[int32]*[4]float64{}
	for _, c := range s.touched {
		country := s.grid.country[c]
		if country < 0 {
			continue
		}
		t := sums[country]
		if t == nil {
			t = &[4]float64{}
			sums[country] = t
		}
		t[0] += s.caught[c] + s.sick[c]
		t[1] += s.sick[c]
		t[2] += s.recovered[c]
		t[3] += s.dead[c]
	}
	out := make([]Land, 0, len(sums))
	for country, t := range sums {
		out = append(out, Land{int(country), Count{whole(t[0]), whole(t[1]), whole(t[2]), whole(t[3])}})
	}
	sort.Slice(out, func(a, b int) bool {
		if ea, eb := out[a].Ever(), out[b].Ever(); ea != eb {
			return ea > eb
		}
		return out[a].Country < out[b].Country
	})
	return out[:min(max(n, 0), len(out))]
}

// Events lists the countries reached, in the order it reached them. The
// list is the outbreak's own: read it, do not change it.
func (s *State) Events() []Event { return s.events }

// Here is how bad it is at one place.
type Here struct {
	Carrying float64 // share of the place's people who have it now
	Had      float64 // share who have had it and no longer do (recovered or dead)
}

/**
 * At - How bad it is at a place
 *
 * @param lat, lon - The place, degrees
 * @returns Here - Shares of the people of the cell the place is in
 * @returns bool - false where it has never been (or nobody lives)
 */
func (s *State) At(lat, lon float64) (Here, bool) {
	if !s.Begun() {
		return Here{}, false
	}
	c := s.grid.at(lat, lon)
	if c < 0 || !s.wasIn[c] {
		return Here{}, false
	}
	people := s.grid.people[c]
	return Here{
		Carrying: (s.caught[c] + s.sick[c]) / people,
		Had:      (s.recovered[c] + s.dead[c]) / people,
	}, true
}

// whole rounds a count of people to the nearest whole person.
func whole(x float64) int64 { return int64(x + 0.5) }
