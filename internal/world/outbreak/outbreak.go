// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak
//
// A make-believe disease spreading through the world's people. For the
// fun of watching it and of asking "what if": it is not a model of any
// real disease and nothing it shows is a forecast.
//
// HOW IT SPREADS
//
//   In a cell   Everybody in a cell (grid.go) is in one of five counts:
//               never had it, caught it (not yet catching), sick (and
//               catching), recovered, dead. Four times a simulated day
//               people move from one count to the next: the more sick
//               people around, the more catch it.
//
//   By land     A cell's sick also press on the eight cells around it:
//               people cross between neighbours. The sea stops this.
//
//   By air      travel.go: carriers board flights where the disease is
//               and step off wherever the flight lands. This is how it
//               crosses the sea and jumps continents.
//
// Counts are fractions of people once a place has it; whether a place
// that does not have it yet gets its first case is a throw of the dice
// (the chance is the fraction). The dice are seeded by the outbreak's
// start: left to itself, the same outbreak runs the same way. (With
// flights it does not: who boards which is thrown with the same dice,
// and the flights are the world's.)
//
// The State knows nothing of clocks or screens. It is told what time it
// is (Advance) and answers questions: how many, where, how bad here.
//
// Not safe for concurrent use.

package outbreak

import (
	"errors"
	"math"
	"time"
)

const (
	// step is how much time one round of the sums covers.
	step = 6 * time.Hour
	// maxSteps is the most rounds one Advance does: left alone for a
	// long while, an outbreak catches up over several calls and never
	// holds the screen.
	maxSteps = 120
	// crossing is the share of a cell's contact that is with the cells
	// around it: people who live in one and work, shop or visit in
	// another.
	crossing = 0.08
	// firstCases is how many people an outbreak starts with.
	firstCases = 10
	// seedReach is how far from the place asked for an outbreak may
	// start, in cells: the nearest people, if nobody lives right there.
	seedReach = 3
)

// State is an outbreak: nothing, running, or over.
type State struct {
	grid    *Grid
	disease Disease

	running bool
	began   time.Time // the time it started
	clock   time.Time // the time the sums have reached
	dice    uint64

	// The five counts, a number for every cell of the grid. Together
	// they are always the cell's people; the living are the first four.
	never, caught, sick, recovered, dead []float64

	active  []int32 // cells with the disease in them now
	isOn    []bool  // by cell: in `active`
	touched []int32 // cells it has ever been in, in the order it reached them
	wasIn   []bool  // by cell: in `touched`

	press   []float64 // scratch: how hard the disease presses on each cell
	pressed []int32   // scratch: the cells with any pressure this round

	reached map[int32]bool // countries it has been in
	events  []Event
	byAir   int64 // carriers who have stepped off a flight
}

// Event is the outbreak reaching a country for the first time.
type Event struct {
	Day     int  // the outbreak's day when it got there
	Country int  // the grid's number for it
	ByAir   bool // it came on a flight, not over a border
}

// New makes a world with no outbreak in it. The grid may be nil and
// given later (SetGrid): counting the world's people takes a moment
// that a world nobody starts an outbreak in never needs to spend.
func New(grid *Grid) *State { return &State{grid: grid} }

// HasGrid reports whether the world's people have been counted.
func (s *State) HasGrid() bool { return s.grid != nil }

// SetGrid gives the outbreak the world's people. Any outbreak is forgotten.
func (s *State) SetGrid(grid *Grid) {
	s.Reset()
	s.grid = grid
}

// Running reports whether an outbreak is under way.
func (s *State) Running() bool { return s != nil && s.running }

// Begun reports whether there is an outbreak to speak of: one under way,
// or one that has run its course and not been reset.
func (s *State) Begun() bool { return s != nil && len(s.touched) > 0 }

// Disease is what is spreading.
func (s *State) Disease() Disease { return s.disease }

// ErrNobody is the answer to starting an outbreak where nobody lives.
var ErrNobody = errors.New("nobody lives near there")

/**
 * Start - Starts an outbreak, or adds another place to the one running
 *
 * @param lat, lon - Where; the nearest people within a few hundred km
 * @param d - The disease; ignored when an outbreak is already running
 *            (it has one)
 * @param at - The time it starts
 * @returns Seed - Where it started
 * @returns error - ErrNobody, or what is wrong with the disease
 */
