// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Quake
//
// What an earthquake looks like. Not an explosion: nothing is thrown out
// and nothing glows. The ground itself moves, and that is all that is
// drawn —
//
//   THE BREAK    The earthquake happens on the nearest fault, when one
//                is near (see internal/world/faults). The fault tears
//                open both ways from the middle of the break, red, for as
//                far as an earthquake of that size breaks (Wells &
//                Coppersmith 1994: 8 km at M6, 40 km at M7, 200 km at
//                M8), and the break stays on the map afterwards, dimmer.
//
//   THE WAVES    Two fronts cross the map from the epicentre. The first
//                (the P wave) is fast and faint. The second (the S wave)
//                is slower and is the one that does the shaking: where it
//                passes, the map itself is shoved sideways and back —
//                borders, coasts, fault lines, lights — and reddens
//                while it is moving. Nothing is drawn where there is
//                nothing on the map: the wave is seen only by what it
//                moves.
//
//   THE MARK     The epicentre stays marked until reset, larger for a
//                larger earthquake, with its magnitude beside it. Many
//                earthquakes leave many marks: a map of where they were.
//
//   THE TRACE    A seismograph's record of the latest one (Seismogram),
//                for whoever wants to show it.
//
// The screen as a whole is still knocked about for a large one (Shake).

package ruin

import (
	"fmt"
	"math"
	"time"

	"github.com/CruzCortes/OLLIN/internal/world/faults"
)

// BreakKm is how long a break an earthquake makes in the ground (Wells &
// Coppersmith 1994, surface rupture length, all kinds of fault), held at
// 1,200 km for the very largest.
func BreakKm(magnitude float64) float64 {
	return math.Min(math.Pow(10, -3.22+0.69*magnitude), 1200)
}

// nearFaultKm is the least reach within which a fault is the one that
// broke; the reach is the break's own length when that is longer.
const nearFaultKm = 60.0

// Epicentre is where an earthquake was. It outlives the earthquake.
type Epicentre struct {
	Lat, Lon  float64
	Magnitude float64
	Start     time.Time
	Fault     string // the fault it broke; "" when none was near or it has no name
	Kind      string // "subduction zone", ...; "" when no fault was near

	centre [3]float64
	line   [][3]float64  // the break, along the fault; nil when no fault was near
	shake  time.Duration // how long the ground moved
}

// SetFaults gives the world its faults, for earthquakes to break along.
// Without them an earthquake is only an epicentre.
func (s *State) SetFaults(set *faults.Set) *State {
	s.faults = set
	return s
}

// Epicentres lists every earthquake since the last reset, oldest first.
func (s *State) Epicentres() []Epicentre { return s.marks }

// mark records an earthquake's epicentre and the fault it breaks.
func (s *State) mark(q Quake) {
	e := Epicentre{
		Lat: q.Lat, Lon: q.Lon, Magnitude: q.Magnitude, Start: q.Start,
		centre: q.centre, shake: q.Duration,
	}
	if s.faults != nil {
		length := BreakKm(q.Magnitude)
		if line, f := s.faults.Rupture(q.Lat, q.Lon, length, math.Max(length, nearFaultKm)); f != nil {
			e.line, e.Fault, e.Kind = line, f.Label(), f.Kind.String()
		}
	}
	s.marks = append(s.marks, e)
}

// Wave fronts. The S wave reaches as far as the earthquake is felt when
// sShare of the shaking has passed; the P wave runs pSpeed times faster,
// as it does in rock.
const (
	sShare = 0.75
	pSpeed = 1.75
	// unzip is the share of the shaking over which the fault tears open.
	unzip = 0.3
)

// Tremor levels: what a wave is doing to a place.
const (
	Still   uint8 = iota
	Tremble       // the first, faint wave is passing
	Heave         // the second is: the ground is moving
)

/**
 * Tremor - What the ground is doing, place by place
 *
 * @param now - The instant asked about
 * @param cell - Radians of ground per screen column: the waves are drawn
 *               at least a few cells deep however far out the view is
 * @returns func - Maps a place (unit vector) to what the wave is doing
 *                 there and how many cells sideways the map is shoved;
 *                 nil when the ground is still everywhere
 */