func (s *State) Start(lat, lon float64, d Disease, at time.Time) (Seed, error) {
	if s.grid == nil {
		return Seed{}, ErrNobody
	}
	return s.start(s.grid.closest(lat, lon, seedReach), d, at)
}

/**
 * StartIn - Starts an outbreak in the most peopled part of a region
 *
 * For a country or a state, whose middle may be a desert.
 *
 * @param minLat, maxLat, minLon, maxLon - A box round the region
 * @param inside - Whether a place is in the region
 * @param d - The disease, as Start
 * @param at - The time it starts, as Start
 * @returns Seed - Where it started
 * @returns error - As Start; ErrNobody when no peopled cell has its
 *                  middle in the region
 */
func (s *State) StartIn(minLat, maxLat, minLon, maxLon float64, inside func(lat, lon float64) bool, d Disease, at time.Time) (Seed, error) {
	if s.grid == nil {
		return Seed{}, ErrNobody
	}
	best := int32(-1)
	for c := range s.grid.people {
		lat, lon := s.grid.centre(int32(c))
		if lat < minLat || lat > maxLat || lon < minLon || lon > maxLon {
			continue
		}
		if (best < 0 || s.grid.people[c] > s.grid.people[best]) && inside(lat, lon) {
			best = int32(c)
		}
	}
	return s.start(best, d, at)
}

// Seed is where an outbreak was started.
type Seed struct {
	Lat, Lon float64 // the middle of the cell
	People   int64   // how many live in it
	Added    bool    // it joined an outbreak already running
}

/**
 * start - Puts the first cases in a cell
 *
 * With no outbreak running the disease is checked, whatever outbreak
 * came before is forgotten, and a new one begins with dice seeded from
 * the cell and the r0. With one running, d and at are ignored and the
 * cell gets first cases of the disease already spreading.
 *
 * @param c - The cell; below zero for none
 * @param d - The disease
 * @param at - The time it starts
 * @returns Seed - The cell, as a place
 * @returns error - ErrNobody, or what is wrong with the disease
 */
func (s *State) start(c int32, d Disease, at time.Time) (Seed, error) {
	if c < 0 {
		return Seed{}, ErrNobody
	}
	added := s.running
	if !s.running {
		if err := d.Check(); err != nil {
			return Seed{}, err
		}
		grid := s.grid
		s.Reset()
		n := grid.Cells()
		s.never = append([]float64(nil), grid.people...)
		s.caught, s.sick = make([]float64, n), make([]float64, n)
		s.recovered, s.dead = make([]float64, n), make([]float64, n)
		s.isOn, s.wasIn, s.press = make([]bool, n), make([]bool, n), make([]float64, n)
		s.reached = map[int32]bool{}
		s.disease, s.running, s.began, s.clock = d, true, at, at
		s.dice = uint64(grid.spot[c])*0x9E3779B97F4A7C15 ^ uint64(d.R0*1000)
	}
	s.expose(c, firstCases, false)
	lat, lon := s.grid.centre(c)
	return Seed{Lat: lat, Lon: lon, People: int64(s.grid.people[c] + 0.5), Added: added}, nil
}

// Reset forgets the outbreak: everybody is as they were.
func (s *State) Reset() {
	*s = State{grid: s.grid}
}

// expose gives n of a cell's people who never had it the disease (as
// many as are left, if fewer), and notes the cell and its country as
// reached. air marks a country first reached by flight.
func (s *State) expose(c int32, n float64, air bool) {
	n = math.Min(n, s.never[c])
	if n <= 0 {
		return
	}
	s.never[c] -= n
	s.caught[c] += n
	if !s.isOn[c] {
		s.isOn[c] = true
		s.active = append(s.active, c)
	}
	if !s.wasIn[c] {
		s.wasIn[c] = true
		s.touched = append(s.touched, c)
		if country := s.grid.country[c]; country >= 0 && !s.reached[country] {
			s.reached[country] = true
			s.events = append(s.events, Event{Day: s.Day(), Country: int(country), ByAir: air})
		}
	}
}

// Day is how many whole days the outbreak has run.
func (s *State) Day() int { return int(s.clock.Sub(s.began) / (24 * time.Hour)) }

/**
 * Advance - Brings the outbreak up to a time
 *
 * Does nothing when no outbreak is running. Left far behind, it does a
 * part of the way (maxSteps rounds) and the rest on the calls after.
 *
 * @param at - The time now, on the clock the outbreak was started on
 * @returns bool - Whether anything changed
 */
func (s *State) Advance(at time.Time) bool {
	if !s.Running() {
		return false
	}
	changed := false
	for n := 0; n < maxSteps && at.Sub(s.clock) >= step && s.running; n++ {
		s.round()
		s.clock = s.clock.Add(step)
		changed = true
	}
	return changed
}

// Behind is how far the sums are behind a time.
func (s *State) Behind(at time.Time) time.Duration {
	if !s.Running() {
		return 0
	}
	return max(at.Sub(s.clock), 0)
}

/**
 * round - Moves everybody on by one step
 *
 * In a step each sick person gives it to r0/infectious days' worth of
 * people, times the share of a cell who never had it; a step's share of
 * the caught fall sick (one in `incubation` days), and of the sick stop
 * being so (one in `infectious` days), `lethal` of them dead and the
 * rest recovered. Nobody is made or lost: people only move between a
 * cell's five counts.
 *
 * A cell is pressed by the share of its own living who are sick, all
 * but `crossing` of it, and by an eighth of `crossing` of the same
 * share in each peopled cell beside it. It is a share, not a head count: a
 * village presses on the city next door as hard as a city would. What
 * would press on an empty neighbour is lost, so a cell with fewer than
 * eight peopled neighbours spreads it a little slower than its r0.
 *
 * The outbreak stops running when no cell has it, or under one person
 * in all does.
 */
func (s *State) round() {
	d := s.disease
	dt := step.Hours() / 24
	catching := d.R0 / d.Infectious * dt // new cases per sick person, where nobody has had it
	turning := math.Min(dt/d.Incubation, 1)
	ending := math.Min(dt/d.Infectious, 1)
	g := s.grid

	// How hard the disease presses on each cell: its own sick, and a
	// share of its neighbours'.
	s.pressed = s.pressed[:0]
	add := func(c int32, p float64) {
		if s.press[c] == 0 {
			s.pressed = append(s.pressed, c)
		}
		s.press[c] += p
	}
	for _, c := range s.active {
		alive := s.never[c] + s.caught[c] + s.sick[c] + s.recovered[c]
		if alive <= 0 || s.sick[c] <= 0 {
			continue
		}
		share := s.sick[c] / alive
		add(c, (1-crossing)*share)
		g.around(g.spot[c], 1, func(n int32) {
			if n != c {
				add(n, crossing/8*share)
			}
		})
	}

	// Catching it.
	for _, c := range s.pressed {
		fresh := catching * s.press[c] * s.never[c]
		s.press[c] = 0
		if fresh <= 0 {
			continue
		}
		// A place without it gets its first case whole or not at all.
		if !s.isOn[c] && fresh < 1 {
			if s.roll() >= fresh {
				continue
			}
			fresh = 1
		}
		s.expose(c, fresh, false)
	}

	// Falling sick, and getting over it or not.
	kept := s.active[:0]
	total := 0.0
	for _, c := range s.active {
		fall := turning * s.caught[c]
		over := ending * s.sick[c]
		s.caught[c] -= fall
		s.sick[c] += fall - over
		s.dead[c] += over * d.Lethal
		s.recovered[c] += over * (1 - d.Lethal)
		// Less than half a person with it: it has died out here.
		if s.caught[c]+s.sick[c] < 0.5 {
			s.recovered[c] += s.caught[c] + s.sick[c]
			s.caught[c], s.sick[c] = 0, 0
			s.isOn[c] = false
			continue
		}
		total += s.caught[c] + s.sick[c]
		kept = append(kept, c)
	}
	s.active = kept
	if len(s.active) == 0 || total < 1 {
		// It has run its course: the last fraction of a person gets
		// over it.
		for _, c := range s.active {
			s.recovered[c] += s.caught[c] + s.sick[c]
			s.caught[c], s.sick[c] = 0, 0
			s.isOn[c] = false
		}
		s.active = s.active[:0]
		s.running = false
	}
}

// roll throws the outbreak's dice: a number from 0 up to 1.
func (s *State) roll() float64 {
	s.dice += 0x9E3779B97F4A7C15
	x := s.dice
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	x ^= x >> 31
	return float64(x>>11) / float64(1<<53)
}