func (s *State) Tremor(now time.Time, cell float64) func(v [3]float64) (level uint8, shift int) {
	type live struct {
		centre         [3]float64
		felt           float64 // radians
		s, p           float64 // how far the two fronts have got
		deep, thin     float64 // how deep each is drawn
		length, strong float64 // of the heave: one sway's length, the most cells it shoves
	}
	var moving []live
	for _, q := range s.quakes {
		t := now.Sub(q.Start).Seconds()
		total := q.Duration.Seconds()
		if t < 0 || t >= total+aftermath.Seconds() || q.Felt <= 0 {
			continue
		}
		l := live{centre: q.centre, felt: q.Felt}
		l.s = q.Felt * t / (sShare * total)
		l.p = l.s * pSpeed
		l.deep = math.Max(0.28*q.Felt, 5*cell)
		l.thin = math.Max(0.05*q.Felt, 1.5*cell)
		l.length = math.Max(l.deep/1.6, 4*cell)
		l.strong = math.Min(math.Max((q.Magnitude-4.5)/1.5, 0), 2.4)
		moving = append(moving, l)
	}
	if len(moving) == 0 {
		return nil
	}
	return func(v [3]float64) (uint8, int) {
		level, shift := Still, 0
		for i := range moving {
			l := &moving[i]
			dot := v[0]*l.centre[0] + v[1]*l.centre[1] + v[2]*l.centre[2]
			d := math.Acos(math.Min(math.Max(dot, -1), 1))
			if d > l.felt {
				continue
			}
			weak := 1 - d/l.felt // waves lose strength as they spread
			if behind := l.s - d; behind >= 0 && behind < l.deep {
				// Strongest just behind the front, dying away after it.
				push := l.strong * weak * (1 - behind/l.deep) * math.Sin(2*math.Pi*behind/l.length)
				level = Heave
				shift += int(math.Round(push))
			} else if behind := l.p - d; behind >= 0 && behind < l.thin && level == Still {
				level = Tremble
			}
		}
		return level, shift
	}
}

// Trembling reports whether any earthquake's waves are crossing the map.
func (s *State) Trembling(now time.Time) bool {
	for _, q := range s.quakes {
		if !now.Before(q.Start) && now.Before(q.end()) {
			return true
		}
	}
	return false
}

// glyphFor is the mark an epicentre is drawn with: larger for larger.
func glyphFor(magnitude float64) rune {
	switch {
	case magnitude >= 7:
		return '◎'
	case magnitude >= 5.5:
		return '○'
	case magnitude >= 4:
		return '∘'
	}
	return '·'
}

/**
 * drawMarks - Draws every epicentre that has begun, and its break
 *
 * While the ground moves the break tears open from the middle of its
 * points over the first unzip of the shaking, in ToneBreak, and the
 * epicentre beats. Afterwards the whole break is left in ToneBroken. The
 * magnitude is written beside each epicentre unless it would run into one
 * written earlier.
 *
 * @param now - The instant to draw
 * @param cell - Radians of ground per screen column (sets how finely the
 *               break is traced)
 * @param project - Place (unit vector) -> screen cell; ok false when the
 *                  place is not on screen
 * @param set - Receives each cell to draw, with its glyph and tone
 */
func (s *State) drawMarks(now time.Time, cell float64, project func(v [3]float64) (x, y int, ok bool), set func(x, y int, r rune, tone uint8)) {
	type at struct{ x, y int }
	taken := map[at]bool{}

	for i := range s.marks {
		e := &s.marks[i]
		t := now.Sub(e.Start).Seconds()
		if t < 0 {
			continue
		}
		moving := t < e.shake.Seconds()

		// The break: tearing open both ways from the middle, then left
		// on the map.
		if len(e.line) > 1 {
			open := 1.0
			if moving {
				open = math.Min(t/(unzip*e.shake.Seconds()), 1)
			}
			tone := ToneBreak
			if !moving {
				tone = ToneBroken
			}
			mid := float64(len(e.line)-1) / 2
			lo, hi := mid-mid*open, mid+mid*open
			var cells []at
			for j := 0; j+1 < len(e.line); j++ {
				if float64(j+1) < lo || float64(j) > hi {
					continue
				}
				a, b := e.line[j], e.line[j+1]
				steps := 1
				if cell > 0 {
					steps = min(int(angle(a, b)/cell*2)+1, 4000)
				}
				for k := 0; k <= steps; k++ {
					f := float64(k) / float64(steps)
					if p := float64(j) + f; p < lo || p > hi {
						continue
					}
					v := unit([3]float64{a[0] + (b[0]-a[0])*f, a[1] + (b[1]-a[1])*f, a[2] + (b[2]-a[2])*f})
					if x, y, ok := project(v); ok {
						if n := len(cells); n == 0 || cells[n-1] != (at{x, y}) {
							cells = append(cells, at{x, y})
						}
					}
				}
			}
			for k, c := range cells {
				// The stroke that follows the line through this cell.
				a, b := c, c
				if k > 0 {
					a = cells[k-1]
				}
				if k+1 < len(cells) {
					b = cells[k+1]
				}
				set(c.x, c.y, heavyStroke(b.x-a.x, b.y-a.y), tone)
			}
		}

		x, y, ok := project(e.centre)
		if !ok {
			continue
		}
		tone := ToneBreak
		if moving && int(t*6)%2 == 1 {
			tone = ToneBroken // the epicentre beats while the ground moves
		}
		set(x, y, glyphFor(e.Magnitude), tone)

		// Its magnitude beside it, unless an earlier one's is there.
		label := fmt.Sprintf("M%.1f", e.Magnitude)
		free := !taken[at{x, y}]
		for k := range label {
			free = free && !taken[at{x + 2 + k, y}]
		}
		taken[at{x, y}] = true
		if !free {
			continue
		}
		set(x+1, y, ' ', ToneBroken)
		for k, r := range label {
			taken[at{x + 2 + k, y}] = true
			set(x+2+k, y, r, ToneBroken)
		}
	}
}

// heavyStroke is the glyph for a line heading (dx, dy) across the screen.
func heavyStroke(dx, dy int) rune {
	switch {
	case dy == 0:
		return '━'
	case dx == 0:
		return '┃'
	case (dx > 0) == (dy > 0):
		return '╲'
	}
	return '╱'
}

/**
 * Seismogram - A seismograph's record of the latest earthquake
 *
 * The latest one that has begun and whose shaking ended less than span
 * ago. The record is a small first wave for a fifth of the shaking, then
 * a large second one that dies away.
 *
 * @param now - The instant the record ends at
 * @param n - How many readings to return
 * @param span - How much time they cover
 * @returns []float64 - Readings from oldest to newest, each 0..1 (how far
 *                      the needle is off its line); nil when no
 *                      earthquake shook within the span, or n is not
 *                      positive
 * @returns Epicentre - The earthquake being recorded
 */
func (s *State) Seismogram(now time.Time, n int, span time.Duration) ([]float64, Epicentre) {
	var e *Epicentre
	for i := len(s.marks) - 1; i >= 0; i-- {
		m := &s.marks[i]
		if !now.Before(m.Start) && now.Sub(m.Start) < m.shake+span {
			e = m
			break
		}
	}
	if e == nil || n <= 0 {
		return nil, Epicentre{}
	}
	total := e.shake.Seconds()
	// A small one barely moves the needle; a great one pins it.
	size := math.Min(math.Max((e.Magnitude-2)/6, 0.12), 1)
	out := make([]float64, n)
	for i := range out {
		t := now.Add(-span * time.Duration(n-1-i) / time.Duration(n)).Sub(e.Start).Seconds()
		var swing float64
		switch {
		case t < 0 || t > total:
			swing = 0.04 // the needle is never quite still
		case t < 0.2*total: // the first wave: small and quick
			swing = 0.25
		default: // the second: large, then dying away
			swing = math.Exp(-3.2 * (t - 0.2*total) / total)
		}
		wobble := math.Abs(math.Sin(t*31)+0.6*math.Sin(t*53+1)) / 1.6
		out[i] = math.Min(size*swing*(0.35+0.65*wobble), 1)
		if t < 0 || t > total {
			out[i] = swing * wobble
		}
	}
	return out, *e
}
